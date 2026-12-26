package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunRefusesBadSettings(t *testing.T) {
	good := map[string]string{
		"VYOS_URL": "https://vyos.example.com", "VYOS_API_KEY": "x",
	}
	for _, tt := range []struct {
		name string
		args []string
		env  map[string]string
		want string
	}{
		{"no URL", nil, map[string]string{"VYOS_URL": ""}, "VYOS_URL"},
		{"URL without TLS", nil, map[string]string{"VYOS_URL": "http://vyos.example.com"}, "https://"},
		{"no key", nil, map[string]string{"VYOS_API_KEY": ""}, "VYOS_API_KEY"},
		{"key twice", nil, map[string]string{"VYOS_API_KEY_FILE": "x"}, "not both"},
		{"bad fingerprint", nil, map[string]string{"VYOS_CERT_SHA256": "abc"}, "fingerprint"},
		{"unknown mode", []string{"--mode", "root"}, nil, "unknown mode"},
		{"unknown transport", []string{"--transport", "sse"}, nil, "unknown transport"},
		{"network without a token", []string{"--transport", "http", "--listen", "0.0.0.0:0"}, nil, "needs an access token"},
		{"every address without a token", []string{"--transport", "http", "--listen", ":0"}, nil, "needs an access token"},
		{"short token", []string{"--transport", "http"}, map[string]string{"VYOS_MCP_TOKEN": "short"}, "at least 32"},
		{"certificate without a key", []string{"--transport", "http", "--tls-cert", "x"}, nil, "go together"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			getenv := func(k string) string {
				if v, ok := tt.env[k]; ok {
					return v
				}
				return good[k]
			}
			err := run(t.Context(), tt.args, getenv, io.Discard)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got %v, want an error with %q", err, tt.want)
			}
		})
	}
}

func TestSecretFromFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(file, []byte("abc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := secretFrom(func(k string) string { return map[string]string{"X_FILE": file}[k] }, "X")
	if err != nil || got != "abc" {
		t.Errorf("got %q, %v", got, err)
	}
}
