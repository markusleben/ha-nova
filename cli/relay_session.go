package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
)

// Session budgets (typed-verbs spec §2.2). Variables so tests can shrink them.
var (
	relaySessionRequestTimeout = 15 * time.Second
	relaySessionOverallTimeout = 30 * time.Second
)

const relaySessionMaxConcurrent = 8

// readOnlyWSTypes is the fixed WS allowlist behind invariant I1: read verbs
// can only ever send these message types. Extending it is a reviewed change.
var readOnlyWSTypes = map[string]bool{
	"config/entity_registry/list_for_display": true,
	"config/entity_registry/list":             true,
	"config/entity_registry/get":              true,
	"config/area_registry/list":               true,
	"config/floor_registry/list":              true, // map: floors
	"config/device_registry/list":             true,
	// Pre-2026.8 merged device ids → the devices they were split into.
	"config/device_registry/list_composite_splits": true,
	"search/related": true,
	// Tier engine (PR2): config_entries/get lists entries (consumer-manager
	// presence); blueprint/substitute renders a blueprint with inputs and
	// returns it without storing anything.
	"config_entries/get": true,
	"manifest/list":      true, // which integrations ship with Home Assistant (tier_callset.go)
	"entity/source":      true, // every entity's integration, registry row or not (tier_helper_options.go)
	// call/apply reauth correlation (spec §2.3): lists pending config flows.
	"config_entries/flow/progress": true,
	// find alias fallback: get_entries returns extended rows incl. aliases
	// (the list endpoints carry none).
	"config/entity_registry/get_entries": true,
	// the ids Home Assistant would give entities from their current names,
	// in exactly one shape (automaticIDsRead): the ids offer after a rename.
	"config/entity_registry/get_automatic_entity_ids": true,
	"blueprint/substitute":                            true,
	// The config Home Assistant has LOADED for an automation/script, by
	// entity_id: YAML and package items without a UI config too.
	"automation/config": true,
	"script/config":     true,
	// get --references: the Lovelace panels, each dashboard's config, and the
	// energy preferences (consumers search/related does not index).
	"get_panels":       true,
	"lovelace/config":  true,
	"energy/get_prefs": true,
	// Dashboards (dashboard-write spec): the list and the installed resources
	// (lovelace/config above; a read with force: true is refused below).
	"lovelace/dashboards/list": true,
	"lovelace/resources":       true,
	// Home Assistant's own names for a service and its states in the
	// home's language, for a confirmation (confirm_words.go).
	"frontend/get_translations": true,
	// The names of the to-do items a confirmation removes or changes
	// (confirm_todo_items.go).
	"todo/item/list": true,
	// Whether the Relay's user accepted the Marketplace warning, before an
	// update.install on a Marketplace item (marketplace_update.go).
	"marketplace/info": true,
	// The update advisor (verb_map_updates*.go): open repairs, the backup
	// list, and automation runs after an update.
	"repairs/list_issues": true,
	"backup/info":         true,
	"trace/list":          true,
}

// relaySession resolves config and transport once per invocation and
// memoizes identical reads. It is the only Relay path of the read verbs and
// refuses anything not provably read-only before sending (I1). The one
// exception is fixed in code: a thermostat or hygrostat helper's options
// flow, started and aborted unsubmitted, which saves nothing
// (helperOptionsEndpoint). Its YAML twin only reads files
// (yamlHelpersEndpoint).
type relaySession struct {
	paths        runtimePaths
	cfg          runtimeConfig
	transport    relayTransportSelection
	server       string
	ctx          context.Context
	cancel       context.CancelFunc
	slots        chan struct{}
	mu           sync.Mutex
	memo         map[string]*relayMemo
	warmFailed   map[string]bool // warm reads settle dropped: made, so reads() keeps them unanswered
	relayVersion string
	answered     bool             // the Relay has answered at least one request
	unreachable  error            // transport failure before the Relay ever answered
	lang         string           // a sealed typed plan's language while it is re-planned (replanStored, apply)
	gateCode     string           // apply --confirm: the chat code the person typed, for the plan's kept ask (gate_code.go)
	words        haWords          // and its Home Assistant words (confirm_words.go)
	flowForms    map[string]error // flow step path → why its form could not be kept: the plan sends it nothing more (formSecretSet, noteFlowForms)
	replay       map[string]bool  // a cut preview's reads while it is replayed (replayReads); nil otherwise
	diverged     bool             // the replay asked for a read the preview never made
	census       bool             // the listener scan's config reads are running (lost)
	gate         *relayGate       // the Relay's safety check as this session knows it (gate_client.go)
	askCeiling   time.Time        // a cut plan's check before a person's ask ends here (recheck)
	startCheck   bool             // the gate rates a helper's options-flow start on it: it starts no flow itself (gateProbe)
	call         *verbCall        // the verb run it serves (nil: the CLI's): where its progress lines go
	placeIdx     *placeIndex      // trigger targets of place-only automations (tier_place_index.go); nil until used
	batchOnce    sync.Once        // wsBatch reads /health once
	batchOn      bool             // the Relay takes batched reads (relay_batch.go)
	redial       chan struct{}    // R4's turn: a read that got no answer goes again one at a time (exchange)
}

