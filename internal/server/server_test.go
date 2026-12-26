package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Ken501/vyos-mcp-server/internal/vyos"
)

const (
	key    = "the-api-key"
	config = `set interfaces dummy dum0 address '192.0.2.1/32'
set interfaces dummy dum0 description 'old'
set interfaces wireguard wg0 private-key 'c2VjcmV0LXdn'
set service snmp community s3cret-community authorization 'ro'
set system host-name 'edge'
set system login user vyos authentication encrypted-password '$6$hash'
`
)

// fake is a router that answers with fixed data and records what would change it.
type fake struct {
	mu      sync.Mutex
	changes []string
	config  string
	after   string // the configuration once something was committed
	noUndo  bool   // a version without commit-confirm
	broken  bool   // the connection breaks during a commit
	action  string
	later   int // commit in the background: how many reads still show the old configuration
	never   bool
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	answer := func(status int, data any, problem string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": status == 200, "data": data, "error": problem})
	}
	var body map[string]any
	if json.NewDecoder(r.Body).Decode(&body) != nil || body["key"] != key {
		answer(401, nil, "Valid API key is required")
		return
	}
	delete(body, "key")
	var words []string
	if path, ok := body["path"].([]any); ok {
		for _, p := range path {
			words = append(words, p.(string))
		}
	}
	path := strings.Join(words, " ")
	switch r.URL.Path {
	case "/show":
		switch path {
		case "configuration commands":
			if f.later > 0 {
				if f.later--; f.later == 0 {
					f.config = f.after
				}
			}
			answer(200, f.config, "")
		case "version":
			answer(200, "Version: VyOS 1.5\n", "")
		case "log tail 200":
			answer(200, "one\nTwo dhcp\nthree\n", "")
		case "conntrack table ipv4":
			answer(200, "Id  Source\n--  ------\n1   192.0.2.1\n2   192.0.2.2\n3   192.0.2.3\n", "")
		default:
			answer(400, nil, "Invalid command: show ["+path+"]")
		}
		return
	case "/retrieve":
		switch path {
		case "system host-name":
			answer(200, "edge", "")
		case "system config-management commit-confirm action":
			answer(200, f.action, "")
		case "interfaces wireguard":
			answer(200, map[string]any{"wg0": map[string]any{"private-key": "c2VjcmV0LXdn", "port": "51820"}}, "")
		default:
			answer(400, nil, "Configuration under specified path is empty")
		}
		return
	}
	if v, ok := body["confirm_time"].(string); ok && r.URL.Path == "/configure" {
		if f.noUndo {
			answer(200, nil, "")
		} else {
			answer(400, nil, "confirm_time: not a number, in "+v+key)
		}
		return
	}
	raw, _ := json.Marshal(body)
	f.changes = append(f.changes, r.URL.Path+" "+string(raw))
	if r.URL.Path == "/configure" || body["op"] == "load" {
		if f.broken {
			panic(http.ErrAbortHandler)
		}
		if f.never || f.later > 0 {
			answer(200, "commit will be called in the background", "")
			return
		}
		if f.after != "" {
			f.config = f.after
		}
	}
	answer(200, "done", "")
}

func (f *fake) recorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.changes)
}

// connect starts a server in front of a fake router and returns a client's session.
func connect(t *testing.T, mode Mode, f *fake, log *slog.Logger) *mcp.ClientSession {
	t.Helper()
	if f.config == "" {
		f.config = config
	}
	router := httptest.NewUnstartedServer(f)
	router.Config.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	router.StartTLS()
	t.Cleanup(router.Close)
	client, err := vyos.NewClient(vyos.Config{URL: router.URL, Key: key, InsecureSkipVerify: true, ReadOnly: mode == ReadOnly})
	if err != nil {
		t.Fatal(err)
	}
	st, ct := mcp.NewInMemoryTransports()
	if _, err := New(Options{Client: client, Mode: mode, Version: "test", Log: log}).Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func quiet() *slog.Logger { return slog.New(slog.DiscardHandler) }

func call(t *testing.T, s *mcp.ClientSession, tool string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return err.Error(), false
	}
	var b strings.Builder
	for _, c := range res.Content {
		if text, ok := c.(*mcp.TextContent); ok {
			b.WriteString(text.Text)
		}
	}
	return b.String(), !res.IsError
}

