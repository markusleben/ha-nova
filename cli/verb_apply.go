package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const callUsage = `ha-nova call <domain.service> [<entity_id>…] [--match "<phrase>"] [--area <area_id>] [--device <device_id>] [--set k=v]… [--data-file <file>] [--response] [--skill <owner>] [--then-restart]`

const callHelp = callUsage + `

Plans the call like "plan call". An ordinary call — up to 10 named targets,
a room's lights (up to 30), or a targetless call, nothing behind it — runs
now: exactly one request, never retried, then verified. Anything else stores
the plan and exits 3; run "ha-nova apply" after the user confirms the preview
(or types the one-time code).
Exit: 0 verified/accepted, 3 needs confirmation, 4 refused, 5 ambiguous or
not found, 6 unverified/failed, 7 outcome unknown (verify; never retry).`

const applyUsage = "ha-nova apply [--confirm <code>] --plan <id> [--wait]"

const applyHelp = applyUsage + `

Executes a stored plan once. Apply claims the plan, checks expiry and server,
re-plans from the stored request, and sends nothing when anything changed
(exit 2 with a new plan). A preview plan needs no code: running apply IS the
confirmation step, so run it only after the user confirmed that preview. A
typed plan needs --confirm with the four-digit one-time code the user typed
(spaces ignored; three wrong codes discard the plan; that counter guards
against slips, not tampering). A typed plan with "channel": "window" takes
no code: apply opens a confirmation window on this computer and waits for
the user (up to 90 s); where a phone is linked, the phone asks at the same
time and the first answer counts; if the window can't open, the phone alone
decides, else apply returns a new plan. One with "channel": "phone" sends
Confirm/Cancel to the phone linked to HA NOVA (Companion app) and waits the
same way. With --wait, apply waits for the person's answer as long as the
ask stays open (3 minutes after it opens) instead of about 90 s: give the
command 10 minutes. After apply, "plan.channel" says where the user confirmed.
Config plans (plan write/delete/revert) save the config once and send no
reload, wait read-only until Home Assistant has loaded it (a delete: until
it stopped), and verify; an update lands on the undo stack, and a delete (and
every dashboard save) takes a config snapshot first (--no-snapshot only
after that snapshot failed and the user chose to proceed without one).
Rooms plans (plan rooms, or plan revert of a rooms record) set each device's
area once; when one write fails, the earlier ones are put back, and the
result names anything that could not be. Raw plans (plan raw) send their
items in order, each checked again right before it is sent, and stop at the
first one that does not go through (--no-snapshot after a failed leading save).
Exit: 0 verified/accepted, 2 drift, 3 still waiting for the user's OK (run
the same apply again: it joins the same ask), 4 refused/missing/expired/wrong code,
5 target gone, 6 unverified/failed, 7 outcome unknown (verify; never retry).`

var planIDPattern = regexp.MustCompile(`^p_[0-9a-f]{12}$`)

// reauthSettle: Home Assistant opens a reauth flow asynchronously after the
// failing call; one re-read after this pause correlates it.
var reauthSettle = 2 * time.Second

func runCallCommand(paths runtimePaths, args []string) int { return callVerb(nil, paths, args) }

func callVerb(call *verbCall, paths runtimePaths, args []string) int {
	return runCallVerb(call, paths, "call", "call", callHelp, args, func(s *relaySession, env *verbEnvelope, req planCallRequest) error {
		e, plan, err := computeCallPlan(s, env, req)
		if noChangeCall(e, env, req, err) { // nothing to confirm or send (call_no_change.go)
			return nil
		}
		if err != nil {
			return err
		}
		if e.level != tierOrdinary {
			return savePlan(paths, plan, s.transport.Credential) // exit 3: confirmation through apply
		}
		if frozeNothing(req, plan.Action) { // defense in depth: such a plan is typed anyway
			return refused("UNRESOLVED_TARGET", "the call named targets but froze none")
		}
		env.Plan = nil // fast path: the plan is never stored, so no id to apply
		return executeAction(s, e, env, plan.Action)
	})
}

func runApplyCommand(paths runtimePaths, args []string) int { return applyVerb(nil, paths, args) }

func applyVerb(call *verbCall, paths runtimePaths, args []string) int {
	req, exit, ok := parseApplyArgs(call, args)
	if !ok {
		return exit
	}
	env, exit, asked := confirmByWindow(paths, req.opts, req.id, req.noSnapshot)
	if !asked {
		env, exit, asked = confirmByPhone(paths, req.opts, req.id, req.noSnapshot)
	}
	return finishApply(paths, req, env, exit, asked)
}

