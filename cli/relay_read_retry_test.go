package main

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The first call right after an App start: the Relay's WebSocket to Home
// Assistant isn't up yet, so the engine's registry read gets a transient
// answer (0.37 rc1 VM lane, "l ordinary call"). It goes once more; Home
// Assistant's own refusal never does, and two transient answers still
// refuse, naming the cause.
func registryHarness(t *testing.T, answers ...any) (*writeHarness, func() int) {
	t.Helper()
	fastVerify(t)
	f := newFakeHA()
	f.service = applies
	var mu sync.Mutex
	reads := 0
	paths, log := setupFakeRelay(t, func(r *http.Request, endpoint string, p map[string]any) any {
		if p["type"] == "config/entity_registry/list_for_display" {
			mu.Lock()
			reads++
			n := reads
			mu.Unlock()
			if n <= len(answers) {
				return answers[n-1]
			}
		}
		return f.reply(r, endpoint, p)
	}, true)
	return &writeHarness{t: t, f: f, paths: paths, log: log}, func() int { mu.Lock(); defer mu.Unlock(); return reads }
}

// The call warms the registry read too (warmCallReads), and whichever read
// starts first, one transient answer no longer refuses it: a warm failure
// is read again by the engine (#1318), the engine's own goes once more.
func TestTheFirstCallAfterAnAppStartReadsTheRegistryOnceMore(t *testing.T) {
	for _, first := range []any{
		fakeRelayFailure{"UPSTREAM_WS_CONNECT_ERROR", "Home Assistant WebSocket not connected"},
		fakeRelayFailure{"UPSTREAM_WS_TIMEOUT", "timed out"},
		fakeRelayStatus{http.StatusServiceUnavailable, "GATE_UNAVAILABLE", "the safety check did not answer"},
	} {
		h, reads := registryHarness(t, first)
		exit, env := h.run(runCallCommand, "light.turn_off", "light.kitchen")
		if exit != 0 || env.Status != "verified" || len(h.posts()) != 1 || reads() != 2 {
			t.Fatalf("%v: exit %d status %s posts %d registry reads %d (want one retry): %+v %+v", first, exit, env.Status, len(h.posts()), reads(), env.Reasons, env.Error)
		}
	}
}

// Two reads when the engine's goes first (the warm one joins it), three when
// the warm one does.
func TestARegistryReadThatStaysTransientStillRefusesAndSaysWhy(t *testing.T) {
	busy := fakeRelayFailure{"UPSTREAM_WS_CONNECT_ERROR", "Home Assistant WebSocket not connected"}
	h, reads := registryHarness(t, busy, busy, busy)
	exit, env := h.run(runCallCommand, "light.turn_off", "light.kitchen")
	wantUnlisted(t, "every registry read transient", h, exit, env, reasonHassio)
	if detail := env.Reasons[0].Detail; detail != novaAppUnread+" (UPSTREAM_WS_CONNECT_ERROR (HTTP 502))" || !isNovaAppUnread(detail) || reads() < 2 || reads() > 3 {
		t.Fatalf("detail %q, registry reads %d", detail, reads())
	}
}

func TestHomeAssistantsOwnRefusalOfARegistryReadIsNotRetried(t *testing.T) {
	h, reads := registryHarness(t, fakeRelayFailure{"UPSTREAM_WS_COMMAND_ERROR", "unknown_error"})
	exit, env := h.run(runCallCommand, "light.turn_off", "light.kitchen")
	wantUnlisted(t, "Home Assistant refused the read", h, exit, env, reasonHassio)
	if detail := env.Reasons[0].Detail; !strings.HasSuffix(detail, "(UPSTREAM_WS_COMMAND_ERROR (HTTP 502))") || reads() != 1 {
		t.Fatalf("detail %q, registry reads %d (want no retry)", detail, reads())
	}
}

