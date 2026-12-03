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

// #1358: a port forward with an accept backlog of 1 (a VM's NAT) takes one
// of a burst of new connections and resets the rest. A session's parallel
// reads that it reset went once more all at the same moment and were reset
// together again; one after another and a pause apart, every read gets its
// answer.
func TestLocalSessionParallelReadsThroughABurstForward(t *testing.T) {
	old := linkRetryPause
	linkRetryPause = 60 * time.Millisecond // apart by more than the forward's burst window
	t.Cleanup(func() { linkRetryPause = old })
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(`{"ok":true,"data":{"status":200,"body":{"state":"on"}}}`))
	}))
	listener := &burstListener{Listener: server.Listener, window: 30 * time.Millisecond}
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
	errs := make([]error, 6)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, _, errs[i] = s.coreGET(fmt.Sprintf("/api/states/light.l%d", i))
		}()
	}
	close(start)
	wg.Wait()
	if err := errors.Join(errs...); err != nil || listener.dropped.Load() == 0 {
		t.Fatalf("dropped %d, err = %v", listener.dropped.Load(), err)
	}
}

// burstListener serves a new connection only when none came in the window
// before it, and resets it otherwise (a backlog of 1 under a burst).
type burstListener struct {
	net.Listener
	window  time.Duration
	last    time.Time
	dropped atomic.Int32
}

func (l *burstListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return conn, err
		}
		now := time.Now()
		burst := now.Sub(l.last) < l.window
		l.last = now
		if !burst {
			return conn, nil
		}
		l.dropped.Add(1)
		if tcp, ok := conn.(*net.TCPConn); ok {
			_ = tcp.SetLinger(0)
		}
		_ = conn.Close()
	}
}
