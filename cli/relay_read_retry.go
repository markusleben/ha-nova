package main

import (
	"encoding/json"
	"errors"
	"net/http"
)

// An engine read that got a transient answer instead of Home Assistant's
// (the Relay's WebSocket not yet connected right after an App start, the
// Relay's own upstream timeout, a gate worker that didn't answer) goes once
// more after a short pause, inside the session budget; over Home Assistant
// Link, any 502–504 the Relay answered does. A read that used up
// its own request deadline doesn't go again: a second one could only spend
// the rest of the session budget. Home Assistant's own refusal never
// retries, and a second failure still fails closed: 0.36 rc2 (the service
// list) and 0.37 rc1 (the entity registry) refused the first call after an
// in-place App update on one such answer. A read that got no HTTP answer at
// all already went twice in exchange (R4); a warm read's failure is never
// handed on, so its consumer reads again anyway (#1318).

// transientRelayCodes: Relay error codes that say nothing about Home
// Assistant's own answer.
var transientRelayCodes = map[string]bool{
	"UPSTREAM_WS_CONNECT_ERROR": true,
	"UPSTREAM_WS_ERROR":         true,
	"UPSTREAM_WS_TIMEOUT":       true,
	"UPSTREAM_HTTP_TIMEOUT":     true,
	"GATE_UNAVAILABLE":          true,
}

// relayReadTimeout: a read the Relay didn't answer within its request
// deadline (sendTransportError), so readCause can name it. It unwraps to the
// error it words, so every check of that error still sees it.
type relayReadTimeout struct{ err error }

func (e relayReadTimeout) Error() string { return e.err.Error() }
func (e relayReadTimeout) Unwrap() error { return e.err }

func transientRead(err error) bool {
	var call *relayCallError
	var link *CloudError
	switch {
	case errors.As(err, &call):
		return transientRelayCodes[call.code] || call.code == "" && gatewayStatus(call.status)
	case errors.As(err, &link):
		// Link keeps no body of the Relay's 5xx, so it can't tell the
		// Relay's transient answer from Home Assistant's refusal; Link's own
		// 502–504 already went twice in exchange (R4).
		return link.Code == CloudErrOutcomeUnknown && !link.gatewayFailed && gatewayStatus(link.StatusCode)
	}
	return false
}

func gatewayStatus(status int) bool {
	return status == http.StatusBadGateway || status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout
}

// readOnceMore is a read with its one retry (readAs); a warm read goes once.
func (s *relaySession) readOnceMore(endpoint string, body []byte, warm bool) (json.RawMessage, error) {
	data, err := s.send(endpoint, body)
	if warm || !transientRead(err) {
		return data, err
	}
	s.mu.Lock()
	ctx := s.ctx
	s.mu.Unlock()
	if !linkRetryWait(ctx, linkRequestRetryMinLeft) {
		return data, err
	}
	return s.send(endpoint, body)
}
