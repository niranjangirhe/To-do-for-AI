package agents

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The agent guide: a skill that teaches agents to use the list well. Agents
// load it by themselves when they need it.
//
// It is installed as a file in each agent's own skills folder. Skills can
// also be served over MCP, but Claude Code loads those only in some of its
// modes, Codex and Antigravity don't say that they do, and an agent that
// got it both ways would show it twice (docs/research/agents.md).

//go:embed skill/SKILL.md
var Skill string

// skillMark, next to the skill, holds the hash of what we wrote. A file
// without it, or that no longer matches, is the user's: never touched.
const (
	skillMark    = ".installed-by-fetchup"
	oldSkillMark = ".installed-by-todo-for-ai"
)

// skillDir is where agent id looks for our skill. Codex and both
// Antigravity apps share ~/.agents/skills.
func (e Env) skillDir(id string) string {
	base := filepath.Join(e.HomeDir, ".agents")
	if id == ClaudeCode {
		base = filepath.Join(e.HomeDir, ".claude")
		if d := e.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
			base = d
		}
	}
	return filepath.Join(base, "skills", ServerName)
}

type skillState int

const (
	skillMissing skillState = iota
	skillCurrent
	skillOutdated // ours, from another version
	skillTheirs   // changed by the user, or not from us
)

func skillHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func (e Env) skillState(id string) (skillState, error) {
	return readSkillState(e.skillDir(id), skillMark)
}

func readSkillState(dir, markName string) (skillState, error) {
	have, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if errors.Is(err, fs.ErrNotExist) {
		return skillMissing, nil
	} else if err != nil {
		return skillTheirs, err
	}
	mark, err := os.ReadFile(filepath.Join(dir, markName))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return skillTheirs, err
	}
	switch {
	case strings.TrimSpace(string(mark)) != skillHash(string(have)):
		return skillTheirs, nil
	case string(have) == Skill:
		return skillCurrent, nil
	}
	return skillOutdated, nil
}

// installSkill writes the skill for agent id, unless a file there is the
// user's own. It reports whether anything changed.
func (e Env) installSkill(id string) (bool, error) {
	st, err := e.skillState(id)
	if err != nil || st == skillCurrent || st == skillTheirs {
		return false, err
	}
	return true, writeSkill(e.skillDir(id))
}

func writeSkill(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// The mark first: if the second write fails, the file doesn't match it
	// and is left alone rather than overwritten.
	for _, f := range []struct{ name, text string }{{skillMark, skillHash(Skill) + "\n"}, {"SKILL.md", Skill}} {
		tmp, err := os.CreateTemp(dir, ".tmp-*")
		if err != nil {
			return err
		}
		_, err = tmp.WriteString(f.text)
		err = errors.Join(err, tmp.Chmod(0o644), tmp.Close())
		if err == nil {
			err = os.Rename(tmp.Name(), filepath.Join(dir, f.name))
		}
		if err != nil {
			os.Remove(tmp.Name())
			return err
		}
	}
	return nil
}

// RefreshSkill brings a skill that we installed for agent id up to this
// version. It installs nothing new: adding files to another program's
// folder waits for the user to set the agent up. The bridge calls it, so an
// update of the app reaches the agents by itself.
func (e Env) RefreshSkill(id string) (bool, error) {
	e = e.withDefaults()
	if st, err := e.skillState(id); err != nil || st != skillOutdated {
		return false, err
	}
	return true, writeSkill(e.skillDir(id))
}

// removeSkill deletes the skill we installed for agent id, unless the user
// changed it or another agent that is set up reads the same folder.
func (e Env) removeSkill(id string) (bool, error) {
	dir := e.skillDir(id)
	for _, other := range IDs {
		if other == id || e.skillDir(other) != dir {
			continue
		}
		if st, err := e.Status(other); err != nil || st.Configured {
			return false, err
		}
	}
	st, err := e.skillState(id)
	if err != nil || (st != skillCurrent && st != skillOutdated) {
		return false, err
	}
	return true, deleteSkill(dir, skillMark)
}

func deleteSkill(dir, markName string) error {
	for _, name := range []string{"SKILL.md", markName} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	// Only if nothing else is in it; the skills folder itself stays.
	_ = os.Remove(dir)
	return nil
}