func TestToolsPerMode(t *testing.T) {
	for mode, want := range map[Mode]struct {
		count    int
		has, not string
	}{
		ReadOnly: {20, "show", "ping"},
		Operate:  {25, "reset", "configure"},
		Manage:   {28, "configure", "load_config"},
		Admin:    {35, "load_config", ""},
	} {
		t.Run(mode.String(), func(t *testing.T) {
			s := connect(t, mode, &fake{}, quiet())
			var names []string
			for tool, err := range s.Tools(t.Context(), nil) {
				if err != nil {
					t.Fatal(err)
				}
				names = append(names, tool.Name)
				if mode == ReadOnly && !tool.Annotations.ReadOnlyHint {
					t.Errorf("%s isn't marked as read-only", tool.Name)
				}
			}
			if len(names) != want.count || !slices.Contains(names, want.has) || slices.Contains(names, want.not) {
				t.Errorf("%d tools: %v; want %d with %s and without %s", len(names), names, want.count, want.has, want.not)
			}
		})
	}
}

func TestReading(t *testing.T) {
	f := &fake{}
	s := connect(t, ReadOnly, f, quiet())
	for _, tt := range []struct {
		tool      string
		args      map[string]any
		ok        bool
		want, not string
	}{
		{"show", map[string]any{"command": "show version"}, true, "VyOS 1.5", ""},
		{"show", map[string]any{"command": "file /config/config.boot"}, false, "admin mode", ""},
		{"show", map[string]any{"command": "fi /config/config.boot"}, false, "admin mode", ""},
		{"show", map[string]any{"command": "version | cat"}, false, "can't be part", ""},
		{"show", map[string]any{"command": "interfaces wireguard wg0 private-k"}, false, "secret", ""},
		{"show", map[string]any{"command": ""}, false, "say what to show", ""},
		{"get_system_status", nil, true, "failed:", ""}, // one command works, the others don't
		{"get_nat", nil, false, "Invalid command", ""},
		{"get_logs", map[string]any{"contains": "DHCP"}, true, "Two dhcp", "three"},
		{"get_connections", map[string]any{"limit": 1}, true, "1 of 3", "192.0.2.2"},
		{"get_interfaces", map[string]any{"name": "strange"}, false, "set type", ""},
		{"get_config", nil, true, "dum0", "s3cret"},
		{"get_config", map[string]any{"path": "interfaces wireguard"}, true, "[redacted]", "c2VjcmV0"},
		{"get_config", map[string]any{"path": "interfaces wireguard", "format": "json"}, true, "51820", "c2VjcmV0"},
		{"get_config", map[string]any{"path": "vpn"}, false, "nothing is configured", ""},
		{"get_config", map[string]any{"format": "xml"}, false, "commands or json", ""},
		{"search_config", map[string]any{"contains": []string{"DUM0", "192.0.2.1"}}, true, `"count":1`, "old"},
		{"search_config", map[string]any{"contains": []string{"$6$hash"}}, true, `"count":0`, ""}, // no guessing secrets
		{"get_config_history", map[string]any{"revision": -1}, false, "negative", ""},
		{"preview_changes", map[string]any{"commands": []string{"delete interfaces dummy dum0"}}, true, "removes 2", ""},
		{"preview_changes", map[string]any{"commands": []string{"set interfaces dummy dum0 description 'old'"}}, true, "already configured", ""},
		{"preview_changes", map[string]any{"commands": []string{"set system login user x"}}, true, `"needs_mode":"admin"`, ""},
	} {
		out, ok := call(t, s, tt.tool, tt.args)
		if ok != tt.ok || !strings.Contains(out, tt.want) || (tt.not != "" && strings.Contains(out, tt.not)) {
			t.Errorf("%s %v = %v %s; want %v with %q and not %q", tt.tool, tt.args, ok, out, tt.ok, tt.want, tt.not)
		}
	}
	if got := f.recorded(); len(got) != 0 {
		t.Errorf("read-only mode changed something: %v", got)
	}
}

