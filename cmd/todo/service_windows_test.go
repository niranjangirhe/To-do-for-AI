package main

import (
	"strings"
	"testing"
)

func TestParseTask(t *testing.T) {
	exe := `C:\Users\A & B\AppData\Local\TodoForAI\current\todow.exe`
	x := []byte(taskXML(`PC\a`, exe))
	info, err := parseTask(x)
	if err != nil {
		t.Fatal(err)
	}
	if !info.enabled || info.command != exe {
		t.Fatalf("got %+v, want enabled with command %q", info, exe)
	}

	disabled := strings.Replace(string(x), "<Enabled>true</Enabled>\n    <Hidden>", "<Enabled>false</Enabled>\n    <Hidden>", 1)
	if info, err := parseTask([]byte(disabled)); err != nil || info.enabled {
		t.Fatalf("disabled task: got %+v, %v", info, err)
	}

	quoted := strings.Replace(string(x), "<Command>", `<Command>"`, 1)
	quoted = strings.Replace(quoted, "</Command>", `"</Command>`, 1)
	if info, err := parseTask([]byte(quoted)); err != nil || info.command != exe {
		t.Fatalf("quoted command: got %+v, %v", info, err)
	}
}
