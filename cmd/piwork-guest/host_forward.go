package main

import (
	"fmt"
	"io"
	"net"
	"time"
)

func startHostForwarding(uiPort, corePort string) (func(), error) {
	// QEMU's default user network assigns these addresses to the Guest NIC
	// and the host gateway. The Host forwards only from its own loopback.
	const guestAddress = "10.0.2.15"
	hostAddress := net.IPv4(10, 0, 2, 2)
	type forward struct {
		listener net.Listener
		target   string
	}
	var forwards []forward
	closeForwards := func() {
		for _, entry := range forwards {
			_ = entry.listener.Close()
		}
	}
	for _, port := range []string{uiPort, corePort} {
		listener, err := net.Listen("tcp4", net.JoinHostPort(guestAddress, port))
		if err != nil {
			closeForwards()
			return nil, fmt.Errorf("binding Guest forward on port %s: %w", port, err)
		}
		forwards = append(forwards, forward{listener, net.JoinHostPort("127.0.0.1", port)})
	}
	for _, entry := range forwards {
		go serveHostForward(entry.listener, entry.target, hostAddress)
	}
	return closeForwards, nil
}

func serveHostForward(listener net.Listener, target string, hostAddress net.IP) {
	for {
		client, err := listener.Accept()
		if err != nil {
			return
		}
		if !client.RemoteAddr().(*net.TCPAddr).IP.Equal(hostAddress) {
			_ = client.Close()
			continue
		}
		go relayHostConnection(client.(*net.TCPConn), target)
	}
}

func relayHostConnection(client *net.TCPConn, target string) {
	defer client.Close()
	upstream, err := net.DialTimeout("tcp4", target, 5*time.Second)
	if err != nil {
		return
	}
	defer upstream.Close()
	backend := upstream.(*net.TCPConn)
	requestDone := make(chan struct{})
	go func() {
		_, _ = io.Copy(backend, client)
		_ = backend.CloseWrite()
		close(requestDone)
	}()
	_, _ = io.Copy(client, backend)
	_ = client.CloseWrite()
	<-requestDone
}
