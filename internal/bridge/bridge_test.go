package bridge_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/niranjangirhe/To-do-for-AI/internal/bridge"
	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/core"
	"github.com/niranjangirhe/To-do-for-AI/internal/pgtest"
	"github.com/niranjangirhe/To-do-for-AI/internal/testutil"
)

// startBridge runs the bridge with the given home folder and connects an
// MCP client to it over pipes, the way an agent would over stdio.
func startBridge(t *testing.T, home, clientName string, startServer func() error) *mcp.ClientSession {
	t.Helper()
	return startBridgeEnv(t, home, clientName, startServer, nil)
}

// startBridgeEnv is startBridge with the agent's environment (for the chat).
func startBridgeEnv(t *testing.T, home, clientName string, startServer func() error, env map[string]string) *mcp.ClientSession {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	agentToBridgeR, agentToBridgeW := io.Pipe()
	bridgeToAgentR, bridgeToAgentW := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- bridge.Run(ctx, bridge.Options{
			Home: home, Version: "test", StartServer: startServer,
			Getenv: func(k string) string { return env[k] },
			In:     agentToBridgeR, Out: bridgeToAgentW,
		})
		bridgeToAgentW.Close()
	}()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: clientName, Version: "1"}, nil).Connect(ctx,
		&mcp.IOTransport{Reader: bridgeToAgentR, Writer: agentToBridgeW}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cs.Close()
		agentToBridgeW.Close()
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("bridge did not stop")
		}
	})
	return cs
}

func writeConfig(t *testing.T, home string, c config.Config) {
	t.Helper()
	if c.Token == "" {
		c.Token = testutil.Token
	}
	if c.Port == 0 {
		c.Port = config.DefaultPort
	}
	if err := c.Save(home); err != nil {
		t.Fatal(err)
	}
}

func TestBridgeRemoteMode(t *testing.T) {
	s := testutil.StartServer(t)
	home := t.TempDir()
	writeConfig(t, home, config.Config{Mode: config.ModeRemote, ServerURL: s.URL, RemoteToken: testutil.Token})

	cs := startBridge(t, home, "claude-code", nil)
	if ir := cs.InitializeResult(); ir == nil || !strings.Contains(ir.Instructions, "To-do for AI") {
		t.Errorf("instructions not forwarded: %+v", ir)
	}

	out := testutil.MustCall(t, cs, "create_item", map[string]any{
		"title": "Through the bridge", "summary": "Created via todo mcp.",
	})
	if !strings.Contains(out, "Created td_") {
		t.Fatalf("create: %s", out)
	}
	res, err := s.Svc.List(context.Background(), core.ListFilter{})
	if err != nil || len(res.Items) != 1 {
		t.Fatalf("server has %v, %v", res, err)
	}
	it, _ := s.Svc.Get(context.Background(), res.Items[0].ID, core.GetOptions{})
	if it.CreatedBy.Name != "claude-code" {
		t.Errorf("author = %q; the bridge should pass the agent's name", it.CreatedBy.Name)
	}

	// Prompts are forwarded too.
	pr, err := cs.GetPrompt(context.Background(), &mcp.GetPromptParams{Name: "pull", Arguments: map[string]string{"item": "td_abc123"}})
	if err != nil || !strings.Contains(pr.Messages[0].Content.(*mcp.TextContent).Text, "pull_item") {
		t.Errorf("prompt: %v %v", pr, err)
	}
}

func TestBridgeSendsChat(t *testing.T) {
	s := testutil.StartServer(t)
	home := t.TempDir()
	writeConfig(t, home, config.Config{Mode: config.ModeRemote, ServerURL: s.URL, RemoteToken: testutil.Token})

	claudeDir := t.TempDir()
	id := "11111111-2222-3333-4444-555555555555"
	dir := filepath.Join(claudeDir, "projects", "-repo")
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, id+".jsonl"),
		[]byte(`{"type":"custom-title","customTitle":"Build the macOS app ✨","sessionId":"`+id+`"}`+"\n"), 0o600)

	cs := startBridgeEnv(t, home, "claude-code", nil, map[string]string{"CLAUDE_CODE_SESSION_ID": id, "CLAUDE_CONFIG_DIR": claudeDir})
	out := testutil.MustCall(t, cs, "create_item", map[string]any{"title": "From a chat", "summary": "Has a chat name."})
	if !strings.Contains(out, "Created td_") {
		t.Fatalf("create: %s", out)
	}
	res, _ := s.Svc.List(context.Background(), core.ListFilter{Session: "macos app"})
	if len(res.Items) != 1 {
		t.Fatalf("session filter found %d items", len(res.Items))
	}
	it, _ := s.Svc.Get(context.Background(), res.Items[0].ID, core.GetOptions{Progress: true})
	if it.CreatedBy.SessionID != id || it.CreatedBy.SessionName != "Build the macOS app ✨" {
		t.Errorf("created_by = %+v", it.CreatedBy)
	}
	got := testutil.MustCall(t, cs, "get_item", map[string]any{"id": it.ID})
	if !strings.Contains(got, "claude-code (Build the macOS app ✨) · created") {
		t.Errorf("get_item doesn't show the chat:\n%s", got)
	}
}

func TestBridgeServerDownGivesToolsAndClearError(t *testing.T) {
	// Nothing listens on this URL.
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	url := "http://" + ln.Addr().String()
	ln.Close()

	home := t.TempDir()
	writeConfig(t, home, config.Config{Mode: config.ModeRemote, ServerURL: url, RemoteToken: "x"})
	cs := startBridge(t, home, "codex", nil)

	n := 0
	for _, err := range cs.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		n++
	}
	if n != 9 {
		t.Errorf("tools = %d, want the 9 built-in tools even with the server down", n)
	}
	text, isErr := testutil.Call(t, cs, "list_items", nil)
	if !isErr || !strings.Contains(text, "can't reach") || !strings.Contains(text, "server URL") {
		t.Errorf("want a clear error, got isErr=%v %q", isErr, text)
	}
}

func TestBridgeWrongToken(t *testing.T) {
	s := testutil.StartServer(t)
	home := t.TempDir()
	writeConfig(t, home, config.Config{Mode: config.ModeRemote, ServerURL: s.URL, RemoteToken: "wrong-token-123456"})
	cs := startBridge(t, home, "codex", nil)
	text, isErr := testutil.Call(t, cs, "list_items", nil)
	if !isErr || !strings.Contains(text, "token") {
		t.Errorf("want token error, got isErr=%v %q", isErr, text)
	}
}

// In local mode the bridge starts the server when nothing is listening.
func TestBridgeLocalModeStartsServer(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	home := t.TempDir()
	writeConfig(t, home, config.Config{Mode: config.ModeLocal, Port: port})

	s := testutil.StartServer(t) // a ready handler; we'll serve it on the configured port when asked
	started := 0
	start := func() error {
		started++
		l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			return err
		}
		hs := &httptest.Server{Listener: l, Config: &http.Server{Handler: s.HTTP.Config.Handler}}
		hs.Start()
		t.Cleanup(hs.Close)
		return nil
	}
	cs := startBridge(t, home, "antigravity", start)
	testutil.MustCall(t, cs, "create_item", map[string]any{"title": "Local mode", "summary": "Started the server on demand."})
	testutil.MustCall(t, cs, "list_items", nil)
	if started != 1 {
		t.Errorf("server started %d times, want 1", started)
	}
}

func TestMain(m *testing.M) {
	os.Unsetenv("TODO_FOR_AI_HOME")
	pgtest.Main(m)
}
