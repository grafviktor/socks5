package localproxy

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"slices"
	"strings"
	"time"
)

const (
	socks5Version            = 0x05
	methodNoAuth             = 0x00
	statusSuccess            = 0x00
	statusGeneralFailure     = 0x01
	methodUsernamePass       = 0x02
	statusNetworkUnreachable = 0x03
	statusHostUnreachable    = 0x04
	statusConnectionRefused  = 0x05
	methodNoAcceptable       = 0xFF
)

var (
	errBadSocksVersion = errors.New("unsupported SOCKS version")
	errShortGreeting   = errors.New("short SOCKS greeting")
)

type Local struct {
	Logger *slog.Logger
}

func (l *Local) Run() {
	ln, err := net.Listen("tcp", ":8080")
	if err != nil {
		log.Fatal(err)
	}

	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Println(err)
			continue
		}
		go l.handleConn(conn)
	}
}

func (l *Local) handleConn(client net.Conn) {
	start := time.Now()
	remote := client.RemoteAddr().String()
	l.Logger.Info("connection accepted", "client", remote)

	defer func() {
		l.Logger.Info("connection closed", "client", remote, "duration", time.Since(start))
		client.Close()
	}()
	/* SOCKS5 handshake */

	// Optional: fail fast if client is slow
	// _ = client.SetReadDeadline(time.Now().Add(10 * time.Second))
	err := verifySocks5Request(client)
	// _ = client.SetReadDeadline(time.Time{}) // clear deadline
	if err != nil {
		l.Logger.Error("SOCKS greeting failed", "err", err)
		writeClient(client, methodNoAcceptable) // best effort to reply with "no acceptable methods"
		return
	}

	client.Write([]byte{socks5Version, methodNoAuth}) // no auth only
	/* End SOCKS5 handshake */

	host, port, err := readConnectRequest(client)
	if err != nil {
		l.Logger.Error("read connect request failed", "err", err)
		writeClient(client, statusGeneralFailure)
		return
	}
	l.Logger.Info("connect request", "host", host, "port", port)

	server, err := net.Dial("tcp", "localhost:8888")
	if err != nil {
		l.Logger.Error("upstream dial failed", "client", remote, "upstream", "localhost:8888", "err", err)
		writeClient(client, statusHostUnreachable)
		return
	}
	defer server.Close()

	_, err = fmt.Fprintf(server, "CONNECT %s %d\n", host, port)
	if err != nil {
		l.Logger.Error("write connect request to upstream failed", "client", remote, "upstream", "localhost:8888", "err", err)
		writeClient(client, statusNetworkUnreachable)
		return
	}

	br := bufio.NewReader(server)
	ack, err := br.ReadString('\n')
	if err != nil {
		l.Logger.Error("read connect reply from upstream failed", "client", remote, "upstream", "localhost:8888", "err", err)
		writeClient(client, statusGeneralFailure)
		return
	}

	if strings.TrimSpace(ack) == "OK" {
		l.Logger.Info("upstream connection established", "client", remote, "upstream", "localhost:8888")
		writeClient(client, statusSuccess)
	} else {
		l.Logger.Info("upstream connection failed", "client", remote, "upstream", "localhost:8888", "ack", ack)
		writeClient(client, statusHostUnreachable)
		return
	}

	go io.Copy(server, client)
	io.Copy(client, server)

	l.Logger.Info("connection finished", "client", remote, "duration", time.Since(start))
}

func verifySocks5Request(r io.Reader) error {
	header := make([]byte, 2)
	if _, err := io.ReadFull(r, header); err != nil {
		return fmt.Errorf("read greeting header: %w", err)
	}
	err := readGreeting(header)
	if err != nil {
		return fmt.Errorf("read greeting: %w", err)
	}
	_, err = readMethods(r, header)
	if err != nil {
		return fmt.Errorf("read methods: %w", err)
	}
	return nil
}

func readGreeting(header []byte) error {
	if header[0] != socks5Version {
		return fmt.Errorf("%w: got %d", errBadSocksVersion, header[0])
	}
	return nil
}

func readMethods(r io.Reader, header []byte) ([]byte, error) {
	n := int(header[1])
	if n == 0 {
		return nil, errors.New("SOCKS greeting has no methods")
	}
	methods := make([]byte, n)
	if _, err := io.ReadFull(r, methods); err != nil {
		return nil, fmt.Errorf("read greeting methods: %w", err)
	}
	if !slices.Contains(methods, methodNoAuth) {
		return nil, errors.New("SOCKS greeting has no supported auth method")
	}
	return methods, nil
}

const (
	cmdConnect = 0x01
	atypIPv4   = 0x01
	atypDomain = 0x03
	atypIPv6   = 0x04
)

func readConnectRequest(r io.Reader) (host string, port uint16, err error) {
	header := make([]byte, 4)
	if _, err := io.ReadFull(r, header); err != nil {
		return "", 0, fmt.Errorf("read connect header: %w", err)
	}

	if header[0] != socks5Version {
		return "", 0, fmt.Errorf("%w: got %d", errBadSocksVersion, header[0])
	}
	if header[1] != cmdConnect {
		return "", 0, fmt.Errorf("unsupported command: %d", header[1])
	}

	host, err = readAddress(r, header[3])
	if err != nil {
		return "", 0, err
	}

	var portBuf [2]byte
	if _, err := io.ReadFull(r, portBuf[:]); err != nil {
		return "", 0, fmt.Errorf("read connect port: %w", err)
	}
	port = binary.BigEndian.Uint16(portBuf[:])

	return host, port, nil
}

func readAddress(r io.Reader, atyp byte) (string, error) {
	switch atyp {
	case atypIPv4:
		var addr [4]byte
		if _, err := io.ReadFull(r, addr[:]); err != nil {
			return "", fmt.Errorf("read IPv4 address: %w", err)
		}
		return net.IP(addr[:]).String(), nil

	case atypDomain:
		var lenBuf [1]byte
		if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
			return "", fmt.Errorf("read domain length: %w", err)
		}
		n := int(lenBuf[0])
		if n == 0 {
			return "", errors.New("empty domain name")
		}
		domain := make([]byte, n)
		if _, err := io.ReadFull(r, domain); err != nil {
			return "", fmt.Errorf("read domain name: %w", err)
		}
		return string(domain), nil

	case atypIPv6:
		var addr [16]byte
		if _, err := io.ReadFull(r, addr[:]); err != nil {
			return "", fmt.Errorf("read IPv6 address: %w", err)
		}
		return net.IP(addr[:]).String(), nil

	default:
		return "", fmt.Errorf("unsupported address type: %d", atyp)
	}
}

func writeClient(w io.Writer, status byte) error {
	reply := []byte{socks5Version, status}
	_, err := w.Write(reply)
	return err
}