// redialTurn: the one turn R4's retries take in order (made on first use).
func (s *relaySession) redialTurn() chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.redial == nil {
		s.redial = make(chan struct{}, 1)
	}
	return s.redial
}

type relayMemo struct {
	done chan struct{}
	data json.RawMessage
	err  error
	warm bool // sent ahead of its consumer (warmRead): no answer leaves no entry (settle)
}

func newRelaySession(paths runtimePaths, opts verbOptions) (*relaySession, error) {
	return newRelaySessionWithin(paths, opts, relaySessionOverallTimeout)
}

// newRelaySessionWithin bounds the whole session (transport selection and
// every read) by budget; setup's first look uses a shorter one.
func newRelaySessionWithin(paths runtimePaths, opts verbOptions, budget time.Duration) (*relaySession, error) {
	cfg, err := verbConfig(paths, opts)
	if err != nil {
		return nil, err
	}
	var via relayVia
	if opts.viaSet {
		via, _ = parseRelayVia(opts.via)
	}
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	transport, err := selectRelayTransport(ctx, cfg, via, opts.viaSet)
	if err != nil {
		cancel()
		if code := secureStorageErrorCode(err); code != "" { // lane D7: not a Relay problem
			return nil, &verbFailure{exit: verbExitError, code: code, message: relayTransportErrorMessage(err), cause: err,
				next: "Nothing was sent. Tell the user the message in plain words (it names the fix); try again only after they say it is fixed."}
		}
		if errors.Is(err, errDeviceNeedsRePair) {
			return nil, &verbFailure{exit: verbExitError, code: "PAIR_AGAIN", message: relayTransportErrorMessage(err), cause: err,
				next: "Nothing was sent. Tell the user this computer needs to be paired again once (the message says what it takes) and give them the command in the message to run in their own terminal; try again after they say it is done."}
		}
		return nil, errors.New(relayTransportErrorMessage(err))
	}
	s := relaySessionOn(paths, cfg, transport, ctx, cancel)
	s.call = opts.call
	return s, nil
}

// relaySessionOn: a session on a transport already selected (relay core's
// helper-create verification uses the command's own). Every session request
// carries its own deadline, so the session's copy of the client drops the
// client-wide timeout: one shorter than a request's deadline cut the gate's
// wait poll, which the App holds for 25 s, at the pairing client's 20 s (#1183).
func relaySessionOn(paths runtimePaths, cfg runtimeConfig, transport relayTransportSelection, ctx context.Context, cancel context.CancelFunc) *relaySession {
	client := *transport.Client
	client.Timeout = 0
	transport.Client = &client
	return &relaySession{
		paths:      paths,
		cfg:        cfg,
		transport:  transport,
		server:     cfg.profileName(),
		ctx:        ctx,
		cancel:     cancel,
		slots:      make(chan struct{}, relaySessionMaxConcurrent),
		memo:       map[string]*relayMemo{},
		warmFailed: map[string]bool{},
	}
}

// close ends the session, drops the idle connections its reads kept, and
// saves what the place index learned.
func (s *relaySession) close() {
	s.cancel()
	s.transport.Client.CloseIdleConnections()
	if s.placeIdx != nil {
		s.placeIdx.save()
	}
}