func TestChanging(t *testing.T) {
	f := &fake{}
	s := connect(t, Admin, f, quiet())
	set := []string{"set interfaces dummy dum0 description 'my LAN'"}
	for _, tt := range []struct {
		tool   string
		args   map[string]any
		ok     bool
		out    string
		change string // what reaches the router; empty for nothing
	}{
		{"configure", map[string]any{"commands": set}, true, `"pending":true`, `/configure {"commands":[{"op":"set","path":["interfaces","dummy","dum0","description","my LAN"]}],"confirm_time":5}`},
		{"configure", map[string]any{"commands": set, "undo_in_minutes": 0}, false, `\"edge\"`, ""},
		{"configure", map[string]any{"commands": set, "undo_in_minutes": 0, "confirm": "edge"}, true, "save_config", `/configure {"commands":[{"op":"set","path":["interfaces","dummy","dum0","description","my LAN"]}]}`},
		{"configure", map[string]any{"commands": set, "undo_in_minutes": 90}, false, "between 1 and 60", ""},
		{"configure", map[string]any{"commands": []string{"set service snmp community [redacted]"}}, false, "real value", ""},
		{"configure", map[string]any{"commands": []string{"commit"}}, false, "not a command", ""},
		{"configure", map[string]any{"commands": []string{}}, false, "empty", ""},
		{"confirm_changes", map[string]any{"save": false}, true, `"saved":false`, `/config-file {"op":"confirm"}`},
		{"confirm_changes", nil, true, `"saved":true`, `/config-file {"op":"confirm"}` + "\n" + `/config-file {"op":"save"}`},
		{"save_config", map[string]any{"backup": "before-upgrade"}, true, "/config/mcp-before-upgrade.config", `/config-file {"file":"/config/mcp-before-upgrade.config","op":"save"}`},
		{"save_config", map[string]any{"backup": "../config.boot"}, false, "letters", ""},
		{"load_config", map[string]any{"backup": "a", "config": "b", "confirm": "edge"}, false, "either", ""},
		{"load_config", map[string]any{"backup": "a"}, false, "host name", ""},
		{"load_config", map[string]any{"backup": "a", "confirm": "edge"}, true, `"pending":true`, `/config-file {"confirm_time":5,"file":"/config/mcp-a.config","op":"load"}`},
		{"ping", map[string]any{"host": "192.0.2.9", "count": 50}, true, "done", `/ping {"count":10,"host":"192.0.2.9","op":"ping"}`},
		{"ping", map[string]any{"host": "-f"}, false, "valid host", ""},
		{"reset", map[string]any{"command": "ip bgp all"}, false, "host name", ""},
		{"reset", map[string]any{"command": "reset ip bgp all", "confirm": "edge"}, true, "done", `/reset {"op":"reset","path":["ip","bgp","all"]}`},
		{"reset", map[string]any{"command": "ip bgp all; reboot", "confirm": "edge"}, false, "can't be part", ""},
		{"manage_image", map[string]any{"action": "add", "url": "http://example.com/a.iso", "confirm": "edge"}, false, "https", ""},
		{"power", map[string]any{"action": "reboot"}, false, "host name", ""},
		{"power", map[string]any{"action": "reboot", "in_minutes": 10, "confirm": "edge"}, true, "done", `/reboot {"op":"reboot","path":["in","10"]}`},
		{"power", map[string]any{"action": "halt", "confirm": "edge"}, false, "must be", ""},
	} {
		before := len(f.recorded())
		out, ok := call(t, s, tt.tool, tt.args)
		if ok != tt.ok || !strings.Contains(strings.ReplaceAll(out, `"edge"`, `\"edge\"`), tt.out) {
			t.Errorf("%s %v = %v %s; want %v with %q", tt.tool, tt.args, ok, out, tt.ok, tt.out)
		}
		if got := strings.Join(f.recorded()[before:], "\n"); got != tt.change {
			t.Errorf("%s %v sent %q, want %q", tt.tool, tt.args, got, tt.change)
		}
	}
}

func TestConfigureReportsTheDifference(t *testing.T) {
	f := &fake{after: strings.Replace(config, "'old'", "'new'", 1), action: "reload"}
	s := connect(t, Manage, f, quiet())
	out, ok := call(t, s, "configure", map[string]any{"commands": []string{"set interfaces dummy dum0 description 'new'"}})
	for _, want := range []string{"\"added\":[\"set interfaces dummy dum0 description 'new'\"]", "\"removed\":[\"set interfaces dummy dum0 description 'old'\"]", "goes back"} {
		if !ok || !strings.Contains(out, want) {
			t.Errorf("configure = %v %s; want %q", ok, out, want)
		}
	}
}

