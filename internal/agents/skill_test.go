package agents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func skillFile(home, base string) string {
	return filepath.Join(home, base, "skills", "todo-for-ai", "SKILL.md")
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func must(t *testing.T, want bool, got bool, err error) {
	t.Helper()
	if err != nil || got != want {
		t.Fatalf("changed = %v, %v; want %v", got, err, want)
	}
}

func TestSkillIsWellFormed(t *testing.T) {
	head, body, ok := strings.Cut(strings.TrimPrefix(Skill, "---\n"), "\n---\n")
	if !ok || !strings.HasPrefix(head, "name: "+ServerName+"\ndescription: ") {
		t.Fatalf("front matter: %q", head)
	}
	// Agents load every description, and cut long ones off.
	if d := strings.SplitN(head, "description: ", 2)[1]; len(d) > 1024 || strings.Contains(d, "\n") || strings.Contains(d, ": ") {
		t.Errorf("description: %d characters, or not plain YAML: %s", len(d), d)
	}
	if n := len(body) / 4; n > 1800 {
		t.Errorf("the guide is about %d tokens; keep it under 1800", n)
	}
	for _, tool := range []string{"pull_item", "get_item", "create_item", "ask_question", "answer_question", "update_context", "add_progress", "complete_item"} {
		if !strings.Contains(body, "`"+tool+"`") {
			t.Errorf("the guide doesn't mention %s", tool)
		}
	}
}

func TestSkillFollowsSetup(t *testing.T) {
	e, home := testEnv(t)
	shared, claude := skillFile(home, ".agents"), skillFile(home, ".claude")
	set := func(id string) (bool, error) { return e.Setup(id, todoBin, true) }

	changed, err := set(Codex)
	must(t, true, changed, err)
	if read(t, shared) != Skill || exists(claude) {
		t.Fatal("Codex's skill isn't in ~/.agents/skills only")
	}
	changed, err = set(Codex)
	must(t, false, changed, err)
	changed, err = set(Antigravity)
	must(t, true, changed, err)
	changed, err = set(ClaudeCode)
	must(t, true, changed, err)
	if read(t, claude) != Skill {
		t.Fatal("no skill for Claude Code")
	}

	// Codex and Antigravity share the folder: it stays until both are gone.
	changed, err = e.Remove(Codex)
	must(t, true, changed, err)
	if !exists(shared) {
		t.Fatal("removing Codex took Antigravity's skill")
	}
	changed, err = e.Remove(Antigravity)
	must(t, true, changed, err)
	if exists(filepath.Dir(shared)) || !exists(filepath.Join(home, ".agents", "skills")) || !exists(claude) {
		t.Fatal("removed too little or too much")
	}
	changed, err = e.Remove(Antigravity)
	must(t, false, changed, err)
}

func TestSkillUpdates(t *testing.T) {
	e, home := testEnv(t)
	f := skillFile(home, ".agents")

	// Not installed: an update doesn't add it.
	changed, err := e.RefreshSkill(Codex)
	must(t, false, changed, err)
	if exists(f) {
		t.Fatal("refresh installed the skill")
	}

	// One from an older version is replaced, by the bridge or by setup.
	old := "---\nname: todo-for-ai\n---\nold"
	for _, update := range []func() (bool, error){
		func() (bool, error) { return e.RefreshSkill(Codex) },
		func() (bool, error) { return e.Setup(Codex, todoBin, true) },
	} {
		write(t, f, old)
		write(t, filepath.Join(filepath.Dir(f), skillMark), skillHash(old))
		changed, err = update()
		must(t, true, changed, err)
		if read(t, f) != Skill {
			t.Fatal("not updated")
		}
		changed, err = e.RefreshSkill(Codex)
		must(t, false, changed, err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(f), ".tmp-*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestSkillOfTheUserIsLeftAlone(t *testing.T) {
	for name, prepare := range map[string]func(f string){
		"changed":  func(f string) { write(t, f, Skill+"\nMy own rule.") },
		"not ours": func(f string) { write(t, f, "mine"); os.Remove(filepath.Join(filepath.Dir(f), skillMark)) },
	} {
		t.Run(name, func(t *testing.T) {
			e, home := testEnv(t)
			f := skillFile(home, ".agents")
			if _, err := e.Setup(Codex, todoBin, true); err != nil {
				t.Fatal(err)
			}
			prepare(f)
			mine := read(t, f)
			if _, err := e.Setup(Codex, todoBin, true); err != nil {
				t.Fatal(err)
			}
			if _, err := e.RefreshSkill(Codex); err != nil {
				t.Fatal(err)
			}
			if _, err := e.Remove(Codex); err != nil {
				t.Fatal(err)
			}
			if read(t, f) != mine {
				t.Error("the user's file was changed")
			}
		})
	}
}

// An agent set up before 0.6 has no guide yet: the apps show why, and
// setting it up again adds it.
func TestStatusReportsMissingSkill(t *testing.T) {
	e, home := testEnv(t)
	bin := filepath.Join(home, "todo")
	write(t, bin, "")
	if _, err := e.Setup(Codex, bin, true); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.Status(Codex); st.Problem != "" {
		t.Fatalf("problem = %q", st.Problem)
	}
	os.RemoveAll(filepath.Dir(skillFile(home, ".agents")))
	if st, _ := e.Status(Codex); !st.Configured || !strings.Contains(st.Problem, "without the guide") {
		t.Fatalf("status = %+v", st)
	}
	changed, err := e.Setup(Codex, bin, false)
	must(t, true, changed, err)
	if st, _ := e.Status(Codex); st.Problem != "" {
		t.Fatalf("problem = %q", st.Problem)
	}
}

func TestSkillFollowsClaudeConfigDir(t *testing.T) {
	e, home := testEnv(t)
	dir := filepath.Join(home, "elsewhere")
	e.Getenv = func(k string) string {
		if k == "CLAUDE_CONFIG_DIR" {
			return dir
		}
		return ""
	}
	if _, err := e.Setup(ClaudeCode, todoBin, true); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(dir, "skills", ServerName, "SKILL.md")) {
		t.Error("not in CLAUDE_CONFIG_DIR")
	}
}