// coreGET reads one Home Assistant REST path and returns the upstream status
// and body from the Relay envelope.
func (s *relaySession) coreGET(path string) (int, json.RawMessage, error) {
	data, err := s.read("core", map[string]any{"method": http.MethodGet, "path": path})
	return coreStatus(path, data, err)
}

func coreStatus(path string, data json.RawMessage, err error) (int, json.RawMessage, error) {
	if err != nil {
		return 0, nil, err
	}
	var core struct {
		Status int             `json:"status"`
		Body   json.RawMessage `json:"body"`
	}
	if err := json.Unmarshal(data, &core); err != nil || core.Status == 0 {
		return 0, nil, fmt.Errorf("Relay core response for %s has no upstream status", path)
	}
	return core.Status, core.Body, nil
}

func (s *relaySession) ws(payload map[string]any) (json.RawMessage, error) {
	return s.read("ws", payload)
}

// wsDecode reads one WS result into `into`; what names it in parse errors.
func (s *relaySession) wsDecode(payload map[string]any, into any, what string) error {
	data, err := s.ws(payload)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("cannot parse %s: %w", what, err)
	}
	return nil
}

// read checks the I1 allowlist, then sends each distinct request at most once
// per session; concurrent identical callers share one in-flight request.
// What a consumer was answered stays for the session, a failure too, so a
// plan's evaluation, basis, and replay agree (fail closed).
func (s *relaySession) read(endpoint string, payload map[string]any) (json.RawMessage, error) {
	return s.readAs(endpoint, payload, false)
}

// warmRead sends a read ahead of its consumer (warm reads, prefetches,
// batches). Its answer is the consumer's, Home Assistant's own refusal too;
// when it gets no answer nobody has used that failure yet, so it is never
// handed on: the consumer reads again (#1299, the first lamp call refused).
func (s *relaySession) warmRead(endpoint string, payload map[string]any) (json.RawMessage, error) {
	return s.readAs(endpoint, payload, true)
}

func (s *relaySession) warmWS(payload map[string]any) { _, _ = s.warmRead("ws", payload) }

func (s *relaySession) warmCoreGET(path string) (int, json.RawMessage, error) {
	data, err := s.warmRead("core", map[string]any{"method": http.MethodGet, "path": path})
	return coreStatus(path, data, err)
}

func (s *relaySession) readAs(endpoint string, payload map[string]any, warm bool) (json.RawMessage, error) {
	if err := checkReadOnlyRequest(endpoint, payload); err != nil {
		return nil, err
	}
	body, err := json.Marshal(payload) // map keys sort: a canonical memo key
	if err != nil {
		return nil, err
	}
	key := endpoint + " " + string(body)
	for {
		s.mu.Lock()
		replaying := s.replay != nil
		if replaying { // replayReads: only the preview's reads, as they went
			answered, made := s.replay[key]
			s.diverged = s.diverged || !made
			if !answered {
				s.mu.Unlock()
				return nil, errNotReplayed
			}
		}
		m, ok := s.memo[key]
		if !ok {
			m = &relayMemo{done: make(chan struct{}), warm: warm}
			s.memo[key] = m
		}
		s.mu.Unlock()
		if ok {
			<-m.done
			if !warm && m.warm && !answered(m.err) { // a warm read's failure: settle dropped it, read again
				continue
			}
		} else {
			switch endpoint {
			case helperOptionsEndpoint:
				m.data, m.err = s.helperOptions(body)
			case yamlHelpersEndpoint:
				m.data, m.err = s.yamlHelpers(body)
			default:
				m.data, m.err = s.readOnceMore(endpoint, body, warm)
			}
			s.settle(key, m)
		}
		s.lost(replaying, m.err)
		return m.data, m.err
	}
}

// settle ends a read: a warm read that got no answer leaves no entry, only
// the note that it was made (a cut preview's replay fails it as it did).
func (s *relaySession) settle(key string, m *relayMemo) {
	s.mu.Lock()
	if m.warm && !answered(m.err) && s.memo[key] == m {
		delete(s.memo, key)
		s.warmFailed[key] = true
	}
	s.mu.Unlock()
	close(m.done)
}

