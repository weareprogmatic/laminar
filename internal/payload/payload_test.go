package payload

import (
	"bytes"
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"testing"
)

func TestMapToLambda(t *testing.T) {
	tests := []struct {
		name    string
		req     *http.Request
		wantErr bool
	}{
		{
			name: "simple GET request",
			req: &http.Request{
				Method:     "GET",
				Host:       "localhost:8080",
				URL:        mustParseURL("http://localhost:8080/test?foo=bar"),
				Header:     http.Header{"User-Agent": []string{"test"}},
				Proto:      "HTTP/1.1",
				RemoteAddr: "127.0.0.1:12345",
				Body:       io.NopCloser(bytes.NewReader([]byte{})),
			},
			wantErr: false,
		},
		{
			name: "POST with body",
			req: &http.Request{
				Method:     "POST",
				URL:        mustParseURL("http://localhost:8080/api/users"),
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Proto:      "HTTP/1.1",
				RemoteAddr: "127.0.0.1:12345",
				Body:       io.NopCloser(bytes.NewReader([]byte(`{"name":"test"}`))),
			},
			wantErr: false,
		},
		{
			name: "request with cookies",
			req: &http.Request{
				Method:     "GET",
				URL:        mustParseURL("http://localhost:8080/"),
				Header:     http.Header{"Cookie": []string{"session=abc123; token=xyz"}},
				Proto:      "HTTP/1.1",
				RemoteAddr: "192.168.1.1:54321",
				Body:       io.NopCloser(bytes.NewReader([]byte{})),
			},
			wantErr: false,
		},
		{
			name: "request with query parameters",
			req: &http.Request{
				Method:     "GET",
				URL:        mustParseURL("http://localhost:8080/search?q=test&limit=10"),
				Header:     http.Header{},
				Proto:      "HTTP/1.1",
				RemoteAddr: "127.0.0.1:12345",
				Body:       io.NopCloser(bytes.NewReader([]byte{})),
			},
			wantErr: false,
		},
		{
			name: "body size at limit",
			req: &http.Request{
				Method:     "POST",
				URL:        mustParseURL("http://localhost:8080/"),
				Header:     http.Header{},
				Proto:      "HTTP/1.1",
				RemoteAddr: "127.0.0.1:12345",
				Body:       io.NopCloser(bytes.NewReader(make([]byte, MaxBodySize))),
			},
			wantErr: false,
		},
		{
			name: "body exceeds limit",
			req: &http.Request{
				Method:     "POST",
				URL:        mustParseURL("http://localhost:8080/"),
				Header:     http.Header{},
				Proto:      "HTTP/1.1",
				RemoteAddr: "127.0.0.1:12345",
				Body:       io.NopCloser(bytes.NewReader(make([]byte, MaxBodySize+1))),
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload, err := MapToLambda(tt.req)

			if tt.wantErr {
				if err == nil {
					t.Errorf("MapToLambda() expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("MapToLambda() unexpected error = %v", err)
			}

			if payload.Version != "2.0" {
				t.Errorf("Version = %v, want 2.0", payload.Version)
			}

			if payload.RouteKey != "$default" {
				t.Errorf("RouteKey = %v, want $default", payload.RouteKey)
			}

			if payload.RequestContext.Stage != "$default" {
				t.Errorf("Stage = %v, want $default", payload.RequestContext.Stage)
			}

			if payload.RequestContext.HTTP.Method != tt.req.Method {
				t.Errorf("Method = %v, want %v", payload.RequestContext.HTTP.Method, tt.req.Method)
			}

			if payload.RawPath != tt.req.URL.Path {
				t.Errorf("RawPath = %v, want %v", payload.RawPath, tt.req.URL.Path)
			}
		})
	}
}

func TestSourceIPExtraction(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
		wantIP     string
	}{
		{
			name:       "IPv4 with port",
			remoteAddr: "192.168.1.1:12345",
			wantIP:     "192.168.1.1",
		},
		{
			name:       "localhost with port",
			remoteAddr: "127.0.0.1:8080",
			wantIP:     "127.0.0.1",
		},
		{
			name:       "IPv6 with port",
			remoteAddr: "[::1]:8080",
			wantIP:     "[::1]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &http.Request{
				Method:     "GET",
				URL:        mustParseURL("http://localhost:8080/"),
				Header:     http.Header{},
				Proto:      "HTTP/1.1",
				RemoteAddr: tt.remoteAddr,
				Body:       io.NopCloser(bytes.NewReader([]byte{})),
			}

			payload, err := MapToLambda(req)
			if err != nil {
				t.Fatalf("MapToLambda() error = %v", err)
			}

			if payload.RequestContext.HTTP.SourceIP != tt.wantIP {
				t.Errorf("SourceIP = %v, want %v", payload.RequestContext.HTTP.SourceIP, tt.wantIP)
			}
		})
	}
}

