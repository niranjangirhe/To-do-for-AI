package agents

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRenameJSON(t *testing.T) {
	e, home := testEnv(t)
	path := filepath.Join(home, ".gemini", "config", "mcp_config.json")
	write(t, path, `{"theme": "dark", "mcpServers": {"other": {"command": "x"}, "todo-for-ai": {"command": "/a/todo", "args": ["mcp", "--agent", "antigravity"], "disabledTools": ["cancel"]}}}`)

	// Read like the present name until it is renamed.
	if st, _ := e.Status(Antigravity); !st.Configured || st.Command != "/a/todo" {
		t.Fatalf("status before: %+v", st)
	}
	changed, err := e.Rename(Antigravity)
	must(t, true, changed, err)
	var got struct {
		Theme      string
		MCPServers map[string]struct {
			Command       string
			DisabledTools []string
		}
	}
	if err := json.Unmarshal([]byte(read(t, path)), &got); err != nil {
		t.Fatal(err)
	}
	ours := got.MCPServers[ServerName]
	if len(got.MCPServers) != 2 || got.Theme != "dark" || ours.Command != "/a/todo" || !slices.Equal(ours.DisabledTools, []string{"cancel"}) {
		t.Fatalf("after: %+v", got)
	}
	changed, err = e.Rename(Antigravity)
	must(t, false, changed, err)
}

func TestRenameCodex(t *testing.T) {
	old := `model = "x" # mcp_servers.todo-for-ai stays in a comment

[mcp_servers.todo-for-ai] # mine
command = "/a/todo"
args = ["mcp", "--agent", "codex"]

[mcp_servers."todo-for-ai".tools.create_item]
approval_mode = "approve"

[mcp_servers.todo-for-ai-2]
command = "other"
`
	want := strings.NewReplacer("[mcp_servers.todo-for-ai]", "[mcp_servers.fetchup]", `[mcp_servers."todo-for-ai".tools`, "[mcp_servers.fetchup.tools").Replace(old)
	e, home := testEnv(t)
	path := filepath.Join(home, ".codex", "config.toml")
	write(t, path, old)
	changed, err := e.Rename(Codex)
	must(t, true, changed, err)
	if got := read(t, path); got != want {
		t.Fatalf("got:\n%s", got)
	}
	changed, err = e.Rename(Codex)
	must(t, false, changed, err)

	// Both there: the new one stays, the old one goes.
	write(t, path, "[mcp_servers.fetchup]\ncommand = \"/new\"\n\n[mcp_servers.todo-for-ai]\ncommand = \"/old\"\n")
	changed, err = e.Rename(Codex)
	must(t, true, changed, err)
	if got := read(t, path); got != "[mcp_servers.fetchup]\ncommand = \"/new\"\n" {
		t.Fatalf("got:\n%s", got)
	}
}

func TestRenameClaude(t *testing.T) {
	e, home := testEnv(t)
	entry := `{"type":"stdio","command":"/a/todo","args":["mcp"],"env":{"A":"b"}}`
	write(t, filepath.Join(home, ".claude.json"), `{"mcpServers": {"todo-for-ai": `+entry+`}}`)
	e.LookPath = func(n string) (string, error) {
		if n == "claude" {
			return "/bin/claude", nil
		}
		return "", exec.ErrNotFound
	}
	var ran []string
	e.Run = func(name string, args ...string) ([]byte, error) {
		ran = append(ran, strings.Join(args, " "))
		return nil, nil
	}
	changed, err := e.Rename(ClaudeCode)
	must(t, true, changed, err)
	want := []string{"mcp add-json --scope user fetchup " + entry, "mcp remove --scope user todo-for-ai"}
	if !slices.Equal(ran, want) {
		t.Fatalf("ran %q", ran)
	}
}

func TestRenameSetupAndRemove(t *testing.T) {
	e, home := testEnv(t)
	path := filepath.Join(home, ".codex", "config.toml")
	old := "[mcp_servers.todo-for-ai]\ncommand = \"/old\"\n"
	write(t, path, old)
	changed, err := e.Setup(Codex, todoBin, true)
	must(t, true, changed, err)
	if got := read(t, path); strings.Contains(got, "todo-for-ai") || !strings.Contains(got, "[mcp_servers.fetchup]") {
		t.Fatalf("got:\n%s", got)
	}
	write(t, path, old)
	changed, err = e.Remove(Codex)
	must(t, true, changed, err)
	if got := read(t, path); strings.Contains(got, "mcp_servers") {
		t.Fatalf("got:\n%s", got)
	}
}

func TestRenameSkill(t *testing.T) {
	e, home := testEnv(t)
	skills := filepath.Join(home, ".agents", "skills")
	oldFile := filepath.Join(skills, oldName, "SKILL.md")

	// Ours: replaced, for the three agents that share the folder at once.
	write(t, oldFile, "old guide")
	write(t, filepath.Join(skills, oldName, oldSkillMark), skillHash("old guide"))
	changed, err := e.Rename(Codex)
	must(t, true, changed, err)
	if exists(filepath.Dir(oldFile)) || read(t, filepath.Join(skills, ServerName, "SKILL.md")) != Skill {
		t.Fatal("not replaced")
	}
	changed, err = e.Rename(Antigravity)
	must(t, false, changed, err)

	// Changed by the user: left alone.
	write(t, oldFile, "my own words")
	write(t, filepath.Join(skills, oldName, oldSkillMark), skillHash("old guide"))
	changed, err = e.Rename(Codex)
	must(t, false, changed, err)
	if read(t, oldFile) != "my own words" {
		t.Fatal("touched the user's guide")
	}
}