// readVerbSupervisorPaths: the Supervisor reads of the update advisor and the
// check-up; App store entries and App stats are matched by route.
var readVerbSupervisorPaths = []string{"/resolution/info", "/host/info", "/addons", "/core/stats", "/supervisor/stats"}

func checkReadOnlyRequest(endpoint string, payload map[string]any) error {
	switch endpoint {
	case "core":
		method, _ := payload["method"].(string)
		path, _ := payload["path"].(string)
		if len(payload) == 2 && (method == http.MethodGet && readablePath(path) || method == http.MethodPost && path == checkConfigPath) { // check_config validates, changes nothing
			return nil
		}
		return fmt.Errorf("read verbs only send core GET /api/... and check_config; refused %q %q, nothing was sent", method, path)
	case "ws":
		forced := payload["force"] == true // lovelace/config with force re-reads YAML from disk: never sent
		if wsType, _ := payload["type"].(string); readOnlyWSTypes[wsType] && !(wsType == "lovelace/config" && forced) && automaticIDsRead(payload) {
			return nil
		}
		return fmt.Errorf("WS type %q is not on the read-only allowlist; nothing was sent", payload["type"])
	case helperOptionsEndpoint: // a thermostat or hygrostat helper's options: an options flow started and aborted (tier_helper_options.go)
		if entry, _ := payload["entry_id"].(string); entry != "" && len(payload) == 1 {
			return nil
		}
		return errors.New("helper options take exactly one entry_id; nothing was sent")
	case yamlHelpersEndpoint: // the YAML helpers Home Assistant runs, read from /config (tier_yaml.go)
		if len(payload) == 0 {
			return nil
		}
		return errors.New("yaml helpers take an empty payload; nothing was sent")
	case "backups": // plan restore: loading one automation/script snapshot
		if file, _ := payload["file"].(string); payload["action"] == "load" && len(payload) == 2 && restoreDomain(file) != "" {
			return nil
		}
		return errors.New("read verbs only load automation/script config snapshots from relay backups; nothing was sent")
	case "supervisor": // the update advisor's readiness and the check-up: health, disk, Apps, their store entries and stats
		path, _ := payload["path"].(string)
		kind, slug := rawSupervisorMatch(http.MethodGet, path)
		if payload["method"] == http.MethodGet && len(payload) == 2 && (slices.Contains(readVerbSupervisorPaths, path) ||
			kind == "read" && slug != "" && (strings.HasPrefix(path, "/store/addons/") || strings.HasSuffix(path, "/stats"))) {
			return nil
		}
		return errors.New("read verbs only send the update advisor's and the check-up's Supervisor reads; nothing was sent")
	default:
		return fmt.Errorf("read verbs never use relay %s; nothing was sent", endpoint)
	}
}

// GET surfaces that act or stream rather than read: a webhook GET can fire
// automations, the proxies stream media, backups download archives.
var readDeniedPrefixes = []string{"/api/webhook", "/api/hassio", "/api/camera_proxy", "/api/image_proxy",
	"/api/media_player_proxy", "/api/tts_proxy", "/api/backup", "/api/stream"}

// plainRelayPath: no character the Relay's URL parse would strip or rewrite
// before Home Assistant sees the path (whitespace, controls, backslash, a
// #fragment), so the path checked here is the path that is sent.
func plainRelayPath(raw string) bool {
	return !strings.ContainsFunc(raw, func(r rune) bool { return r <= ' ' || r == 0x7f || r == '\\' || r == '#' })
}

// readablePath checks the decoded, normalized path: under /api/, no dot
// segments or doubled slashes, and not a denied surface.
func readablePath(raw string) bool {
	if !plainRelayPath(raw) {
		return false
	}
	pathPart, _, _ := strings.Cut(raw, "?")
	decoded, err := url.PathUnescape(pathPart)
	if err != nil || !strings.HasPrefix(decoded, "/api/") || path.Clean(decoded) != decoded {
		return false
	}
	for _, denied := range readDeniedPrefixes {
		if strings.HasPrefix(decoded, denied) {
			return false
		}
	}
	return true
}

