// Package vyos is a small client for the HTTP API of a VyOS router.
package vyos

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

// maxResponse is the largest API response the client reads.
const maxResponse = 32 << 20

// ErrReadOnly is returned for anything but reads on a read-only client.
var ErrReadOnly = errors.New("the server is read-only")

// Config holds what the client needs to reach the router's API.
type Config struct {
	// URL of the API, for example https://vyos.example.com. A path is ignored.
	URL string
	// Key is the API key.
	Key string
	// CAFile is a PEM file of CAs to trust besides the system ones.
	CAFile string
	// CertSHA256 is the SHA-256 fingerprint of the router's certificate. With it, only that
	// certificate is accepted, whoever signed it.
	CertSHA256 string
	// InsecureSkipVerify turns off TLS certificate verification.
	InsecureSkipVerify bool
	// ReadOnly makes the client refuse everything but reads.
	ReadOnly bool
	// Timeout of each request. Zero means two minutes: a commit can take a while.
	Timeout time.Duration
}

// Client calls the router's API.
type Client struct {
	base     string
	key      string
	readOnly bool
	http     *http.Client
	long     *http.Client
}

// NewClient checks cfg and returns a client.
func NewClient(cfg Config) (*Client, error) {
	if cfg.URL == "" {
		return nil, errors.New("the router's URL is required: set VYOS_URL")
	}
	u, err := url.Parse(cfg.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, errors.New("VYOS_URL must look like https://vyos.example.com")
	}
	if cfg.Key == "" {
		return nil, errors.New("the API key is required: set VYOS_API_KEY or VYOS_API_KEY_FILE")
	}
	tlsConfig, err := tlsFor(cfg)
	if err != nil {
		return nil, err
	}
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 2 * time.Minute
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = tlsConfig
	// The key is in every request, so never follow it anywhere else.
	stay := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{
		base: u.Scheme + "://" + u.Host, key: cfg.Key, readOnly: cfg.ReadOnly,
		http: &http.Client{Transport: transport, Timeout: timeout, CheckRedirect: stay},
		long: &http.Client{Transport: transport, Timeout: 30 * time.Minute, CheckRedirect: stay},
	}, nil
}

func tlsFor(cfg Config) (*tls.Config, error) {
	c := &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: cfg.InsecureSkipVerify} //nolint:gosec // opt-in, documented
	if cfg.CertSHA256 != "" {
		if cfg.CAFile != "" || cfg.InsecureSkipVerify {
			return nil, errors.New("use only one of VYOS_CERT_SHA256, VYOS_CA_FILE and VYOS_INSECURE_SKIP_VERIFY")
		}
		want, err := hex.DecodeString(strings.ReplaceAll(cfg.CertSHA256, ":", ""))
		if err != nil || len(want) != sha256.Size {
			return nil, errors.New("VYOS_CERT_SHA256 must be a SHA-256 fingerprint: 64 hexadecimal digits, with or without colons")
		}
		c.InsecureSkipVerify = true //nolint:gosec // VerifyConnection checks the certificate itself instead
		c.VerifyConnection = func(s tls.ConnectionState) error {
			if got := sha256.Sum256(s.PeerCertificates[0].Raw); !bytes.Equal(got[:], want) {
				return fmt.Errorf("the router's certificate has the fingerprint %s, not the one in VYOS_CERT_SHA256", hex.EncodeToString(got[:]))
			}
			return nil
		}
		return c, nil
	}
	if cfg.CAFile != "" {
		pem, err := os.ReadFile(cfg.CAFile)
		if err != nil {
			return nil, fmt.Errorf("read the CA file: %w", err)
		}
		pool, err := x509.SystemCertPool()
		if err != nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("no certificates found in %s", cfg.CAFile)
		}
		c.RootCAs = pool
	}
	return c, nil
}

// APIError is an error the router answered with.
type APIError struct {
	Endpoint   string
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	msg := e.Message
	switch e.StatusCode {
	case http.StatusUnauthorized:
		msg += " (check VYOS_API_KEY)"
	case http.StatusForbidden:
		msg += " (this computer's address may be missing from `service https allow-client`)"
	case http.StatusNotFound:
		msg += " (the REST API may be off, or this VyOS version doesn't have the call)"
	}
	return fmt.Sprintf("VyOS answered %d to /%s: %s", e.StatusCode, e.Endpoint, strings.TrimSpace(msg))
}

// reads are the endpoints that change nothing.
var reads = []string{"retrieve", "show"}

// Request is the body of a call; Do adds the key.
type Request map[string]any

// Do calls an endpoint and decodes the answer's data into out, which may be nil.
func (c *Client) Do(ctx context.Context, endpoint string, body Request, out any) error {
	return c.do(ctx, c.http, endpoint, body, out)
}

// DoLong is Do for calls that download or install something.
func (c *Client) DoLong(ctx context.Context, endpoint string, body Request, out any) error {
	return c.do(ctx, c.long, endpoint, body, out)
}

func (c *Client) do(ctx context.Context, client *http.Client, endpoint string, body Request, out any) error {
	if c.readOnly && !slices.Contains(reads, endpoint) {
		return ErrReadOnly
	}
	with := Request{"key": c.key}
	for k, v := range body {
		with[k] = v
	}
	raw, err := json.Marshal(with)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/"+endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return c.send(client, req, endpoint, out)
}

// Info is what the router says about itself. Older versions don't have the call.
type Info struct {
	Version  string `json:"version"`
	Hostname string `json:"hostname"`
	Banner   string `json:"banner"`
}

// Info reads the router's version and host name.
func (c *Client) Info(ctx context.Context) (Info, error) {
	var out Info
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/info", nil)
	if err != nil {
		return out, err
	}
	return out, c.send(c.http, req, "info", &out)
}

func (c *Client) send(client *http.Client, req *http.Request, endpoint string, out any) error {
	resp, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("reach the router: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return fmt.Errorf("read the answer to /%s: %w", endpoint, err)
	}
	if len(raw) > maxResponse {
		return fmt.Errorf("the answer to /%s is larger than %d MiB", endpoint, maxResponse>>20)
	}
	var envelope struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
		Error   any             `json:"error"`
	}
	decodeErr := json.Unmarshal(raw, &envelope)
	if resp.StatusCode < 200 || resp.StatusCode > 299 || (decodeErr == nil && !envelope.Success) {
		e := &APIError{Endpoint: endpoint, StatusCode: resp.StatusCode, Message: http.StatusText(resp.StatusCode)}
		if decodeErr == nil && envelope.Error != nil {
			e.Message = strings.ReplaceAll(fmt.Sprint(envelope.Error), c.key, "[redacted]")
		}
		return e
	}
	if decodeErr != nil {
		return fmt.Errorf("the answer to /%s is not JSON: is VYOS_URL the router?", endpoint)
	}
	if out == nil || len(envelope.Data) == 0 || string(envelope.Data) == "null" {
		return nil
	}
	if err := json.Unmarshal(envelope.Data, out); err != nil {
		return fmt.Errorf("decode the answer to /%s: %w", endpoint, err)
	}
	return nil
}
