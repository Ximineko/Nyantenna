package api

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ximineko/nyantenna/internal/config"
)

func TestServerHTTPSOptional(t *testing.T) {
	dir := t.TempDir()
	fixture := httptest.NewTLSServer(nil)
	cert := fixture.TLS.Certificates[0]
	roots := x509.NewCertPool()
	roots.AddCert(fixture.Certificate())
	fixture.Close()
	key, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	for name, block := range map[string]*pem.Block{
		"server.crt": {Type: "CERTIFICATE", Bytes: cert.Certificate[0]},
		"server.key": {Type: "PRIVATE KEY", Bytes: key},
	} {
		if err := os.WriteFile(filepath.Join(dir, name), pem.EncodeToMemory(block), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct{ name, cert, key, scheme string }{
		{"plain", "", "", "http"},
		{"tls", "server.crt", filepath.Join(dir, "server.key"), "https"},
		{"missing key", "server.crt", "", ""},
		{"missing cert", "", "server.key", ""},
		{"invalid key", "server.crt", "server.crt", ""},
		{"unreadable pair", "missing.crt", "server.key", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := &Server{configPath: filepath.Join(dir, "config.yaml"), cfg: config.ServerConfig{TLSCertFile: tt.cert, TLSKeyFile: tt.key}}
			addr := make(chan string, 1)
			srv := &http.Server{Addr: "127.0.0.1:0", BaseContext: func(l net.Listener) context.Context {
				addr <- l.Addr().String()
				return context.Background()
			}, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })}
			defer srv.Close()
			done := make(chan error, 1)
			go func() { done <- s.serveHTTP(srv) }()
			select {
			case err := <-done:
				if tt.scheme != "" || err == nil {
					t.Fatalf("unexpected server exit: %v", err)
				}
			case a := <-addr:
				if tt.scheme == "" {
					t.Fatal("invalid certificate configuration accepted")
				}
				tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}
				defer tr.CloseIdleConnections()
				client := http.Client{Transport: tr, Timeout: 3 * time.Second}
				r, err := client.Get(tt.scheme + "://" + a)
				if err != nil {
					t.Fatal(err)
				}
				defer r.Body.Close()
				b, err := io.ReadAll(r.Body)
				if err != nil || string(b) != "ok" || (r.TLS != nil) != (tt.scheme == "https") {
					t.Fatalf("response %q TLS=%t err=%v", b, r.TLS != nil, err)
				}
				_ = srv.Close()
				if err := <-done; !errors.Is(err, http.ErrServerClosed) {
					t.Fatalf("close: %v", err)
				}
			case <-time.After(4 * time.Second):
				t.Fatal("server did not start or fail")
			}
		})
	}
}
