package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Adding one device by its code from chat (docs/work/2026-11-30-radio-pairing-spec.md,
// D3 and D4 option A; roadmap phase 2): Matter's matter/commission for a
// device already on the network, and Z-Wave SmartStart provisioning from the
// device's QR code (zwave_js/provision_smart_start_node), which lets the
// device join by itself once powered. Each is a raw plan of its own, a preview that every
// automation or script in the home reaching an unlock, opening, or disarm
// raises to typed (joinListeners, decision A). The code is a secret: whoever
// holds it can add or take over the device, so it stays out of the plan's
// public hash, every text, and every answer HA NOVA shows.

const (
	matterCommission = "matter/commission"
	zwaveProvision   = "zwave_js/provision_smart_start_node"
)

// pairingStacks: the WS types that add a device by its code, and the stack
// whose join they start.
var pairingStacks = map[string]string{matterCommission: "matter", zwaveProvision: "zwave_js"}

// pairingSecrets: the field of each that holds the code.
var pairingSecrets = map[string]string{matterCommission: "code", zwaveProvision: "qr_provisioning_information"}

// smartStartFields: what parseSmartStartQR fills in; nothing else is sent.
var smartStartFields = []string{"version", "securityClasses", "requestedSecurityClasses", "dsk", "genericDeviceClass", "specificDeviceClass",
	"installerIconType", "manufacturerId", "productType", "productId", "applicationVersion", "maxInclusionRequestInterval", "uuid", "supportedProtocols"}

var dskPattern = regexp.MustCompile(`^[0-9]{5}(-[0-9]{5}){7}$`)

// matterCode: a Matter QR payload (MT: and base-38 text) or an 11- or
// 21-digit manual pairing code.
var matterCode = regexp.MustCompile(`^(MT:[0-9A-Z.-]{19,120}|[0-9]{11}|[0-9]{21})$`)

// pairingType: the request's WS type when it adds a device by its code.
func pairingType(endpoint string, payload map[string]any) string {
	wsType, _ := payload["type"].(string)
	if endpoint != "ws" || pairingStacks[wsType] == "" {
		return ""
	}
	return wsType
}

// pairingShape refuses a request that adds a device in any shape but the
// strict one: Matter only a code and network_only literally true (a new
// device over Bluetooth goes through the Home Assistant phone app); Z-Wave
// only the entry and the QR code's information as parseSmartStartQR reads
// it (a device_name or area_id would make a placeholder device named by the
// DSK). Its text never repeats the code.
func pairingShape(message map[string]any) error {
	only := func(m map[string]any, keys ...string) bool {
		return !slices.ContainsFunc(slices.Collect(maps.Keys(m)), func(key string) bool { return !slices.Contains(keys, key) })
	}
	switch message["type"] {
	case zwaveProvision:
		entry, _ := message["entry_id"].(string)
		info, _ := message["qr_provisioning_information"].(map[string]any)
		dsk, _ := info["dsk"].(string)
		if entry == "" || !only(message, "type", "entry_id", "qr_provisioning_information") || !only(info, smartStartFields...) || fmt.Sprint(info["version"]) != "1" || !dskPattern.MatchString(dsk) {
			return rawRefusal("SmartStart provisioning in another shape", `plan {"type":"zwave_js/provision_smart_start_node","entry_id":"<the zwave_js entry>","qr_code_string":"<the QR code's text>"}; HA NOVA reads the code itself, and the device is named once it joined`)
		}
		return nil
	case matterCommission:
	default:
		return nil
	}
	code, _ := message["code"].(string)
	switch {
	case !only(message, "type", "code", "network_only") || message["network_only"] != true:
		return rawRefusal("Matter commissioning in another shape", `send exactly {"type":"matter/commission","code":"<the code>","network_only":true}; a new device that needs Bluetooth is added with the Home Assistant phone app`)
	case !matterCode.MatchString(code):
		return rawRefusal("Matter commissioning with a code that is no Matter pairing code", "ask for the 11- or 21-digit pairing code, or the text of the QR code starting with MT:, as the device's current app shows it")
	}
	return nil
}

// pairingIngress puts a request that adds a device by its code into its one
// shape, once, as plan raw reads it: a Matter manual code without the spaces
// and dashes it is printed with, and network_only sent as true; a Z-Wave QR
// code's text (qr_code_string) read into the information Home Assistant
// takes (parseSmartStartQR). Apply and the gate check the stored shape as it
// is. An error never repeats the code.
func pairingIngress(item *rawRequest) error {
	payload, ok := decodeObject(item.Payload)
	if !ok || pairingType(item.Endpoint, payload) == "" {
		return nil
	}
	if code, isText := payload["code"].(string); isText && !strings.HasPrefix(code, "MT:") {
		payload["code"] = strings.NewReplacer("-", "", " ", "").Replace(code)
	}
	if _, set := payload["network_only"]; !set && payload["type"] == matterCommission {
		payload["network_only"] = true
	}
	if text, isText := payload["qr_code_string"].(string); isText && payload["type"] == zwaveProvision {
		if _, both := payload["qr_provisioning_information"]; both {
			return errors.New("send the QR code's text alone, without qr_provisioning_information")
		}
		info, err := parseSmartStartQR(text)
		if err != nil {
			return err
		}
		delete(payload, "qr_code_string")
		payload["qr_provisioning_information"] = info
	}
	canonical, err := json.Marshal(payload)
	if err == nil {
		item.Payload = canonical
	}
	return err
}

// pairingAlone: a device added by its code goes in a plan of its own, so no
// earlier step changes what its join check read.
func pairingAlone(items []rawRequest) error {
	for _, item := range items {
		if payload, _ := decodeObject(item.Payload); len(items) > 1 && pairingType(item.Endpoint, payload) != "" {
			return errors.New("adding a device by its code goes in a plan of its own; plan the other changes before or after it")
		}
	}
	return nil
}

// pairingKeyed: the items as a raw plan's hash covers them, each code
// replaced by a MAC of its whole request keyed with the Relay credential, so
// the public hash can't be used to guess a short code. Apply's recompute
// keys it the same way; the plan file keeps the request as it is sent.
func pairingKeyed(items []rawRequest, credential string) []rawRequest {
	keyed := slices.Clone(items)
	for i, item := range items {
		payload, ok := decodeObject(item.Payload)
		wsType := pairingType(item.Endpoint, payload)
		if !ok || wsType == "" {
			continue
		}
		mac := hmac.New(sha256.New, []byte(credential))
		mac.Write([]byte("ha-nova/pairing-code/v1\x00"))
		mac.Write(item.Payload)
		payload[pairingSecrets[wsType]] = "hmac:" + hex.EncodeToString(mac.Sum(nil))
		keyed[i].Payload, _ = json.Marshal(payload)
	}
	return keyed
}

// rawJoin: a device added by its code sets off what a joining Zigbee device
// does, so every automation and script in the home is classified as for
// opening a network (joinListeners, decision A) and read again right before
// the plan is sealed (recheckListeners). Only typed counts.
func (e *tierEngine) rawJoin(endpoint string, payload map[string]any) tierLevel {
	wsType := pairingType(endpoint, payload)
	if wsType == "" {
		return tierOrdinary
	}
	e.joinListeners(pairingStacks[wsType])
	e.recheckListeners()
	if e.level < tierTyped {
		return tierOrdinary
	}
	return tierTyped
}

// pairingOutcome: what an apply says about a request that added a device by
// its code, never Home Assistant's own words (an error can repeat the code).
// A wait the Relay ended is not a refusal: Home Assistant keeps adding the
// device on its own, so the watch for it decides.
func pairingOutcome(status string, err error) (string, string) {
	var call *relayCallError
	switch {
	case status == "done":
		return status, ""
	case errors.As(err, &call) && call.code == "UPSTREAM_WS_TIMEOUT":
		return "unknown", "Home Assistant is still adding the device; the Relay stopped waiting for its answer"
	case errors.As(err, &call) && status == "rejected":
		return status, fmt.Sprintf("Home Assistant did not add the device (%s); its own message is not shown, as it can repeat the code", call.code)
	}
	return status, "the request may not have reached Home Assistant"
}

// prunePairingCodes runs at every start: an expired plan that adds a
// device by its code still holds the code, and so may a temp file of a
// tool call that ended before removing it (mcpTempFiles), and an ask kept
// beside a plan (gate_ask_join.go) holds a digest of it, so none waits
// for the next plan's save (prunePlans). Other expired plans stay, so their
// apply still says they expired.
func prunePairingCodes(paths runtimePaths) {
	plans, _ := filepath.Glob(filepath.Join(planDir(paths), "*.json"))
	for _, path := range plans {
		plan, err := readPlanFile(path)
		expires, timeErr := time.Parse(time.RFC3339, plan.ExpiresAt)
		if err == nil && timeErr == nil && verbNow().After(expires) && slices.ContainsFunc(plan.RawRequests, func(item rawRequest) bool {
			payload, _ := decodeObject(item.Payload)
			return pairingType(item.Endpoint, payload) != ""
		}) {
			_ = os.Remove(path)
		}
	}
	asks, _ := filepath.Glob(filepath.Join(planDir(paths), "*.ask"))
	temps, _ := filepath.Glob(filepath.Join(os.TempDir(), "ha-nova-mcp-*.json"))
	for _, path := range append(asks, temps...) {
		if info, err := os.Stat(path); err == nil && time.Since(info.ModTime()) > planTTL {
			_ = os.Remove(path)
		}
	}
}

// pairingAnswer: the App's answer to such a request as HA NOVA passes it on
// (gateRedact): success without its data, anything else as an error with its
// code only.
func pairingAnswer(response []byte) []byte {
	var envelope struct {
		OK    bool `json:"ok"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(response, &envelope) == nil && envelope.OK {
		return []byte(`{"ok":true,"data":null}`)
	}
	code, _ := json.Marshal(envelope.Error.Code)
	return []byte(`{"ok":false,"error":{"code":` + string(code) + `,"message":"Home Assistant did not add the device; its own message is not shown, as it can repeat the code"}}`)
}
