// Package bridge is `todo mcp`: an MCP server over stdio that an agent
// starts itself, and that forwards every call to the current To-do for AI
// server (the local one, or the remote URL, per config.toml).
//
// This is the default way agents connect, because:
//   - switching the app between local and remote never means editing agent configs;
//   - in local mode it starts the server if it isn't running;
//   - the token comes from config.toml, so agents need no env vars or headers;
//   - it tells the server which agent is calling (X-Todo-Agent).
package bridge

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/localserver"
	"github.com/niranjangirhe/To-do-for-AI/internal/mcpserver"
)

// Options configure the bridge.
type Options struct {
	Home    string
	Version string
	// Agent overrides the agent name sent to the server (default: the name
	// the agent reports when it connects).
	Agent string
	// StartServer starts the local server in the background. Required for
	// local mode; cmd/todo passes a function that runs `todo serve`.
	StartServer func() error
	// Service, if registered, runs the local server instead (the Mac app's
	// launchd agent); the bridge then never starts or replaces one itself.
	Service localserver.Service
	// Getenv reads the agent's environment, to find which chat is calling
	// (default os.Getenv).
	Getenv func(string) string
	In     io.Reader
	Out    io.Writer
	Logger *slog.Logger
}

// Run serves MCP on In/Out until the agent disconnects or ctx ends.
func Run(ctx context.Context, opt Options) error {
	log := opt.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	b := &bridge{opt: opt, log: log}
	getenv := opt.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	b.chat = detectChat(getenv)
	if opt.Agent != "" {
		b.agent.Store(opt.Agent)
	}
	if err := b.loadConfig(); err != nil {
		return err
	}

	// Tool and prompt definitions: from the server when reachable (it may be
	// a different version in remote mode), otherwise the built-in ones, so
	// the agent always gets its tools even if the server is down right now.
	defs, err := b.upstreamDefs(ctx)
	if err != nil {
		log.Warn("server not reachable at startup; using built-in tool definitions", "err", err)
		defs, err = builtinDefs(ctx, opt.Version)
		if err != nil {
			return err
		}
	}

	local := mcp.NewServer(&mcp.Implementation{Name: "todo-for-ai", Title: "To-do for AI", Version: opt.Version},
		&mcp.ServerOptions{Instructions: defs.instructions, Capabilities: &mcp.ServerCapabilities{}})
	for _, t := range defs.tools {
		local.AddTool(t, b.forwardTool)
	}
	for _, p := range defs.prompts {
		local.AddPrompt(p, b.forwardPrompt)
	}
	err = local.Run(ctx, &mcp.IOTransport{Reader: io.NopCloser(skipBOM(opt.In)), Writer: nopWriteCloser{opt.Out}})
	b.closeSession()
	if errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

type bridge struct {
	opt   Options
	log   *slog.Logger
	agent atomic.Value // string
	chat  *chat        // nil if the agent didn't say which chat

	mu      sync.Mutex
	cfg     *config.Config
	session *mcp.ClientSession
}

func (b *bridge) loadConfig() error {
	cfg, err := config.Load(b.opt.Home)
	if err != nil {
		return err
	}
	b.mu.Lock()
	b.cfg = cfg
	b.mu.Unlock()
	return nil
}

// headerTransport adds the token, agent name and chat to every request.
type headerTransport struct {
	token string
	agent func() string
	chat  func() (id, name string)
	base  http.RoundTripper
}

func (t *headerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+t.token)
	if a := t.agent(); a != "" {
		r.Header.Set(mcpserver.AgentHeader, a)
	}
	if t.chat != nil {
		id, name := t.chat()
		if id != "" {
			r.Header.Set(mcpserver.SessionHeader, url.PathEscape(id))
		}
		if name != "" {
			r.Header.Set(mcpserver.SessionNameHeader, url.PathEscape(name))
		}
	}
	return t.base.RoundTrip(r)
}

func (b *bridge) agentName() string {
	s, _ := b.agent.Load().(string)
	return s
}

// connect returns a session to the current server, starting the local
// server if needed. Sessions are reused until a call fails.
func (b *bridge) connect(ctx context.Context) (*mcp.ClientSession, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.session != nil {
		return b.session, nil
	}
	base, token := b.cfg.Endpoint()
	if b.cfg.Mode == config.ModeLocal {
		if err := localserver.Ensure(ctx, localserver.Options{
			BaseURL: base, Token: token, Version: b.opt.Version, Start: b.opt.StartServer, Service: b.opt.Service, Logger: b.log,
		}); err != nil {
			return nil, err
		}
	}
	if h, err := localserver.Probe(ctx, base); err == nil && h.Problem != "" {
		return nil, fmt.Errorf("the To-do for AI server at %s is running but can't open the list: %s. Tell the user", base, h.Problem)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "todo-bridge", Version: b.opt.Version}, nil)
	httpc := &http.Client{
		Timeout:   60 * time.Second,
		Transport: &headerTransport{token: token, agent: b.agentName, chat: b.chat.get, base: http.DefaultTransport},
	}
	cs, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             base + "/mcp",
		HTTPClient:           httpc,
		DisableStandaloneSSE: true,
		MaxRetries:           1,
	}, nil)
	if err != nil {
		return nil, b.unreachable(base, err)
	}
	b.session = cs
	return cs, nil
}

