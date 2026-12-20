package bridge

import (
	"os"
	"path/filepath"
	"testing"
)

func envMap(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func appendLine(t *testing.T, p, line string) {
	t.Helper()
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(line); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeChat(t *testing.T) {
	base := t.TempDir()
	id := "2bed4697-e968-4fc8-a55e-2f354eff5e24"
	c := detectChat(envMap(map[string]string{"CLAUDE_CODE_SESSION_ID": id, "CLAUDE_CONFIG_DIR": base}))
	if c == nil {
		t.Fatal("no chat detected")
	}
	// The transcript doesn't exist yet: ID only.
	if gid, name := c.get(); gid != id || name != "" {
		t.Fatalf("got %q %q", gid, name)
	}
	dir := filepath.Join(base, "projects", "-Users-me-repo")
	os.MkdirAll(dir, 0o700)
	p := filepath.Join(dir, id+".jsonl")
	appendLine(t, p, `{"type":"user","message":{"content":"hi"}}`+"\n")
	appendLine(t, p, `{"type":"custom-title","customTitle":"First title","sessionId":"`+id+`"}`+"\n")
	if _, name := c.get(); name != "First title" {
		t.Fatalf("name %q", name)
	}
	// Renamed; a partial line isn't read until it's complete.
	appendLine(t, p, `{"type":"custom-title","customTitle":"Renamed",`)
	if _, name := c.get(); name != "First title" {
		t.Fatalf("partial line: name %q", name)
	}
	appendLine(t, p, `"sessionId":"`+id+`"}`+"\n")
	if _, name := c.get(); name != "Renamed" {
		t.Fatalf("after rename: name %q", name)
	}
}

func TestCodexChatAndOverride(t *testing.T) {
	base := t.TempDir()
	appendLine(t, filepath.Join(base, "session_index.jsonl"),
		`{"id":"th-1","thread_name":"Fix login"}`+"\n"+`{"id":"th-2","thread_name":"Other"}`+"\n")
	c := detectChat(envMap(map[string]string{"CODEX_THREAD_ID": "th-1", "CODEX_HOME": base}))
	if id, name := c.get(); id != "th-1" || name != "Fix login" {
		t.Fatalf("got %q %q", id, name)
	}
	c = detectChat(envMap(map[string]string{"TODO_SESSION_ID": "x", "TODO_SESSION_NAME": "Mine", "CODEX_THREAD_ID": "th-1", "CODEX_HOME": base}))
	if id, name := c.get(); id != "x" || name != "Mine" {
		t.Fatalf("override: got %q %q", id, name)
	}
	if detectChat(envMap(nil)) != nil {
		t.Fatal("expected no chat")
	}
}