func TestTransientReadNamesOnlyAnswersThatAreNotHomeAssistants(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want bool
	}{
		{&relayCallError{status: 502, code: "UPSTREAM_WS_CONNECT_ERROR"}, true},
		{&relayCallError{status: 504, code: "UPSTREAM_HTTP_TIMEOUT"}, true},
		{&relayCallError{status: 503, code: "GATE_UNAVAILABLE"}, true},
		{&relayCallError{status: 503}, true},
		{relayReadTimeout{relayUnreachableError("Relay ws read timed out")}, false},
		{&relayCallError{status: 502, code: "UPSTREAM_WS_COMMAND_ERROR"}, false},
		{&relayCallError{status: 502, code: "UPSTREAM_HTTP_ERROR"}, false},
		{&relayCallError{status: 502, code: "GATE_ANSWER_WITHHELD"}, false},
		{&relayCallError{status: 422, code: "GATE_REFUSED"}, false},
		{&relayCallError{status: 401, code: "UNAUTHORIZED"}, false},
		{relayUnreachableError("connection refused"), false},
		{nil, false},
	} {
		if got := transientRead(tc.err); got != tc.want {
			t.Errorf("transientRead(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
	if got := readCause(relayReadTimeout{relayUnreachableError("Relay ws read timed out")}); got != "no answer in time" {
		t.Errorf("readCause of a read timeout = %q", got)
	}
}

// The retry itself, on one read and no warming: only an engine read with a
// transient answer goes once more, and a second one still fails.
func TestAnEngineReadGoesOnceMoreOnlyOnATransientAnswer(t *testing.T) {
	shortLinkRetryPause(t)
	busy := func() (*http.Response, error) {
		return relayAnswer(http.StatusBadGateway, `{"ok":false,"error":{"code":"UPSTREAM_WS_CONNECT_ERROR","message":"not connected"}}`), nil
	}
	refusedBody := `{"ok":false,"error":{"code":"UPSTREAM_WS_COMMAND_ERROR","message":"unknown_error"}}`
	ok := `{"ok":true,"data":{"entities":[]}}`
	relayBusy := &CloudError{Code: CloudErrOutcomeUnknown, Op: "dispatch Cloud Relay request", StatusCode: http.StatusBadGateway}
	for name, tc := range map[string]struct {
		via       relayVia
		first     func() (*http.Response, error)
		second    string
		warm      bool
		wantCalls int32
		wantErr   bool
	}{
		"engine read, WebSocket not up yet": {via: relayViaLocal, first: busy, second: ok, wantCalls: 2},
		"engine read, transient twice":      {via: relayViaLocal, first: busy, second: `{"ok":false,"error":{"code":"UPSTREAM_WS_TIMEOUT","message":"timed out"}}`, wantCalls: 2, wantErr: true},
		"warm read, WebSocket not up yet":   {via: relayViaLocal, first: busy, second: ok, warm: true, wantCalls: 1, wantErr: true},
		"Home Assistant refused the read":   {via: relayViaLocal, first: func() (*http.Response, error) { return relayAnswer(http.StatusBadGateway, refusedBody), nil }, second: ok, wantCalls: 1, wantErr: true},
		"Link: the Relay answered 502":      {via: relayViaCloud, first: func() (*http.Response, error) { return nil, relayBusy }, second: ok, wantCalls: 2},
		"Link: the Relay answered 500": {via: relayViaCloud, first: func() (*http.Response, error) {
			return nil, &CloudError{Code: CloudErrOutcomeUnknown, StatusCode: http.StatusInternalServerError}
		}, second: ok, wantCalls: 1, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			s := &relaySession{
				transport: relayTransportSelection{
					BaseURL: cloudRelayVirtualBaseURL,
					Client: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
						if calls.Add(1) == 1 {
							return tc.first()
						}
						status := http.StatusOK
						if strings.Contains(tc.second, `"ok":false`) {
							status = http.StatusBadGateway
						}
						return relayAnswer(status, tc.second), nil
					})},
					Credential: validCredential(41),
					Via:        tc.via,
				},
				ctx: ctx, cancel: cancel, slots: make(chan struct{}, relaySessionMaxConcurrent), memo: map[string]*relayMemo{}, warmFailed: map[string]bool{},
			}
			_, err := s.readAs("ws", map[string]any{"type": "config/entity_registry/list_for_display"}, tc.warm)
			if calls.Load() != tc.wantCalls || (err != nil) != tc.wantErr {
				t.Fatalf("calls = %d (want %d), err = %v (want error: %v)", calls.Load(), tc.wantCalls, err, tc.wantErr)
			}
		})
	}
}