func (b *bridge) closeSession() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.session != nil {
		_ = b.session.Close()
		b.session = nil
	}
}

func (b *bridge) unreachable(base string, err error) error {
	if msg := strings.ToLower(err.Error()); strings.Contains(msg, "401") || strings.Contains(msg, "unauthorized") {
		return fmt.Errorf("the To-do for AI server at %s rejected the access token. Ask the user to check the token in the To-do for AI app", base)
	}
	if b.cfg.Mode == config.ModeRemote {
		return fmt.Errorf("can't reach the To-do for AI server at %s (%v). Ask the user to check the server URL in the To-do for AI app, or their network", base, err)
	}
	return fmt.Errorf("can't reach the local To-do for AI server at %s (%v). Ask the user to open the To-do for AI app", base, err)
}

func (b *bridge) noteAgent(ci *mcp.Implementation) {
	if b.agentName() == "" && ci != nil && ci.Name != "" {
		b.agent.Store(ci.Name)
	}
}

// call runs fn against the server. If it fails because the connection broke
// (server restarted, mode switched in the app), it reloads the config,
// reconnects once and retries.
func call[T any](ctx context.Context, b *bridge, fn func(*mcp.ClientSession) (T, error)) (T, error) {
	var zero T
	cs, err := b.connect(ctx)
	if err != nil {
		return zero, err
	}
	res, err := fn(cs)
	if err == nil {
		return res, nil
	}
	b.log.Warn("call failed; reconnecting", "err", err)
	b.closeSession()
	if cerr := b.loadConfig(); cerr != nil {
		return zero, cerr
	}
	cs, cerr := b.connect(ctx)
	if cerr != nil {
		return zero, cerr
	}
	return fn(cs)
}

func (b *bridge) forwardTool(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	b.noteAgent(req.ClientInfo())
	res, err := call(ctx, b, func(cs *mcp.ClientSession) (*mcp.CallToolResult, error) {
		return cs.CallTool(ctx, &mcp.CallToolParams{Name: req.Params.Name, Arguments: req.Params.Arguments})
	})
	if err != nil {
		// Report as a tool error the agent can read and relay, not a protocol error.
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, nil
	}
	return res, nil
}

func (b *bridge) forwardPrompt(ctx context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	if req.Session != nil {
		if p := req.Session.InitializeParams(); p != nil {
			b.noteAgent(p.ClientInfo)
		}
	}
	return call(ctx, b, func(cs *mcp.ClientSession) (*mcp.GetPromptResult, error) {
		return cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: req.Params.Name, Arguments: req.Params.Arguments})
	})
}

type defs struct {
	instructions string
	tools        []*mcp.Tool
	prompts      []*mcp.Prompt
}

func listDefs(ctx context.Context, cs *mcp.ClientSession) (*defs, error) {
	d := &defs{}
	if ir := cs.InitializeResult(); ir != nil {
		d.instructions = ir.Instructions
	} else if dr, err := cs.Discover(ctx, nil); err == nil {
		d.instructions = dr.Instructions
	}
	for t, err := range cs.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}
		d.tools = append(d.tools, t)
	}
	for p, err := range cs.Prompts(ctx, nil) {
		if err != nil {
			return nil, err
		}
		d.prompts = append(d.prompts, p)
	}
	return d, nil
}

func (b *bridge) upstreamDefs(ctx context.Context) (*defs, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	cs, err := b.connect(ctx)
	if err != nil {
		return nil, err
	}
	d, err := listDefs(ctx, cs)
	if err != nil {
		b.closeSession()
		return nil, err
	}
	return d, nil
}

// builtinDefs reads the definitions from this binary's own MCP server,
// without a database (definitions don't touch it).
func builtinDefs(ctx context.Context, version string) (*defs, error) {
	srv := mcpserver.New(nil, version)
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		return nil, err
	}
	defer ss.Close()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "todo-bridge"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		return nil, err
	}
	defer cs.Close()
	return listDefs(ctx, cs)
}

// skipBOM drops a UTF-8 byte order mark at the start of r. Some Windows
// tools (Windows PowerShell 5.1, .NET Framework programs) write one before
// the first message, and the JSON decoder would otherwise stop on it.
func skipBOM(r io.Reader) io.Reader {
	br := bufio.NewReader(r)
	if b, err := br.Peek(3); err == nil && bytes.Equal(b, []byte{0xEF, 0xBB, 0xBF}) {
		_, _ = br.Discard(3)
	}
	return br
}