type applyRequest struct {
	opts             verbOptions
	id, code         string
	noSnapshot, wait bool
}

// applyFullWait: apply --wait waits as long as the ask stays open (it opens
// after a check of up to cliCheckBudget), not cliWindowWait. Opt-in: a host
// that ends a command after 120 s would cut it after the person's OK.
func applyFullWait() time.Duration { return cliCheckBudget + gateAskLife }

// askFullLife: apply --wait on the command line: the ask's wait counts from
// when the App opened (or moved) it, not from the command's start.
var askFullLife bool

// applyWaitBudget: what a next step that runs apply --wait tells the host.
const applyWaitBudget = "give the command up to 10 minutes, in Claude Code timeout 600000"

func parseApplyArgs(call *verbCall, args []string) (req applyRequest, exit int, ok bool) {
	req.opts.call = call
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	addVerbFlags(fs, &req.opts)
	fs.StringVar(&req.id, "plan", "", "plan id from plan/call (p_ + 12 hex)")
	fs.StringVar(&req.code, "confirm", "", "the one-time code from HA NOVA, exactly as the user typed it (typed plans only)")
	fs.BoolVar(&req.noSnapshot, "no-snapshot", false, "delete plans: proceed without the pre-delete config snapshot (only after the user chose that)")
	fs.BoolVar(&req.wait, "wait", false, "wait for the person's answer as long as the ask stays open (give the command 10 minutes)")
	positional, err := parseVerbArgs(fs, &req.opts, args, applyHelp)
	if err == nil && (len(positional) != 0 || !planIDPattern.MatchString(req.id)) {
		err = errors.New("Usage: " + applyUsage)
	}
	if err != nil {
		return req, verbUsageError(call, "apply", err), false
	}
	if req.wait && (call == nil || call.terminal) { // an MCP or chat call keeps its own wait (mcp_server.go)
		windowWait, askFullLife = applyFullWait(), true
	}
	return req, 0, true
}

// finishApply applies unless a window or phone already answered (asked),
// prints, and then tells the phone how it ended.
func finishApply(paths runtimePaths, req applyRequest, env verbEnvelope, exit int, asked bool) int {
	if done := phoneApplied; done != nil { // the phone hears how it ended, even after a panic (unclear)
		phoneApplied = nil
		if !asked {
			exit, env.Status = verbExitUnknown, ""
		}
		defer func() { done(env, exit) }()
	}
	if !asked {
		env, exit = applyPlan(paths, req.opts, req.id, req.code, req.noSnapshot)
		if humanWhere != "" && env.Plan != nil && env.Status != "drift" && env.Status != "needs_confirmation" {
			env.Plan.Channel = humanWhere // where the human confirmed; a drift's plan stays a new ask
		}
	}
	defer func() { humanAnswer, humanWhere, askedRoute = "", "", nil }()
	env.allReasons = req.opts.allReasons
	if !printVerbEnvelope(req.opts.call, env) {
		return verbExitError
	}
	return exit
}