func (s *relaySession) send(endpoint string, body []byte) (json.RawMessage, error) {
	return s.sendWithin(endpoint, body, relaySessionRequestTimeout)
}

// sendWithin is send with a caller-chosen per-request bound (verification
// reads must not outlast their window).
func (s *relaySession) sendWithin(endpoint string, body []byte, timeout time.Duration) (json.RawMessage, error) {
	s.mu.Lock() // renewBudget may swap it
	ctx := s.ctx
	s.mu.Unlock()
	return s.sendIn(ctx, endpoint, body, timeout)
}

// sendIn is sendWithin under parent instead of the session budget (the
// phone confirmation waits longer than that budget).
func (s *relaySession) sendIn(parent context.Context, endpoint string, body []byte, timeout time.Duration) (json.RawMessage, error) {
	return s.exchange(parent, endpoint, body, timeout, true)
}

// exchange sends one request; retry sends a read that got no answer from
// the Relay once more (R4). The helper options' flow start and abort go
// once (tier_helper_options.go).
func (s *relaySession) exchange(parent context.Context, endpoint string, body []byte, timeout time.Duration, retry bool) (json.RawMessage, error) {
	select {
	case s.slots <- struct{}{}:
	case <-parent.Done():
		return nil, fmt.Errorf("HA NOVA read budget of %s exceeded", relaySessionOverallTimeout)
	}
	defer func() { <-s.slots }()
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	// A read that may go twice (retry; the one-shot callers start or abort
	// a flow) is replayable for Go too: sent again on a new connection when
	// a kept one turns out closed (an idempotency key that is never sent).
	read := func() (*http.Response, error) {
		req, err := newRelayRequest(ctx, s.transport, endpoint, body)
		if err != nil {
			return nil, err
		}
		if retry {
			req.Header["X-Idempotency-Key"] = nil
		}
		return s.transport.Client.Do(req)
	}
	resp, err := read()
	// R4: a read that got no answer from the Relay goes once more inside its
	// own deadline, one after another and a pause apart: a session's
	// parallel reads that a port forward with a small accept backlog (a VM's
	// NAT) dropped together were dropped together again when they all went
	// once more at the same moment (#1358).
	if err != nil && retry && readNoRelayAnswer(s.transport.Via, err) {
		turn := s.redialTurn()
		select {
		case turn <- struct{}{}:
			defer func() { <-turn }() // after the body is closed: the next one may take this connection
			if linkRetryWait(ctx, linkRequestRetryMinLeft) {
				resp, err = read()
			}
		case <-ctx.Done():
			err = ctx.Err()
		}
	}
	if err != nil {
		err = sendTransportError(s, endpoint, err)
		s.mu.Lock()
		if !s.answered && s.unreachable == nil {
			s.unreachable = err
		}
		s.mu.Unlock()
		return nil, err
	}
	s.mu.Lock()
	s.answered = true
	s.mu.Unlock()
	defer resp.Body.Close()
	s.noteVersion(resp.Header)
	if isHTTPRedirect(resp.StatusCode) {
		return nil, fmt.Errorf("Relay answered HTTP %d (redirect); redirects are never followed", resp.StatusCode)
	}
	raw, err := readAllLimited(resp.Body, maxRelayResponseBytes)
	if s.transport.Via == relayViaLocal && localRelayRefusedCredential(resp.StatusCode, raw, s.cfg.demoToken != "") {
		return nil, errors.New(localRelayAuthRepairMessage(resp.StatusCode, resp.Header, s.server, s.cfg))
	}
	if err == nil {
		raw, err = normalizeUTF8Bytes(raw, "Relay response")
	}
	if err != nil {
		return nil, err
	}
	// Every verb read: no webhook id (the phone listener needs its action ids).
	raw = redactSecrets(raw, false)
	var envelope struct {
		OK    *bool           `json:"ok"`
		Data  json.RawMessage `json:"data"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &envelope) != nil || envelope.OK == nil {
		return nil, fmt.Errorf("Relay %s response (HTTP %d) is not a valid result envelope", endpoint, resp.StatusCode)
	}
	if !*envelope.OK || resp.StatusCode < 200 || resp.StatusCode > 299 { // only a 2xx with ok: true is a result
		return nil, &relayCallError{endpoint: endpoint, status: resp.StatusCode, code: envelope.Error.Code, message: envelope.Error.Message}
	}
	return envelope.Data, nil
}

// sendTransportError words a failure that got no HTTP response at all.
func sendTransportError(s *relaySession, endpoint string, err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded) && s.transport.Via != relayViaCloud: // no answer in time: same plain say
		return relayReadTimeout{s.noAnswer(fmt.Sprintf("Relay %s read timed out (%s per request, %s overall); nothing was changed", endpoint, relaySessionRequestTimeout, relaySessionOverallTimeout))}
	case errors.Is(err, context.DeadlineExceeded):
		return relayReadTimeout{fmt.Errorf("Relay %s read timed out (%s per request, %s overall); nothing was changed", endpoint, relaySessionRequestTimeout, relaySessionOverallTimeout)}
	case s.transport.Via == relayViaCloud:
		// Cloud round-tripper failures (device rejected, session expired)
		// carry their own sanitized wording; the local "is the App running"
		// hint would point at a fake host.
		return cloudProblemForError(err)
	}
	if relayIdentityFailure(err) { // not "is the App running": the Relay's identity needs checking
		return errors.New(relayConnectErrorMessage(s.transport.BaseURL, err, s.cfg.demoToken != ""))
	}
	return s.noAnswer(relayConnectErrorMessage(s.transport.BaseURL, err, s.cfg.demoToken != ""))
}

// noAnswer: the Relay gave no answer; relayUnreachableError (the plain
// "is the App running" say) only for the user's own home, not the demo's.
func (s *relaySession) noAnswer(message string) error {
	if s.cfg.demoToken != "" {
		return errors.New(message)
	}
	return relayUnreachableError(message)
}

// relayIdentityFailure: something answered, but not as the pinned TLS Relay
// (a changed pin, an untrusted certificate, or plain HTTP on a TLS endpoint).
func relayIdentityFailure(err error) bool {
	var verify *tls.CertificateVerificationError
	var authority x509.UnknownAuthorityError
	var host x509.HostnameError
	var record tls.RecordHeaderError
	return errors.Is(err, errPinMismatch) || errors.As(err, &verify) || errors.As(err, &authority) || errors.As(err, &host) || errors.As(err, &record)
}

// relayUnreachableError: no HTTP answer from a local Relay. Its message keeps
// the address and the doctor hint for diagnosis; a verb envelope adds the
// plain relayUnreachableSay for the user (F2: agents pasted both).
type relayUnreachableError string

func (e relayUnreachableError) Error() string { return string(e) }

const relayUnreachableSay = "HA NOVA can't reach the NOVA Relay App in Home Assistant right now. Check in Home Assistant (Settings → Apps) that it is running, then ask me to try again."

// unreachableError is the transport failure of an invocation in which the
// Relay never answered: an operational error (exit 1), not partial data.
func (s *relaySession) unreachableError() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answered {
		return nil
	}
	return s.unreachable
}

// noteVersion keeps the Relay version a response header names.
func (s *relaySession) noteVersion(header http.Header) {
	if version := header.Get(relayVersionHeader); version != "" {
		s.mu.Lock()
		s.relayVersion = version
		s.mu.Unlock()
	}
}

// version returns the Relay version seen in any response header, or "".
func (s *relaySession) version() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.relayVersion
}

// relayCallError is a Relay result envelope with ok:false. The message keeps
// Home Assistant's own error code (e.g. "not_found") for callers to inspect.
type relayCallError struct {
	endpoint string
	status   int
	code     string
	message  string
}

func (e *relayCallError) Error() string {
	return fmt.Sprintf("relay %s failed (HTTP %d, %s): %s", e.endpoint, e.status, e.code, e.message)
}

// isUpstreamUnknownCommand: Home Assistant does not know the WS command
// (an older core).
func isUpstreamUnknownCommand(err error) bool {
	var call *relayCallError
	return errors.As(err, &call) && strings.Contains(call.message, "unknown_command")
}

func isUpstreamNotFound(err error) bool {
	var call *relayCallError
	return errors.As(err, &call) && strings.Contains(call.message, "not_found")
}
