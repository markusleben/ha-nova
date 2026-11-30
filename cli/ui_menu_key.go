package main

import (
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// menuEscapeWait: how long a byte after Esc counts as part of an escape
// sequence (terminals send a sequence in one write) rather than a new key.
const menuEscapeWait = 50 * time.Millisecond

func readSetupMenuKey() (string, error) {
	return readSetupMenuKeyFrom(os.Stdin)
}

func readSetupMenuKeyFrom(in *os.File) (string, error) {
	var buf [1]byte
	n, err := in.Read(buf[:])
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", io.EOF
	}
	if buf[0] != 27 {
		return setupMenuKeyFor(rune(buf[0]), 0), nil
	}
	if !menuInputPending(in, menuEscapeWait) {
		return "back", nil // a lone Esc
	}
	if _, err := in.Read(buf[:]); err != nil {
		return "back", nil
	}
	// CSI (ESC [) and, in application cursor mode, SS3 (ESC O).
	switch buf[0] {
	case 'O':
		if _, err := in.Read(buf[:]); err != nil {
			return "", err
		}
		return setupMenuCSIKey("", buf[0]), nil
	case '[':
	default:
		return "back", nil
	}
	// A CSI sequence runs to its final byte (0x40-0x7E). It is read whole,
	// so no part of it is taken for the next key.
	var params []byte
	for len(params) < 32 {
		if _, err := in.Read(buf[:]); err != nil {
			return "", err
		}
		switch {
		case buf[0] < 0x20 || buf[0] > 0x7e: // not part of a sequence: a cut-off one ends, the key counts
			return setupMenuKeyFor(rune(buf[0]), 0), nil
		case buf[0] >= 0x40:
			return setupMenuCSIKey(string(params), buf[0]), nil
		}
		params = append(params, buf[0])
	}
	return "", nil
}

// setupMenuKeyFor maps a key to its menu action. mods: the modifier bits a
// CSI sequence reports apart from the key (1 Shift, 2 Alt, 4 Ctrl, 8 Super,
// 16 Hyper, 32 Meta, 64 Caps Lock, 128 Num Lock). Ctrl+C exits; a key held
// with anything but Shift or a lock is no menu key (Alt+Enter never picks).
func setupMenuKeyFor(key rune, mods int) string {
	switch {
	case key == 3, mods&4 != 0 && (key == 'c' || key == 'C'):
		return "exit"
	case mods&^(1|64|128) != 0:
		return ""
	}
	switch key {
	case '\r', '\n', 57414: // 57414: the keypad's Enter in the kitty keyboard protocol
		return "enter"
	case 27:
		return "back"
	case 'j':
		return "down"
	case 'k':
		return "up"
	case 'y', 'Y':
		return "yes"
	case 'n', 'N':
		return "no"
	}
	return ""
}

// setupMenuCSIKey reads a CSI or SS3 sequence: the arrows, with or without
// modifiers, and the keys that terminals with the kitty keyboard protocol
// (CSI key;modifiers:event u) or xterm's modifyOtherKeys (CSI
// 27;modifiers;key ~) send instead of a plain byte, Enter and Shift+Enter
// among them (MAR-348). A key's release is not a press.
func setupMenuCSIKey(params string, final byte) string {
	fields := strings.Split(params, ";")
	number := func(i int) (int, string) { // a field's number (-1: none) and its event type
		if i >= len(fields) {
			return 0, ""
		}
		value, event, _ := strings.Cut(fields[i], ":")
		n, err := strconv.Atoi(value)
		if err != nil {
			return -1, event
		}
		return n, event
	}
	bits := func(mods int) int { return max(mods-1, 0) } // the sequence sends 1 + the bits
	mods, event := number(1)
	if mods < 0 || event == "3" {
		return ""
	}
	switch final {
	case 'A':
		return "up"
	case 'B':
		return "down"
	case 'u':
		key, _ := number(0)
		if key < 0 {
			return ""
		}
		return setupMenuKeyFor(rune(key), bits(mods))
	case '~':
		first, _ := number(0)
		key, _ := number(2)
		if first != 27 || len(fields) != 3 || key < 0 {
			return ""
		}
		return setupMenuKeyFor(rune(key), bits(mods))
	}
	return ""
}
