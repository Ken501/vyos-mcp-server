package vyos

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestParseCommand(t *testing.T) {
	for line, want := range map[string]Command{
		`set interfaces ethernet eth1 description 'My LAN'`: {Op: "set", Path: []string{"interfaces", "ethernet", "eth1", "description", "My LAN"}},
		`delete  nat`:                       {Op: "delete", Path: []string{"nat"}},
		`comment firewall ipv4 "keep this"`: {Op: "comment", Path: []string{"firewall", "ipv4"}, Value: "keep this"},
	} {
		if got, err := ParseCommand(line); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %+v, %v; want %+v", line, got, err, want)
		}
	}
	for _, line := range []string{
		"", "set", "commit", "run show version", "comment nat", "set system host-name 'a", "set a\nset b",
		"set 'system login' user x", "set system '' x",
	} {
		if got, err := ParseCommand(line); err == nil {
			t.Errorf("%q was accepted as %+v", line, got)
		}
	}
}

func TestProtected(t *testing.T) {
	for path, want := range map[string]string{
		"system login user x":                       "system login",
		"system":                                    "system config-management", // it contains protected parts
		"system host-name x":                        "",
		"service https api":                         "service https",
		"service dhcp-server":                       "",
		"interfaces ethernet eth0":                  "",
		"interfaces openvpn vtun0 openvpn-option x": "openvpn-option",
		"pki certificate x":                         "pki",
	} {
		if got := Protected(strings.Fields(path)); got != want {
			t.Errorf("Protected(%s) = %q, want %q", path, got, want)
		}
	}
}

func TestRedact(t *testing.T) {
	for _, s := range []string{
		`set interfaces wireguard wg0 private-key 'HIDE'`,
		`set interfaces wireguard wg0 peer a preshared-key HIDE`,
		`set system login user x authentication plaintext-password "HIDE"`,
		`set vpn ipsec authentication psk a secret 'HIDE ME'`,
		`set service snmp community HIDE authorization 'ro'`,
		`    private-key "HIDE"`,
		`    community HIDE {`,
		`  Private key: HIDE`,
		"-----BEGIN PRIVATE KEY-----\nHIDE\n-----END PRIVATE KEY-----",
		"-----BEGIN EC PRIVATE KEY-----\nHIDE",
	} {
		if got := Redact(s); strings.Contains(got, "HIDE") || !strings.Contains(got, redacted) {
			t.Errorf("Redact(%q) = %q", s, got)
		}
	}
	for _, s := range []string{
		`set interfaces wireguard wg0 peer a public-key 'KEEP='`,
		`set interfaces ethernet eth0 description 'KEEP'`,
		`set policy community-list 100 rule 1 regex 'KEEP'`,
		`eth0   192.0.2.1/24   u/u   KEEP`,
	} {
		if got := Redact(s); got != s {
			t.Errorf("Redact(%q) = %q, want it unchanged", s, got)
		}
	}
}

func TestRedactTree(t *testing.T) {
	got := RedactTree([]string{"service"}, map[string]any{
		"snmp": map[string]any{"community": map[string]any{"HIDE": map[string]any{"authorization": "ro"}}},
		"x":    map[string]any{"password": "HIDE", "list": []any{"keep"}},
	})
	want := map[string]any{
		"snmp": map[string]any{"community": map[string]any{redacted: map[string]any{"authorization": "ro"}}},
		"x":    map[string]any{"password": redacted, "list": []any{"keep"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func router(t *testing.T, h http.HandlerFunc) (srv *httptest.Server, fingerprint string) {
	t.Helper()
	srv = httptest.NewUnstartedServer(h)
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.StartTLS()
	t.Cleanup(srv.Close)
	sum := sha256.Sum256(srv.Certificate().Raw)
	return srv, hex.EncodeToString(sum[:])
}

func TestCertificateFingerprint(t *testing.T) {
	calls := 0
	srv, fingerprint := router(t, func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_, _ = io.WriteString(w, `{"success":true,"data":"ok"}`)
	})
	for _, tt := range []struct {
		name, fingerprint string
		ok                bool
	}{
		{"right", fingerprint, true},
		{"wrong", strings.Repeat("ab", 32), false},
		{"none, and an unknown CA", "", false},
	} {
		c, err := NewClient(Config{URL: srv.URL, Key: "k", CertSHA256: tt.fingerprint})
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Do(t.Context(), "show", nil, nil); (err == nil) != tt.ok {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
	if calls != 1 {
		t.Errorf("the key went out %d times, want 1", calls)
	}
}

func TestReadOnlyClientSendsOnlyReads(t *testing.T) {
	srv, fingerprint := router(t, func(_ http.ResponseWriter, r *http.Request) { t.Errorf("sent %s", r.URL) })
	c, err := NewClient(Config{URL: srv.URL, Key: "k", CertSHA256: fingerprint, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []string{"configure", "config-file", "reset", "generate", "reboot", "image", "ping"} {
		if err := c.Do(t.Context(), e, nil, nil); !errors.Is(err, ErrReadOnly) {
			t.Errorf("%s: %v", e, err)
		}
	}
}

func TestErrors(t *testing.T) {
	status, body := 0, ""
	srv, fingerprint := router(t, func(w http.ResponseWriter, _ *http.Request) {
		if status == 302 {
			w.Header().Set("Location", "https://192.0.2.1/")
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	})
	c, err := NewClient(Config{URL: srv.URL, Key: "the-key", CertSHA256: fingerprint})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		status     int
		body, want string
	}{
		{401, `{"success":false,"error":"no"}`, "VYOS_API_KEY"},
		{403, "", "allow-client"},
		{400, `{"success":false,"error":"bad the-key"}`, "bad [redacted]"},
		{200, `{"success":false,"error":"commit failed"}`, "commit failed"},
		{200, "<html>", "not JSON"},
		{302, "", "302"}, // never follow it: the key would go along
	} {
		status, body = tt.status, tt.body
		if err := c.Do(t.Context(), "show", nil, nil); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%d %s: %v, want %q", tt.status, tt.body, err, tt.want)
		}
	}
}

func TestBadConfig(t *testing.T) {
	for _, c := range []Config{
		{}, {URL: "http://192.0.2.1", Key: "k"}, {URL: "https://192.0.2.1"},
		{URL: "https://192.0.2.1", Key: "k", CertSHA256: "abc"},
		{URL: "https://192.0.2.1", Key: "k", CertSHA256: strings.Repeat("ab", 32), InsecureSkipVerify: true},
		{URL: "https://192.0.2.1", Key: "k", CAFile: "missing"},
	} {
		if _, err := NewClient(c); err == nil {
			t.Errorf("%+v was accepted", c)
		}
	}
}
