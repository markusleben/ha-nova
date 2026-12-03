package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// The reference vectors of zwave-js's parser (packages/core/src/qr/parse.test.ts),
// whose results this port must give exactly (zwave_qr.go).

func TestSmartStartQRMatchesZwaveJS(t *testing.T) {
	for qr, want := range map[string]string{
		"900132782003515253545541424344453132333435212223242500100435301537022065520001000000300578":                                               `{"applicationVersion":"2.66","dsk":"51525-35455-41424-34445-31323-33435-21222-32425","genericDeviceClass":17,"installerIconType":1537,"manufacturerId":65520,"productId":3,"productType":100,"requestedSecurityClasses":[0,1],"securityClasses":[0,1],"specificDeviceClass":1,"version":1}`,
		"9001346230075152535455414243444531323334352122232425001016387007680220655210100000017002880642002122232425414243444511121314153132333435": `{"applicationVersion":"1.32","dsk":"51525-35455-41424-34445-31323-33435-21222-32425","genericDeviceClass":64,"installerIconType":768,"manufacturerId":65521,"productId":17,"productType":1000,"requestedSecurityClasses":[0,1,2],"securityClasses":[0,1,2],"specificDeviceClass":3,"uuid":"52e67ea9a1d0868d2b717ab77a5b829b","version":1}`,
		// printed in two lines on a label
		"90013278200351525354554142434445313233343521222324250010043530153702\n2065520001000000300578": `{"applicationVersion":"2.66","dsk":"51525-35455-41424-34445-31323-33435-21222-32425","genericDeviceClass":17,"installerIconType":1537,"manufacturerId":65520,"productId":3,"productType":100,"requestedSecurityClasses":[0,1],"securityClasses":[0,1],"specificDeviceClass":1,"version":1}`,
	} {
		info, err := parseSmartStartQR(qr)
		got, _ := json.Marshal(info)
		if err != nil || string(got) != want {
			t.Errorf("%s:\n got %s (%v)\nwant %s", qr[:20], got, err, want)
		}
	}
}

func TestSmartStartQRRefusals(t *testing.T) {
	for qr, why := range map[string]string{
		"90ab" + strings.Repeat("0", 48): "no Z-Wave QR code",
		"1100" + strings.Repeat("0", 48): "no Z-Wave QR code",
		"900012345001":                   "no Z-Wave QR code",
		"900199999003090360850151462432730701509765221393752300100179303072022000881000020000900257":   "no Z-Wave QR code",
		"900032782003515253545541424344453132333435212223242500100435301537022065520001000000300578":   "classic S2 inclusion",
		"S:900132782003515253545541424344453132333435212223242500100435301537022065520001000000300578": "no Z-Wave QR code",
	} {
		if _, err := parseSmartStartQR(qr); err == nil || !strings.Contains(err.Error(), why) || strings.Contains(err.Error(), "51525") {
			t.Errorf("%s: %v, want %q", qr[:12], err, why)
		}
	}
}