// VyOS commits changes to its own API after it answered.
func TestCommitInTheBackground(t *testing.T) {
	oldFor, oldEvery := settleFor, settleEvery
	settleFor, settleEvery = 200*time.Millisecond, time.Millisecond
	defer func() { settleFor, settleEvery = oldFor, oldEvery }()
	args := map[string]any{"commands": []string{"set service https listen-address 192.0.2.1"}}
	f := &fake{after: config + "set service https listen-address '192.0.2.1'\n", later: 4}
	if out, ok := call(t, connect(t, Admin, f, quiet()), "configure", args); !ok || !strings.Contains(out, `"added":["set service https`) || strings.Contains(out, "background, because") {
		t.Errorf("a late commit = %v %s", ok, out)
	}
	if out, ok := call(t, connect(t, Admin, &fake{never: true}, quiet()), "configure", args); !ok || !strings.Contains(out, "hasn't finished or has refused") {
		t.Errorf("a refused commit = %v %s", ok, out)
	}
}

func TestProtectedNeedsAdmin(t *testing.T) {
	f := &fake{}
	s := connect(t, Manage, f, quiet())
	for _, c := range []string{
		"set system login user x authentication plaintext-password y", "delete system", "delete service https", "set service ssh port 22",
		"set high-availability vrrp group a transition-script master /config/x", "set container name x image y",
	} {
		if out, ok := call(t, s, "configure", map[string]any{"commands": []string{c}}); ok || !strings.Contains(out, "admin mode") {
			t.Errorf("manage mode allowed %q: %s", c, out)
		}
	}
	if got := f.recorded(); len(got) != 0 {
		t.Errorf("reached the router: %v", got)
	}
}

// Without commit-confirm, a change must not look as if it undid itself.
func TestRouterThatCannotUndo(t *testing.T) {
	f := &fake{noUndo: true}
	s := connect(t, Manage, f, quiet())
	args := map[string]any{"commands": []string{"set interfaces dummy dum0 description 'x'"}}
	if out, ok := call(t, s, "configure", args); ok || !strings.Contains(out, "can't undo") {
		t.Errorf("configure = %v %s", ok, out)
	}
	args["undo_in_minutes"], args["confirm"] = 0, "edge"
	if out, ok := call(t, s, "configure", args); !ok || len(f.recorded()) != 1 {
		t.Errorf("configure without undo = %v %s", ok, out)
	}
}

func TestBrokenConnectionSaysTheChangeMayBeThere(t *testing.T) {
	s := connect(t, Manage, &fake{broken: true}, quiet())
	if out, ok := call(t, s, "configure", map[string]any{"commands": []string{"set interfaces dummy dum0 description 'x'"}}); ok || !strings.Contains(out, "may have been made") {
		t.Errorf("configure = %v %s", ok, out)
	}
}

func TestSecretsStayOutOfLogs(t *testing.T) {
	var logs strings.Builder
	s := connect(t, Admin, &fake{}, slog.New(slog.NewTextHandler(&logs, nil)))
	call(t, s, "configure", map[string]any{"commands": []string{"set system login user x authentication plaintext-password 'hunter2'"}})
	if l := logs.String(); strings.Contains(l, "hunter2") || strings.Contains(l, key) || !strings.Contains(l, "plaintext-password") {
		t.Errorf("logs: %s", l)
	}
}

func TestHTTP(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	s := mcp.NewServer(&mcp.Implementation{Name: "x", Version: "1"}, nil)
	srv := httptest.NewServer(Handler(s, token, quiet()))
	defer srv.Close()
	for _, tt := range []struct {
		name, method, path, auth, origin string
		want                             int
	}{
		{"health needs no token", "GET", "/healthz", "", "", 200},
		{"no token", "POST", "/mcp", "", "", 401},
		{"wrong token", "POST", "/mcp", "Bearer " + token + "x", "", 401},
		{"another site", "POST", "/mcp", "Bearer " + token, "https://evil.example", 403},
		{"right token", "POST", "/mcp", "Bearer " + token, "", 200},
	} {
		body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`
		req, _ := http.NewRequestWithContext(t.Context(), tt.method, srv.URL+tt.path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if tt.auth != "" {
			req.Header.Set("Authorization", tt.auth)
		}
		if tt.origin != "" {
			req.Header.Set("Origin", tt.origin)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != tt.want {
			t.Errorf("%s: %d, want %d", tt.name, resp.StatusCode, tt.want)
		}
	}
}
