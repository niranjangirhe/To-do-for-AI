package agents

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// todoBin is an absolute path on the OS running the tests (Setup refuses
// relative ones, and "/usr/local/bin/todo" isn't absolute on Windows).
var todoBin = func() string {
	if runtime.GOOS == "windows" {
		return `C:\tools\todo.exe`
	}
	return "/usr/local/bin/todo"
}()

// testEnv is a temp home with no agent commands on PATH.
func testEnv(t *testing.T) (Env, string) {
	t.Helper()
	home := t.TempDir()
	// The command the entries point at must exist, or Status reports a problem.
	return Env{
		HomeDir:  home,
		AppDirs:  []string{filepath.Join(home, "Applications")},
		Getenv:   func(string) string { return "" },
		LookPath: func(string) (string, error) { return "", exec.ErrNotFound },
		Run: func(name string, args ...string) ([]byte, error) {
			t.Fatalf("unexpected command %s %v", name, args)
			return nil, nil
		},
	}, home
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestNotInstalled(t *testing.T) {
	e, _ := testEnv(t)
	for _, id := range IDs {
		st, err := e.Status(id)
		if err != nil || st.Installed || st.Configured {
			t.Fatalf("%s: %+v, %v", id, st, err)
		}
		if _, err := e.Setup(id, todoBin, false); !errors.Is(err, ErrNotInstalled) {
			t.Fatalf("%s: want ErrNotInstalled, got %v", id, err)
		}
	}
	if _, err := e.Status("cursor"); !errors.Is(err, ErrUnknown) {
		t.Fatalf("want ErrUnknown, got %v", err)
	}
}

const codexConfig = `# my settings
model = "gpt-6.1-sol"

[mcp_servers.node_repl]
command = "/bin/node_repl"
args = []

[mcp_servers.node_repl.env]
A = "1"

[plugins."browser@openai-bundled"]
enabled = true
`

func TestCodexSetupKeepsTheRestOfTheFile(t *testing.T) {
	e, home := testEnv(t)
	path := filepath.Join(home, ".codex", "config.toml")
	write(t, path, codexConfig)

	changed, err := e.Setup(Codex, todoBin, false)
	if err != nil || !changed {
		t.Fatalf("setup: %v, changed=%v", err, changed)
	}
	got := read(t, path)
	want := codexConfig + "\n[mcp_servers.todo-for-ai]\ncommand = " + tomlQuote(todoBin) + "\nargs = [\"mcp\", \"--agent\", \"codex\"]\n"
	if got != want {
		t.Fatalf("config.toml:\n%s\nwant:\n%s", got, want)
	}
	if read(t, path+BackupSuffix) != codexConfig {
		t.Fatal("backup should hold the original file")
	}

	st, _ := e.Status(Codex)
	if !st.Configured || st.Command != todoBin || !slices.Equal(st.Args, []string{"mcp", "--agent", "codex"}) {
		t.Fatalf("status: %+v", st)
	}

	// Same again: nothing to do.
	if changed, err := e.Setup(Codex, todoBin, false); err != nil || changed {
		t.Fatalf("second setup: %v, changed=%v", err, changed)
	}

	// Remove gives back the original file.
	if changed, err := e.Remove(Codex); err != nil || !changed {
		t.Fatalf("remove: %v, changed=%v", err, changed)
	}
	if got := read(t, path); got != codexConfig {
		t.Fatalf("after remove:\n%q\nwant:\n%q", got, codexConfig)
	}
}

func TestCodexReplacesOldEntryInTheMiddle(t *testing.T) {
	e, home := testEnv(t)
	path := filepath.Join(home, ".codex", "config.toml")
	write(t, path, `model = "x"

[mcp_servers."todo-for-ai"] # old
command = "/old/todo"
args = ["mcp"]

[mcp_servers.todo-for-ai.env]
X = "1"

[other]
k = 1
`)
	if _, err := e.Setup(Codex, todoBin, false); err != nil {
		t.Fatal(err)
	}
	got := read(t, path)
	if strings.Contains(got, "/old/todo") || strings.Contains(got, `X = "1"`) {
		t.Fatalf("old entry left behind:\n%s", got)
	}
	if !strings.Contains(got, "[other]\nk = 1") {
		t.Fatalf("other table lost:\n%s", got)
	}
}

func TestCodexRefusesBrokenFile(t *testing.T) {
	e, home := testEnv(t)
	path := filepath.Join(home, ".codex", "config.toml")
	write(t, path, "model = \n")
	if _, err := e.Setup(Codex, todoBin, false); err == nil || !strings.Contains(err.Error(), "TOML error") {
		t.Fatalf("want TOML error, got %v", err)
	}
	if read(t, path) != "model = \n" {
		t.Fatal("broken file must not be changed")
	}
}

func TestCodexHome(t *testing.T) {
	e, home := testEnv(t)
	dir := filepath.Join(home, "elsewhere")
	e.Getenv = func(k string) string {
		if k == "CODEX_HOME" {
			return dir
		}
		return ""
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Setup(Codex, todoBin, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(t, filepath.Join(dir, "config.toml")), "[mcp_servers.todo-for-ai]") {
		t.Fatal("entry not written under CODEX_HOME")
	}
}

func TestAntigravity(t *testing.T) {
	e, home := testEnv(t)
	// New layout: ~/.gemini/config exists, with another server already there.
	path := filepath.Join(home, ".gemini", "config", "mcp_config.json")
	write(t, path, `{"mcpServers": {"other": {"command": "/bin/x", "args": []}}, "keep": true}`)
	write(t, filepath.Join(home, ".gemini", "antigravity", "installation_id"), "x")

	if _, err := e.Setup(Antigravity, todoBin, false); err != nil {
		t.Fatal(err)
	}
	var got struct {
		MCPServers map[string]jsonEntry `json:"mcpServers"`
		Keep       bool                 `json:"keep"`
	}
	if err := json.Unmarshal([]byte(read(t, path)), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Keep || got.MCPServers["other"].Command != "/bin/x" {
		t.Fatalf("other settings lost: %+v", got)
	}
	if e := got.MCPServers[ServerName]; e.Command != todoBin || !slices.Equal(e.Args, []string{"mcp", "--agent", "antigravity"}) {
		t.Fatalf("entry: %+v", e)
	}

	if _, err := e.Remove(Antigravity); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(read(t, path), ServerName) {
		t.Fatal("entry not removed")
	}
}

func TestAntigravityOldLayout(t *testing.T) {
	e, home := testEnv(t)
	old := filepath.Join(home, ".gemini", "antigravity", "mcp_config.json")
	write(t, old, `{}`)
	st, _ := e.Status(Antigravity)
	if st.ConfigPath != old || !st.Installed {
		t.Fatalf("status: %+v", st)
	}
}

func TestClaudeCodeUsesItsCLI(t *testing.T) {
	e, home := testEnv(t)
	write(t, filepath.Join(home, ".claude.json"), `{"mcpServers": {"todo-for-ai": {"type": "stdio", "command": "/old/todo", "args": ["mcp"]}}}`)
	e.LookPath = func(name string) (string, error) {
		if name == "claude" {
			return "/opt/homebrew/bin/claude", nil
		}
		return "", exec.ErrNotFound
	}
	var ran []string
	e.Run = func(name string, args ...string) ([]byte, error) {
		ran = append(ran, name+" "+strings.Join(args, " "))
		return nil, nil
	}
	if _, err := e.Setup(ClaudeCode, todoBin, false); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"/opt/homebrew/bin/claude mcp remove --scope user todo-for-ai",
		"/opt/homebrew/bin/claude mcp add --scope user todo-for-ai -- " + todoBin + " mcp --agent claude-code",
	}
	if !slices.Equal(ran, want) {
		t.Fatalf("ran:\n%s", strings.Join(ran, "\n"))
	}
}

func TestClaudeCodeWithoutCLI(t *testing.T) {
	e, home := testEnv(t)
	path := filepath.Join(home, ".claude.json")
	write(t, path, `{"numStartups": 12, "projects": {"/x": {"a": 1}}}`)
	if _, err := e.Setup(ClaudeCode, todoBin, false); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(read(t, path)), &got); err != nil {
		t.Fatal(err)
	}
	if got["numStartups"] != float64(12) || got["projects"] == nil {
		t.Fatalf("other settings lost: %v", got)
	}
	srv := got["mcpServers"].(map[string]any)[ServerName].(map[string]any)
	if srv["type"] != "stdio" || srv["command"] != todoBin {
		t.Fatalf("entry: %v", srv)
	}
}

func TestStatusReportsMissingCommand(t *testing.T) {
	e, home := testEnv(t)
	write(t, filepath.Join(home, ".gemini", "config", "mcp_config.json"),
		`{"mcpServers": {"todo-for-ai": {"command": "/gone/todo", "args": ["mcp"]}}}`)
	st, _ := e.Status(Antigravity)
	if !st.Configured || !strings.Contains(st.Problem, "/gone/todo") {
		t.Fatalf("status: %+v", st)
	}
}

func TestStatusReportsURLEntry(t *testing.T) {
	e, home := testEnv(t)
	write(t, filepath.Join(home, ".claude.json"),
		`{"mcpServers": {"todo-for-ai": {"type": "http", "url": "http://192.0.2.1:47821/mcp"}}}`)
	st, _ := e.Status(ClaudeCode)
	if !st.Configured || st.Command != "" || !strings.Contains(st.Problem, "server URL") {
		t.Fatalf("status: %+v", st)
	}
}

func TestRelativePathRefused(t *testing.T) {
	e, _ := testEnv(t)
	if _, err := e.Setup(Codex, "todo", true); err == nil {
		t.Fatal("want error for relative path")
	}
}

// Antigravity IDE reads the file of Antigravity. Whatever is set up or
// removed, in either order, each of the two keeps working while it's set up.
func TestAntigravityIDESharesAntigravitysConfig(t *testing.T) {
	type step struct {
		remove    bool
		id        string
		shared    string // agent name of the entry both apps read, "" for none
		ag, ideOK bool   // reported as set up
	}
	for name, steps := range map[string][]step{
		"IDE only": {
			{false, AntigravityIDE, AntigravityIDE, false, true},
			{true, AntigravityIDE, "", false, false},
		},
		"IDE first, Antigravity removed first": {
			{false, AntigravityIDE, AntigravityIDE, false, true},
			{false, Antigravity, Antigravity, true, true},
			{true, Antigravity, AntigravityIDE, false, true},
			{true, AntigravityIDE, "", false, false},
		},
		"Antigravity first, IDE removed first": {
			{false, Antigravity, Antigravity, true, false},
			{false, AntigravityIDE, Antigravity, true, true},
			{true, AntigravityIDE, Antigravity, true, false},
			{true, Antigravity, "", false, false},
		},
	} {
		t.Run(name, func(t *testing.T) {
			e, home := testEnv(t)
			todo := filepath.Join(home, "todo")
			write(t, todo, "")
			sharedPath := filepath.Join(home, ".gemini", "config", "mcp_config.json")
			write(t, sharedPath, `{"mcpServers": {"other": {"command": "x"}}}`)
			write(t, filepath.Join(home, ".gemini", "antigravity-ide", "mcp_config.json"), `{}`)
			for i, s := range steps {
				for _, wantChange := range []bool{true, false} { // the second time does nothing
					var changed bool
					var err error
					if s.remove {
						changed, err = e.Remove(s.id)
					} else {
						changed, err = e.Setup(s.id, todo, true)
					}
					if err != nil || changed != wantChange {
						t.Fatalf("step %d: changed %v, %v; want %v", i, changed, err, wantChange)
					}
				}
				en, err := readJSONEntry(sharedPath)
				if err != nil || (en != nil) != (s.shared != "") || (en != nil && !en.isFor(s.shared)) {
					t.Fatalf("step %d: shared entry %+v, %v; want %q", i, en, err, s.shared)
				}
				if !strings.Contains(read(t, sharedPath), `"other"`) {
					t.Fatalf("step %d: the user's other server is gone", i)
				}
				for id, want := range map[string]bool{Antigravity: s.ag, AntigravityIDE: s.ideOK} {
					if st, _ := e.Status(id); st.Configured != want || st.Problem != "" {
						t.Fatalf("step %d: %s: %+v, want configured %v", i, id, st, want)
					}
				}
			}
		})
	}
}

// Set up by 0.6.0 or older: only the IDE's own file has the entry.
func TestAntigravityIDESetUpByOlderVersion(t *testing.T) {
	e, home := testEnv(t)
	todo := filepath.Join(home, "todo")
	write(t, todo, "")
	cmd, args := Entry(AntigravityIDE, todo)
	if err := writeJSONEntry(e.antigravityIDEConfig(), &entry{cmd, args}, false); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.Status(AntigravityIDE); !st.Configured || !strings.Contains(st.Problem, "todo setup antigravity-ide") {
		t.Fatalf("status = %+v", st)
	}
	if changed, err := e.Setup(AntigravityIDE, todo, false); err != nil || !changed {
		t.Fatalf("changed %v, %v", changed, err)
	}
	if st, _ := e.Status(AntigravityIDE); !st.Configured || st.Problem != "" {
		t.Fatalf("status after setup = %+v", st)
	}
}

func TestWindowsAppFolders(t *testing.T) {
	e, home := testEnv(t)
	// Antigravity and Antigravity IDE as their Windows installers lay them
	// out under %LOCALAPPDATA%\Programs, with no data folders yet.
	write(t, filepath.Join(home, "Applications", "antigravity", "Antigravity.exe"), "")
	write(t, filepath.Join(home, "Applications", "Antigravity IDE", "Antigravity IDE.exe"), "")
	for _, id := range []string{Antigravity, AntigravityIDE} {
		if st, _ := e.Status(id); !st.Installed {
			t.Errorf("%s not detected: %+v", id, st)
		}
	}
}

func TestLookPathFindsWindowsShims(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows command shims")
	}
	appData := t.TempDir()
	t.Setenv("APPDATA", appData)
	t.Setenv("PATH", "")
	// npm makes codex.ps1 and codex.cmd; only the .cmd can be started.
	write(t, filepath.Join(appData, "npm", "codex.ps1"), "")
	write(t, filepath.Join(appData, "npm", "codex.cmd"), "@echo off")
	got, err := lookPath(t.TempDir())("codex")
	if err != nil || !strings.EqualFold(filepath.Base(got), "codex.cmd") {
		t.Fatalf("lookPath = %q, %v; want codex.cmd", got, err)
	}
	if _, err := lookPath(t.TempDir())("nothere"); err == nil {
		t.Fatal("found a command that doesn't exist")
	}
}
