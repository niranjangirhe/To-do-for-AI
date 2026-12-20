package bridge

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sync"
)

// The bridge is started by the agent once per chat, so it can tell the
// server which chat is calling. The chat ID comes from the agent's
// environment; the chat's title is read from the agent's own files on every
// call, because a chat gets its title (and may be renamed) after it starts.
//
// Supported:
//   - Claude Code: CLAUDE_CODE_SESSION_ID; title from the transcript
//     ($CLAUDE_CONFIG_DIR or ~/.claude)/projects/*/<id>.jsonl, the last
//     "custom-title" record (falling back to "summary" records).
//   - Codex: CODEX_THREAD_ID; title from ($CODEX_HOME or ~/.codex)/session_index.jsonl.
//   - Any agent: TODO_SESSION_ID and TODO_SESSION_NAME, which win over the above.

// chat finds the calling chat's ID and current title.
type chat struct {
	id        string
	fixedName string // TODO_SESSION_NAME
	titleOf   func() string

	mu sync.Mutex
}

// detectChat reads the chat from the environment. Returns nil if the agent
// gave nothing that identifies the chat.
func detectChat(getenv func(string) string) *chat {
	home, _ := os.UserHomeDir()
	dir := func(env, def string) string {
		if v := getenv(env); v != "" {
			return v
		}
		if home == "" {
			return ""
		}
		return filepath.Join(home, def)
	}
	c := &chat{id: getenv("TODO_SESSION_ID"), fixedName: getenv("TODO_SESSION_NAME")}
	switch {
	case getenv("CLAUDE_CODE_SESSION_ID") != "":
		id := getenv("CLAUDE_CODE_SESSION_ID")
		if c.id == "" {
			c.id = id
		}
		if base := dir("CLAUDE_CONFIG_DIR", ".claude"); base != "" {
			c.titleOf = claudeTitle(filepath.Join(base, "projects"), id)
		}
	case getenv("CODEX_THREAD_ID") != "":
		id := getenv("CODEX_THREAD_ID")
		if c.id == "" {
			c.id = id
		}
		if base := dir("CODEX_HOME", ".codex"); base != "" {
			c.titleOf = jsonlTitle(func() string { return filepath.Join(base, "session_index.jsonl") },
				[]byte(id), func(line []byte) string {
					var r struct {
						ID   string `json:"id"`
						Name string `json:"thread_name"`
					}
					if json.Unmarshal(line, &r) == nil && r.ID == id {
						return r.Name
					}
					return ""
				})
		}
	}
	if c.id == "" && c.fixedName == "" {
		return nil
	}
	return c
}

// get returns the chat ID and its title right now.
func (c *chat) get() (id, name string) {
	if c == nil {
		return "", ""
	}
	if c.fixedName != "" || c.titleOf == nil {
		return c.id, c.fixedName
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.id, c.titleOf()
}

// claudeTitle follows a Claude Code transcript for the chat's title.
func claudeTitle(projects, id string) func() string {
	var path string
	find := func() string {
		if path == "" {
			if m, _ := filepath.Glob(filepath.Join(projects, "*", id+".jsonl")); len(m) > 0 {
				path = m[0]
			}
		}
		return path
	}
	var summary string
	return jsonlTitle(find, []byte(`"type":"`), func(line []byte) string {
		var r struct {
			Type        string `json:"type"`
			CustomTitle string `json:"customTitle"`
			Summary     string `json:"summary"`
		}
		if !bytes.Contains(line, []byte(`"custom-title"`)) && !bytes.Contains(line, []byte(`"summary"`)) {
			return ""
		}
		if json.Unmarshal(line, &r) != nil {
			return ""
		}
		switch r.Type {
		case "custom-title":
			return r.CustomTitle
		case "summary":
			// Older Claude Code versions only write summaries; a custom title wins.
			summary = r.Summary
		}
		return ""
	}, func() string { return summary })
}

// jsonlTitle follows an append-only JSON Lines file and returns the last
// title that pick finds in it. Only lines containing hint are decoded. It
// reads only what was added since the last call, so it stays cheap on long
// transcripts. fallback, if given, is used when no line matched.
func jsonlTitle(path func() string, hint []byte, pick func([]byte) string, fallback ...func() string) func() string {
	var (
		file   string
		offset int64
		title  string
	)
	return func() string {
		p := path()
		if p == "" {
			return title
		}
		if p != file {
			file, offset, title = p, 0, ""
		}
		st, err := os.Stat(p)
		if err != nil {
			return title
		}
		if st.Size() < offset { // rewritten: start over
			offset, title = 0, ""
		}
		if st.Size() > offset {
			offset, title = scanFrom(p, offset, title, hint, pick)
		}
		if title == "" && len(fallback) > 0 {
			return fallback[0]()
		}
		return title
	}
}

// scanFrom reads complete lines of p from offset and returns the offset
// after the last complete line and the latest title found.
func scanFrom(p string, offset int64, title string, hint []byte, pick func([]byte) string) (int64, string) {
	f, err := os.Open(p)
	if err != nil {
		return offset, title
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return offset, title
	}
	r := bufio.NewReaderSize(f, 256*1024)
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			// At EOF a partial last line is read again next time, once it's complete.
			return offset, title
		}
		offset += int64(len(line))
		if bytes.Contains(line, hint) {
			if t := pick(line); t != "" {
				title = t
			}
		}
	}
}