// applyPlan runs the spec §2.1 apply order: claim (I8), expiry, server,
// empty-target guard, code (I2), recompute (I3), one execution (I6, I7).
func applyPlan(paths runtimePaths, opts verbOptions, id, code string, noSnapshot bool) (env verbEnvelope, exit int) {
	env = verbEnvelope{SchemaVersion: 1, Verb: "apply", Status: "ok"}
	fail := func(err error) (verbEnvelope, int) {
		exit := setVerbError(&env, err)
		return env, exit
	}
	open := filepath.Join(planDir(paths), id+".json")
	peek, err := readPlanFile(open)
	if err != nil {
		if next := demoPlanGone(paths, opts, verbNow()); next != "" {
			return fail(refusedWith("PLAN_RESET", "plan "+id+" is missing: the demo house resets every hour at :00 and drops its open plans", next))
		}
		return fail(refused("PLAN_NOT_FOUND", "plan "+id+" is missing, expired, or already used"))
	}
	if opts.serverSet && opts.server != peek.Server {
		return fail(refused("SERVER_MISMATCH", fmt.Sprintf("plan %s belongs to server %q, not %q", id, peek.Server, opts.server)))
	}
	opts.server, opts.serverSet = peek.Server, true
	if thenRestartPlan(peek) && opts.call != nil && !opts.call.terminal { // before the claim: the computer's plan stays
		return fail(thenRestartChat())
	}
	s, err := newApplySession(paths, opts, peek)
	if err != nil {
		return fail(err)
	}
	defer s.close()
	env.Server = s.server
	defer func() { env.Notices = append(env.Notices, verbNotices(paths, s.cfg.demoToken != "", s.version())...) }()

	// Claim: one atomic rename; whoever loses sends nothing (I8).
	claimed := filepath.Join(planDir(paths), fmt.Sprintf("%s.claimed-%d", id, os.Getpid()))
	if err := os.Rename(open, claimed); err != nil {
		return fail(refused("PLAN_CLAIMED", "plan "+id+" was already claimed or used"))
	}
	consumed := true // a claimed plan is never reused, except to retry a mistyped code
	defer func() {
		if consumed {
			_ = os.Remove(claimed)
			s.gateDropKept(id) // an ask kept for it can't be used any more (gate_ask_join.go)
		}
	}()
	plan, err := readPlanFile(claimed)
	expires, timeErr := time.Parse(time.RFC3339, plan.ExpiresAt)
	request, config := plan.Request, plan.ConfigRequest
	// The file is untrusted beyond its hash: kind, version, and the stored
	// request are re-validated exactly as a fresh plan would be.
	valid := err == nil && timeErr == nil && plan.ID == id && plan.SchemaVersion >= 1 &&
		(plan.Channel == channelChat || plan.Channel == channelForm || humanChannel(plan.Channel) || plan.SchemaVersion < planSchemaVersion)
	isCall := valid && plan.Kind == "call" && config == nil && request.validate() == nil && request.ThenRestart == plan.Action.ThenRestart
	isConfig := valid && config != nil && config.Op == plan.Kind && config.ConfigID != "" && config.validate() == nil
	isRooms := valid && plan.Kind == "rooms" && config == nil && plan.RoomsRequest != nil && plan.RoomsRequest.validate() == nil
	isRaw := valid && plan.Kind == "raw" && config == nil && plan.RoomsRequest == nil && validateRawRequests(plan.RawRequests) == nil
	isBatch := valid && plan.Kind == "batch" && config == nil && plan.RoomsRequest == nil && plan.RawRequests == nil && validBatchMembers(plan.BatchMembers) == nil
	switch {
	case !isCall && !isConfig && !isRooms && !isRaw && !isBatch:
		return fail(refused("PLAN_INVALID", "plan "+id+" cannot be read or is not a valid plan"))
	case chatPlanFailure(plan) != nil: // ha-nova serve: this user's level now (mcp_serve_levels.go); the plan stays
		if os.Rename(claimed, open) == nil {
			consumed = false
		}
		return fail(chatPlanFailure(plan))
	case isCall && plan.Action.ThenRestart && opts.call != nil && !opts.call.terminal: // swapped in since the peek
		return fail(thenRestartChat())
	case isCall && staticRefusal(request) != nil:
		return fail(refuse(&env, *staticRefusal(request)))
	case !verbNow().Before(expires):
		return fail(batchRefusal(isBatch, refused("PLAN_EXPIRED", "plan "+id+" expired "+sayAgo(verbNow().Sub(expires)))))
	case expires.After(verbNow().Add(planTTL + time.Minute)):
		// The plan file is user-writable; a far-future expiry would turn the
		// 4-digit code into an unbounded online brute force. No plan is ever
		// valid longer than its TTL, so refuse one claiming to be.
		return fail(batchRefusal(isBatch, refused("PLAN_EXPIRED", "plan "+id+" has an expiry beyond its lifetime")))
	case plan.SchemaVersion != planSchemaVersion: // its code scheme is gone: never typed against a new one
		return fail(refused("PLAN_EXPIRED", "plan "+id+" was made by an earlier HA NOVA version"))
	case plan.Server != s.server:
		return fail(refused("SERVER_MISMATCH", fmt.Sprintf("plan %s belongs to server %q", id, plan.Server)))
	case isCall && frozeNothing(request, plan.Action):
		return fail(refused("UNRESOLVED_TARGET", "the plan named targets but froze none"))
	case noSnapshot && !plan.SnapshotFailed: // only a delete or a dashboard save takes a snapshot that can fail
		if os.Rename(claimed, open) == nil {
			consumed = false
		}
		return fail(refused("NO_SNAPSHOT_NOT_OFFERED", "--no-snapshot applies only after this plan's snapshot failed and the user chose to proceed without one"))
	case plan.Tier == tierTyped.String() && !planSealed(plan, s.transport.Credential):
		// An edited channel (form → chat) would open argv codes to guessing; an
		// edited prompt would show a form plan's code next to another action.
		return fail(refused("PLAN_INVALID", "plan "+id+" was changed after it was made"))
	case plan.Tier == tierTyped.String() && plan.Channel == channelForm && humanAnswer == "":
		// Made where the client shows forms: only the human's answer in that
		// form confirms it, never a code from argv (spec §3). No attempt is used.
		if os.Rename(claimed, open) == nil {
			consumed = false
		}
		return fail(refused("CONFIRM_IN_FORM", "plan "+id+" is confirmed in the confirmation form of the app it was planned in, not with a typed code"))
	}

	// Recompute the whole plan from the stored request (I3). A typed plan
	// keeps its sealed channel: re-detecting (a phone lookup) could refuse a
	// plan the human just confirmed.
	if plan.Tier == tierTyped.String() {
		defer func(saved string) { planChannel = saved }(planChannel)
		planChannel = plan.Channel
		s.lang, s.words = plan.Lang, plan.Words // sealed: the re-plan speaks the language and words the human read
	}
	var e *tierEngine
	var ctx configContext
	var batch batchReplan
	compute := func(env *verbEnvelope) (fresh storedPlan, err error) {
		switch {
		case isBatch:
			batch, fresh, err = computeBatchPlan(paths, s, env, plan.BatchMembers)
		case isCall:
			e, fresh, err = computeCallPlan(s, env, request)
		case isRooms:
			e, fresh, err = computeRoomsPlan(s, env, *plan.RoomsRequest)
		case isRaw:
			e, fresh, err = computeRawPlan(s, env, plan.RawRequests)
		default:
			e, fresh, ctx, err = computeConfigPlan(paths, s, env, *config)
		}
		return fresh, err
	}
	// release hands the claimed plan back after a failure before anything
	// reached Home Assistant, so the same apply can be retried.
	release := func(err error) error {
		var failure *verbFailure
		if errors.Is(err, errNothingSent) && errors.As(err, &failure) {
			if consumed = os.Rename(claimed, open) != nil; consumed {
				failure.next = "Nothing was sent, so retrying is safe: " + replan
			}
			confirmedNotSent(failure, plan, s.server, !consumed)
		}
		return err
	}
	typed, chatCode := typedCode(code), plan.Channel == channelRelay && code != "" && humanAnswer == "" && gateKeptCode(paths, id)
	if chatCode && fourDigits.MatchString(typed) {
		s.gateCode = typed // the App's chat code for this plan's kept ask, which only the App checks (gate_code.go)
	} else if plan.Channel == channelRelay && (code != "" || humanAnswer != "") { // no code exists: the gate's ask confirms it (gateBeforeSend)
		if os.Rename(claimed, open) == nil {
			consumed = false
		}
		if chatCode { // not four digits: it can never match, so the App counts no try
			return fail(refused("CODE_REQUIRED", "this step needs the four digits of the one-time code HA NOVA showed, typed by the user"))
		}
		return fail(refusedWith("CONFIRM_IN_HOME_ASSISTANT", "plan "+id+" is confirmed on the linked phone or in Home Assistant, not with a typed code",
			"Run ha-nova apply --plan "+id+" --wait again without --confirm ("+applyWaitBudget+"): HA NOVA asks the user on their linked phone or in Home Assistant. Never ask the user for a code."))
	}
	// A typed plan confirmed through the gate asks first, with the requests
	// of the stored plan its fields still hash to. Its one full recheck runs
	// after the person's answer and decides: nothing is sent unless it still
	// confirms the plan on the very bytes the person approved
	// (gateStillApproved). A recheck before the ask would only delay it.
	askFirst := plan.Channel == channelRelay && plan.Tier == tierTyped.String()
	var asked []gateRequest
	if askFirst {
		if !memberIntact(plan) {
			return fail(refused("PLAN_INVALID", "plan "+id+" does not match its own hash"))
		}
		var stored batchReplan
		for _, m := range plan.BatchMembers {
			stored.members = append(stored.members, batchMember{stored: m, fresh: m})
		}
		if asked, err = gateBeforeSend(s, plan.Channel, plan, stored, confirmText(plan, noSnapshot)); err != nil {
			return fail(release(err))
		}
		s.forgetReads() // the recheck reads Home Assistant as it is after the answer
	}
	check := recheck
	if plan.Channel == channelRelay && !askFirst { // the gate asks the person next (gateBeforeSend)
		check = recheckBeforeAsk
	}
	fresh, err := check(s, &env, plan, compute)
	var expected *verbFailure
	if err != nil && !errors.As(err, &expected) {
		return fail(release(nothingSent(err))) // the Relay is unreachable: nothing was sent
	}
	if err != nil {
		return fail(err)
	}
	identity, confirmed := fresh.Hash, stillConfirmed(plan, fresh) // the stored hash once its fields are proven to make it (sameAsConfirmed)
	if confirmed {
		identity = plan.Hash
	}
	if !confirmed && isBatch {
		return fail(refused("PLAN_INVALID", "plan "+id+" does not match its own hash"))
	}
	if !confirmed { // a diverged replay too, whatever its hash (recheck)
		// It got there meanwhile: nothing to send or re-confirm — only for the
		// very targets the user confirmed (a changed area is a new preview).
		if isCall && slices.Equal(fresh.Action.EntityIDs, plan.Action.EntityIDs) && alreadyDone(e, &env, fresh.Action) {
			markNoChange(e, &env, fresh.Action)
			return env, verbExitOK
		}
		changed := driftSay(e, &env, plan, fresh)
		if fresh.Prompt != "" { // a confirmation form shows it without the preview (mcp_confirm.go)
			title, rest, _ := strings.Cut(fresh.Prompt, "\n\n") // a block of its own, under the window's question
			fresh.Prompt = title + "\n\n" + changed + "\n\n" + rest
		}
		if err := savePlan(paths, fresh, s.transport.Credential); err != nil {
			return fail(err)
		}
		if env.Say == "" && isCall { // the new plan may need no confirmation; a drift still does
			env.Say = confirmationSay(e, &env, fresh, "")
		}
		if env.Say != "" {
			env.Say = changed + " " + env.Say
		}
		next := "Show the new `say` (it starts with what changed) and ask again with its new code (no code: follow next_step; a relative ask: plan it fresh from the new value). If it changes again, stop and tell the user. Never run it another way (raw requests, another skill, the fallback)."
		if askFirst && asked != nil { // the person already said OK to the old preview
			env.Say = strings.TrimSpace(confirmT(textLang(fresh), "say.drift_after_ok") + " " + env.Say)
			next = "The user already confirmed the old preview; that OK was not used and nothing was sent. " + next
		}
		return fail(&verbFailure{exit: verbExitDrift, status: "drift", code: "PLAN_DRIFT",
			message: "something changed since the preview; nothing was sent and the old plan is gone",
			next:    next})
	}
	// From here every envelope shows the STORED plan: the recompute's own
	// id and code were never saved, and typing them would burn this plan.
	env.Say, env.NextStep = "", "" // they name the recompute's code or id
	// A language notice is about the recompute's ask, which is never shown.
	env.Notices = slices.DeleteFunc(env.Notices, func(n verbNotice) bool { return n.Kind == "language" })
	env.Plan = &verbPlan{ID: plan.ID, Hash: identity, ExpiresAt: plan.ExpiresAt, Confirm: fresh.Confirm}
	// Identity, tier, and code come from the recompute (or the stored plan it
	// still is) and nonce, never unchecked file fields (I2).
	idHex := planIdentity(strings.TrimPrefix(identity, "sha256:"), plan.Nonce)
	if plan.ID != "p_"+idHex[:12] || plan.Tier != fresh.Tier {
		return fail(refused("PLAN_INVALID", "plan "+id+" does not match its own hash"))
	}
	wantCode := ""
	if humanAnswer != "" { // the human's answer in a form or window replaces any argv code
		code = humanAnswer
	}
	if fresh.Tier == tierTyped.String() && plan.Channel != channelRelay {
		wantCode = confirmCode(s.transport.Credential, idHex, plan.Channel, plan.ExpiresAt)
		if humanChannel(plan.Channel) && humanAnswer == "" { // its code was never shown: no attempt is used
			if os.Rename(claimed, open) == nil {
				consumed = false
			}
			if plan.Channel == channelPhone {
				return fail(refusedWith("CONFIRM_ON_PHONE", "plan "+id+" is confirmed on the phone linked to HA NOVA, not with a typed code",
					"Run ha-nova apply --plan "+id+" --wait again without --confirm ("+applyWaitBudget+"): it sends the confirmation to their phone. Never ask the user for a code."))
			}
			return fail(refusedWith("CONFIRM_IN_WINDOW", "plan "+id+" is confirmed in a window on this computer, not with a typed code",
				"Run ha-nova apply --plan "+id+" --wait again without --confirm ("+applyWaitBudget+"): it opens the confirmation window on this computer. Never ask the user for a code."))
		}
		switch typed := typedCode(code); {
		case !fourDigits.MatchString(typed): // nothing, or not four digits: it can never match, so no attempt is used
			if os.Rename(claimed, open) == nil {
				consumed = false
			}
			return fail(refused("CODE_REQUIRED", "this plan needs the four digits of its one-time code from HA NOVA, typed by the user"))
		case typed != wantCode:
			// The counter lives in the plan file and limits slips, not editors.
			// That is enough: a chat plan's code is in `say`, and a form plan
			// (its channel sealed above) never takes an argv code.
			if plan.Mismatches++; plan.Mismatches >= 3 {
				return fail(batchRefusal(isBatch, refused("PLAN_INVALIDATED", "three wrong one-time codes; the plan is gone")))
			}
			if writePlanFile(claimed, plan) == nil && os.Rename(claimed, open) == nil {
				consumed = false
			}
			return fail(refused("CODE_MISMATCH", fmt.Sprintf("the one-time code does not match (%d of 3 attempts used)", plan.Mismatches)))
		}
	}
	if humanChannel(plan.Channel) {
		wantCode = "" // never shown, not even once used
	}
	env.Plan = &verbPlan{ID: plan.ID, Hash: identity, ExpiresAt: plan.ExpiresAt, Confirm: fresh.Confirm, Code: wantCode}
	if askFirst && asked != nil {
		if err := gateStillApproved(plan, fresh, nil, asked, gateFirstRequests(fresh, batch), expires); err != nil {
			return fail(err)
		}
	} else if asked, err := gateBeforeSend(s, plan.Channel, fresh, batch, confirmText(fresh, noSnapshot)); err != nil {
		return fail(release(err))
	} else if asked != nil { // approved minutes later, maybe: check it again right before the first send
		s.forgetReads()
		scratch := env
		again, err := recheck(s, &scratch, plan, compute)
		if err := gateStillApproved(plan, again, err, asked, gateFirstRequests(again, batch), expires); err != nil {
			return fail(err)
		}
		fresh = again
	}
	env.done = applyDone(e, &env, fresh, ctx)
	if isRooms {
		previewed, _ := env.Result.(roomsResult)
		if err := executeRooms(paths, s, &env, *fresh.RoomsRequest, previewed.Changes); err != nil {
			return fail(err)
		}
		return env, env.exit
	}
	if isConfig || isRaw || isBatch {
		execute := func() error { return executeConfig(paths, s, &env, *fresh.ConfigAction, ctx, noSnapshot) }
		if isRaw {
			execute = func() error { return executeRaw(paths, s, &env, fresh.RawRequests, fresh.Basis, noSnapshot) }
		}
		if isBatch {
			execute = func() error { return executeBatch(paths, s, &env, batch, noSnapshot) }
		}
		err := execute()
		if errors.Is(err, errSnapshotFailed) {
			plan.SnapshotFailed = true // nothing was deleted or saved: the plan (and a typed code) stays valid for --no-snapshot
			if writePlanFile(claimed, plan) == nil && os.Rename(claimed, open) == nil {
				consumed = false
			}
		}
		if err != nil {
			return fail(release(err))
		}
		return env, env.exit
	}
	if frozeNothing(request, fresh.Action) {
		return fail(refused("UNRESOLVED_TARGET", "the plan named targets but froze none"))
	}
	if err := executeAction(s, e, &env, fresh.Action); err != nil {
		return fail(release(err))
	}
	return env, env.exit
}

// frozeNothing: a request that named targets (ids, --match, --area,
// --device) but froze no entity must never become a targetless call, which
// Home Assistant would apply to every entity of the domain.
func frozeNothing(req planCallRequest, action planAction) bool {
	named := len(req.EntityIDs) > 0 || req.Match != "" || req.Area != "" || req.Device != ""
	return named && len(action.EntityIDs) == 0
}
