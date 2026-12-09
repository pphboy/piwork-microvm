package main

import (
	"io"
	"net"
	"testing"
	"time"
)

func TestHostForwardRelaysOnlyTheTrustedPeer(t *testing.T) {
	backend, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	forward, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer forward.Close()
	go serveHostForward(forward, backend.Addr().String(), net.IPv4(127, 0, 0, 1))

	client, err := (&net.Dialer{
		LocalAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 2)},
		Timeout:   time.Second,
	}).Dial("tcp4", forward.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	_ = client.SetReadDeadline(time.Now().Add(time.Second))
	_, err = client.Read(make([]byte, 1))
	_ = client.Close()
	if err != io.EOF {
		t.Fatalf("untrusted peer was not closed immediately: %v", err)
	}

	request := make(chan string, 1)
	go func() {
		peer, err := backend.Accept()
		if err != nil {
			return
		}
		defer peer.Close()
		_ = peer.SetDeadline(time.Now().Add(time.Second))
		payload, _ := io.ReadAll(peer)
		request <- string(payload)
		_, _ = io.WriteString(peer, "response")
	}()
	client, err = net.DialTimeout("tcp4", forward.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	_ = client.SetDeadline(time.Now().Add(time.Second))
	if _, err = io.WriteString(client, "request"); err != nil {
		t.Fatal(err)
	}
	if err = client.(*net.TCPConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if reply, err := io.ReadAll(client); err != nil || string(reply) != "response" {
		t.Fatalf("reply = %q, error = %v", reply, err)
	}
	if got := <-request; got != "request" {
		t.Fatalf("backend received %q", got)
	}
}
