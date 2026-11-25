package app

import (
	"context"
	"net"
	"net/http/httptest"
	"testing"
	"time"

	"athena-go/internal/transport/web"
)

func TestConnectionShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	connected := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		serveConnections(ctx, "synthetic", listener, 1, func(conn net.Conn) { close(connected); var b [1]byte; _, _ = conn.Read(b[:]) })
	}()
	conn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	select {
	case <-connected:
	case <-time.After(time.Second):
		t.Fatal("connection not accepted")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown did not end active connection")
	}
}

func TestHealthProbe(t *testing.T) {
	ctx := t.Context()
	c, err := openStation(ctx, "", nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(web.Handler(c.GuestReader()))
	defer server.Close()
	if err := probeHealth(ctx, server.URL+"/healthz"); err != nil {
		t.Fatal(err)
	}
	c.Close()
	if err := probeHealth(ctx, server.URL+"/healthz"); err == nil {
		t.Fatal("closed storage reported healthy")
	}
}
