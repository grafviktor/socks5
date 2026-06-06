package remoteproxy

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"strconv"
	"strings"
)

type Remote struct {
	Logger *slog.Logger
}

func (r *Remote) Run() {
	ln, err := net.Listen("tcp", ":8888")
	if err != nil {
		log.Fatal(err)
	}

	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Println(err)
			continue
		}
		go r.handleConn(conn)
	}
}

func (r *Remote) handleConn(client net.Conn) {
	line, err := bufio.NewReader(client).ReadString('\n')
	if err != nil {
		return
	}
	line = strings.TrimSpace(line)
	var host string
	var port uint16
	if _, err := fmt.Sscanf(line, "connect %s %d", &host, &port); err != nil {
		return
	}

	addr := net.JoinHostPort(host, strconv.Itoa(int(port)))
	server, err := net.Dial("tcp", addr)
	if err != nil {
		r.Logger.Error("dial failed", "addr", addr, "err", err)
		fmt.Fprintf(client, "FAIL\n")
		return
	}
	defer server.Close()

	if _, err := fmt.Fprintf(client, "OK\n"); err != nil {
		r.Logger.Error("write OK failed", "err", err)
		return
	}

	go io.Copy(server, client)
	io.Copy(client, server)
}
