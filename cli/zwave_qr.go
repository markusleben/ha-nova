package main

import (
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// parseSmartStartQR reads the text of a Z-Wave SmartStart QR code into the
// provisioning information Home Assistant's zwave_js/provision_smart_start_node
// takes (qr_provisioning_information), so the code never goes through a read
// whose answer would show its DSK. A strict port of zwave-js's parser
// (github.com/zwave-js/zwave-js, packages/core/src/qr/parse.ts and utils.ts,
// MIT License): the whole text must be the code (whitespace aside), with a
// matching checksum; text around it, or characters zwave-js only tolerates,
// go to the Home Assistant UI. An S2-only code (version 0) is refused, as
// Home Assistant refuses it.
func parseSmartStartQR(text string) (map[string]any, error) {
	qr := strings.Join(strings.Fields(text), "")
	invalid := errors.New("the text is no Z-Wave QR code as printed on the device or its box (it starts with 90 and holds only digits)")
	if len(qr) < 52 || !strings.HasPrefix(qr, "90") || strings.Trim(qr, "0123456789") != "" {
		return nil, invalid
	}
	number := func(s string, at, length int, limit uint64) (uint64, bool) {
		if at+length > len(s) {
			return 0, false
		}
		n, err := strconv.ParseUint(s[at:at+length], 10, 16) // every field is at most 0xffff
		return n, err == nil && n <= limit
	}
	version, _ := number(qr, 2, 2, 99)
	checksum, _ := number(qr, 4, 5, 0xffff)
	sum := sha1.Sum([]byte(qr[9:]))
	switch {
	case version == 0:
		return nil, errors.New("this Z-Wave QR code is for classic S2 inclusion, not SmartStart; add the device in the Home Assistant UI")
	case version > 1 || uint64(binary.BigEndian.Uint16(sum[:2])) != checksum:
		return nil, invalid
	}
	keys, ok := number(qr, 9, 3, 0xff)
	classes := []any{}
	for bit := range 8 {
		if keys&(1<<bit) == 0 {
			continue
		}
		if bit > 2 && bit != 7 { // S2 Unauthenticated, Authenticated, Access Control; S0 Legacy
			return nil, invalid
		}
		classes = append(classes, bit)
	}
	blocks := []string{}
	for at := 12; at < 52; at += 5 {
		block, read := number(qr, at, 5, 0xffff)
		ok = ok && read
		blocks = append(blocks, fmt.Sprintf("%05d", block))
	}
	info := map[string]any{"version": 1, "securityClasses": classes, "requestedSecurityClasses": classes, "dsk": strings.Join(blocks, "-")}
	product, kind := false, false
	for at := 52; ok && at < len(qr); {
		tag, read := number(qr, at, 2, 99)
		length, sized := number(qr, at+2, 2, 99)
		if !read || !sized || at+4+int(length) > len(qr) {
			return nil, invalid
		}
		data, critical, parsed := qr[at+4:at+4+int(length)], tag&1 == 1, true
		at += 4 + int(length)
		switch tag >> 1 {
		case 0: // product type
			deviceClasses, a := number(data, 0, 5, 0xffff)
			icon, b := number(data, 5, 5, 0xffff)
			info["genericDeviceClass"], info["specificDeviceClass"], info["installerIconType"] = deviceClasses>>8, deviceClasses&0xff, icon
			ok, kind = ok && a && b, true
		case 1: // product id
			manufacturer, a := number(data, 0, 5, 0xffff)
			productType, b := number(data, 5, 5, 0xffff)
			id, c := number(data, 10, 5, 0xffff)
			app, d := number(data, 15, 5, 0xffff)
			info["manufacturerId"], info["productType"], info["productId"] = manufacturer, productType, id
			info["applicationVersion"] = fmt.Sprintf("%d.%d", app>>8, app&0xff)
			ok, product = ok && a && b && c && d, true
		case 2: // max inclusion request interval
			interval, read := number(data, 0, 2, 99)
			if parsed = read; read {
				info["maxInclusionRequestInterval"] = 128 * interval
			}
		case 3: // UUID16, presentation format 0 only
			format, read := number(data, 0, 2, 99)
			uuid := make([]byte, 0, 16)
			for chunk := 0; read && format == 0 && chunk < 8; chunk++ {
				var value uint64
				value, read = number(data, 2+chunk*5, 5, 0xffff)
				uuid = binary.BigEndian.AppendUint16(uuid, uint16(value))
			}
			if parsed = read && format == 0; parsed {
				info["uuid"] = hex.EncodeToString(uuid)
			}
		case 4: // supported protocols
			limit := map[int]uint64{2: 99, 3: 0xff, 5: 0xffff}[len(data)]
			mask, read := number(data, 0, len(data), limit)
			if parsed = read && limit > 0; parsed {
				protocols := []any{}
				for bit := range 8 {
					if mask&(1<<bit) != 0 {
						protocols = append(protocols, bit)
					}
				}
				info["supportedProtocols"] = protocols
			}
		default:
			parsed = false
		}
		if critical && !parsed {
			return nil, invalid
		}
	}
	if !ok || !product || !kind {
		return nil, invalid
	}
	return info, nil
}
