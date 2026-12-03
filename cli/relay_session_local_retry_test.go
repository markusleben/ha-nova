package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// R4 on the real pinned transport: a local connection dropped before the
// Relay answered goes once more; plain HTTP on the TLS port or a wrong pin is
// dialed once.
func TestLocalSessionReadRetriesOnlyDroppedConnections(t *testing.T) {
	shortLinkRetryPause(t)
	for name, testCase := range map[string]struct {
		drop            int32
		plain, wrongPin bool
		wantConns       int32
		wantErr         bool
	}{
		"dropped once": {drop: 1, wantConns: 2},
		"plain HTTP":   {plain: true, wantConns: 1, wantErr: true},
		"wrong pin":    {wrongPin: true, wantConns: 1, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				_, _ = writer.Write([]byte(`{"ok":true,"data":{"status":200,"body":{"state":"on"}}}`))
			}))
			listener := &droppingListener{Listener: server.Listener, drop: testCase.drop}
			server.Listener = listener
			pin := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
			if testCase.plain {
				server.Start()
			} else {
				server.StartTLS()
				if !testCase.wrongPin {
					sum := sha256.Sum256(server.Certificate().RawSubjectPublicKeyInfo)
					pin = pairB64.EncodeToString(sum[:])
				}
			}
			defer server.Close()
			client := spkiPinnedClient(pin)
			defer client.CloseIdleConnections()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			s := &relaySession{
				transport: relayTransportSelection{BaseURL: "https://" + listener.Addr().String(), Client: client, Credential: validCredential(41), Via: relayViaLocal},
				ctx:       ctx, cancel: cancel, slots: make(chan struct{}, relaySessionMaxConcurrent), memo: map[string]*relayMemo{},
			}
			_, _, err := s.coreGET("/api/states/light.hall")
			if listener.accepted.Load() != testCase.wantConns || (err != nil) != testCase.wantErr {
				t.Fatalf("connections = %d (want %d), err = %v (want error: %v)", listener.accepted.Load(), testCase.wantConns, err, testCase.wantErr)
			}
		})
	}
}

// droppingListener resets its first drop connections before they are served.
type droppingListener struct {
	net.Listener
	drop     int32
	accepted atomic.Int32
}

func (l *droppingListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil || l.accepted.Add(1) > l.drop {
			return conn, err
		}
		if tcp, ok := conn.(*net.TCPConn); ok {
			_ = tcp.SetLinger(0)
		}
		_ = conn.Close()
	}
}

// #1358: a port forward that holds one connection at a time (a VM's NAT
// with an accept backlog of 1) resets every other one of a session's
// parallel reads. Their retries go one at a time and take the connection the
// first read left open, so every read gets its answer; a reset left for
// all of them still fails each read.
func TestLocalSessionParallelReadsThroughAOneConnectionForward(t *testing.T) {
	shortLinkRetryPause(t)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		time.Sleep(5 * time.Millisecond)
		_, _ = writer.Write([]byte(`{"ok":true,"data":{"status":200,"body":{"state":"on"}}}`))
	}))
	listener := &oneConnListener{Listener: server.Listener}
	server.Listener = listener
	server.StartTLS()
	defer server.Close()
	sum := sha256.Sum256(server.Certificate().RawSubjectPublicKeyInfo)
	client := spkiPinnedClient(pairB64.EncodeToString(sum[:]))
	defer client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s := &relaySession{
		transport: relayTransportSelection{BaseURL: "https://" + listener.Addr().String(), Client: client, Credential: validCredential(41), Via: relayViaLocal},
		ctx:       ctx, cancel: cancel, slots: make(chan struct{}, relaySessionMaxConcurrent), memo: map[string]*relayMemo{},
	}
	errs := make([]error, 7)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, errs[i] = s.coreGET(fmt.Sprintf("/api/states/light.l%d", i))
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil || listener.dropped.Load() == 0 {
		t.Fatalf("dropped %d, err = %v", listener.dropped.Load(), err)
	}
}

// oneConnListener serves one connection at a time and resets every other
// one that arrives while it is open.
type oneConnListener struct {
	net.Listener
	mu      sync.Mutex
	open    net.Conn
	dropped atomic.Int32
}

func (l *oneConnListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return conn, err
		}
		l.mu.Lock()
		if l.open == nil {
			l.open = &oneConn{Conn: conn, l: l}
			served := l.open
			l.mu.Unlock()
			return served, nil
		}
		l.mu.Unlock()
		l.dropped.Add(1)
		if tcp, ok := conn.(*net.TCPConn); ok {
			_ = tcp.SetLinger(0)
		}
		_ = conn.Close()
	}
}

type oneConn struct {
	net.Conn
	l *oneConnListener
}

func (c *oneConn) Close() error {
	c.l.mu.Lock()
	if c.l.open == net.Conn(c) {
		c.l.open = nil
	}
	c.l.mu.Unlock()
	return c.Conn.Close()
}
