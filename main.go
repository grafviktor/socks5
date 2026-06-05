package main

import (
	"log/slog"
	"os"

	"github.com/grafviktor/socks5proxy/localproxy"
	"github.com/grafviktor/socks5proxy/remoteproxy"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	l := localproxy.Local{Logger: logger}
	go l.Run()

	r := remoteproxy.Remote{Logger: logger}
	go r.Run()

	select {}
}