func TestDomainName(t *testing.T) {
	tests := []struct {
		name       string
		host       string
		wantDomain string
	}{
		{"host with port", "localhost:8080", "localhost:8080"},
		{"host without port", "example.local", "example.local"},
		{"empty host fallback", "", "localhost"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &http.Request{
				Method:     "GET",
				Host:       tt.host,
				URL:        mustParseURL("http://localhost:8080/"),
				Header:     http.Header{},
				Proto:      "HTTP/1.1",
				RemoteAddr: "127.0.0.1:12345",
				Body:       io.NopCloser(bytes.NewReader([]byte{})),
			}

			p, err := MapToLambda(req)
			if err != nil {
				t.Fatalf("MapToLambda() error = %v", err)
			}

			if p.RequestContext.DomainName != tt.wantDomain {
				t.Errorf("DomainName = %q, want %q", p.RequestContext.DomainName, tt.wantDomain)
			}
		})
	}
}

func mustParseURL(rawURL string) *url.URL {
	u, err := url.Parse(rawURL)
	if err != nil {
		panic(err)
	}
	return u
}

func TestMapToLambdaEncodesBinaryBody(t *testing.T) {
	// A PNG-like payload that is not valid UTF-8 must arrive base64-encoded so
	// JSON marshalling does not corrupt it.
	png := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52}

	tests := []struct {
		name        string
		contentType string
		body        []byte
		wantEncoded bool
	}{
		{"binary media type", "image/png", png, true},
		{"binary bytes with octet-stream", "application/octet-stream", png, true},
		{"valid utf-8 json", "application/json", []byte(`{"name":"test"}`), false},
		{"valid utf-8 text", "text/plain", []byte("hello"), false},
		{"invalid utf-8 json", "application/json", []byte{0xff, 0xfe}, true},
		{"empty body", "image/png", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			header := http.Header{}
			if tt.contentType != "" {
				header.Set("Content-Type", tt.contentType)
			}
			req := &http.Request{
				Method:     "POST",
				Host:       "localhost:8080",
				URL:        mustParseURL("http://localhost:8080/"),
				Header:     header,
				Proto:      "HTTP/1.1",
				RemoteAddr: "127.0.0.1:12345",
				Body:       io.NopCloser(bytes.NewReader(tt.body)),
			}

			p, err := MapToLambda(req)
			if err != nil {
				t.Fatalf("MapToLambda() error = %v", err)
			}

			if p.IsBase64Encoded != tt.wantEncoded {
				t.Fatalf("IsBase64Encoded = %v, want %v", p.IsBase64Encoded, tt.wantEncoded)
			}

			if tt.wantEncoded {
				decoded, err := base64.StdEncoding.DecodeString(p.Body)
				if err != nil {
					t.Fatalf("Body is not valid base64: %v", err)
				}
				if !bytes.Equal(decoded, tt.body) {
					t.Fatalf("decoded body = %v, want %v", decoded, tt.body)
				}
			} else if tt.body != nil && p.Body != string(tt.body) {
				t.Fatalf("Body = %q, want %q", p.Body, string(tt.body))
			}
		})
	}
}
