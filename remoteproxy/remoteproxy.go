package remoteproxy

import (
	"io"
	"log"
	"log/slog"
	"net"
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
	defer client.Close()

	server, err := net.Dial("tcp", "...")
	if err != nil {
		log.Println("dial error:", err)
		return
	}
	defer server.Close()

	go io.Copy(server, client)
	io.Copy(client, server)
}
