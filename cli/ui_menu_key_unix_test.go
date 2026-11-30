//go:build !windows

package main

import (
	"os"
	"testing"
	"time"
)

// A lone Esc goes back at once; arrows work in normal (CSI) and application
// cursor mode (SS3) and are never read as Esc.
func TestReadSetupMenuKeyEscapeSequences(t *testing.T) {
	for input, want := range map[string]string{
		"\x1b":   "back",
		"\x1b[A": "up",
		"\x1b[B": "down",
		"\x1bOA": "up",
		"\x1bOB": "down",
		"\x1b[C": "",
		"\r":     "enter",
		"\x03":   "exit",
		"j":      "down",
		"\x1bx":  "back",
		"k":      "up",
		"y":      "yes",
		"N":      "no",
		// MAR-348: kitty keyboard protocol (CSI u) and modifyOtherKeys.
		"\x1b[13u":      "enter",
		"\x1b[13;2u":    "enter",
		"\x1b[13;1:1u":  "enter",
		"\x1b[13;1:3u":  "",
		"\x1b[57414u":   "enter",
		"\x1b[27;2;13~": "enter",
		"\x1b[27u":      "back",
		"\x1b[99;5u":    "exit",
		"\x1b[99u":      "",
		"\x1b[106u":     "down",
		"\x1b[106;5u":   "",
		"\x1b[121;2u":   "yes",
		"\x1b[1;2A":     "up",
		"\x1b[3~":       "",
		"\x1b[1;1:3B":   "",
		"\x1b[1;1:2B":   "down",
		"\x1b[13;3u":    "",
		"\x1b[27;3;13~": "",
		"\x1b[13;129u":  "enter",
		"\x1b[\r":       "enter",
		"\x1b[1\x03":    "exit",
	} {
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := writer.WriteString(input); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		got, err := readSetupMenuKeyFrom(reader) // writer stays open: a lone Esc must not wait for EOF
		if err != nil || got != want {
			t.Errorf("key %q = %q, %v; want %q", input, got, err, want)
		}
		if elapsed := time.Since(start); elapsed > time.Second {
			t.Errorf("key %q took %v", input, elapsed)
		}
		reader.Close()
		writer.Close()
	}
}

// A sequence is read whole: the key after it is its own key (MAR-348, where
// Shift+Enter's tail was read as separate keys).
func TestReadSetupMenuKeyReadsASequenceWhole(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	if _, err := writer.WriteString("\x1b[13;2uj\x1b[27;2;13~k"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"enter", "down", "enter", "up"} {
		if got, err := readSetupMenuKeyFrom(reader); err != nil || got != want {
			t.Fatalf("got %q, %v; want %q", got, err, want)
		}
	}
}
