package net

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/go-hclog"
	"github.com/turbot/steampipe-plugin-sdk/v6/plugin/context_key"
)

// startTLSServer starts a TLS 1.3 server that accepts only the given key
// exchange groups and returns its host:port.
func startTLSServer(t *testing.T, groups ...tls.CurveID) string {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.TLS = &tls.Config{CurvePreferences: groups}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "https://")
}

func testContext() context.Context {
	return context.WithValue(context.Background(), context_key.Logger, hclog.NewNullLogger())
}

func TestKeyExchangeGroup_DefaultNegotiatesHybridPostQuantum(t *testing.T) {
	addr := startTLSServer(t, tls.X25519MLKEM768, tls.X25519)
	row := getTLSConnectionRowData(testContext(), addr, "TLS v1.3", "TLS_AES_128_GCM_SHA256", "")
	if !row.HandshakeCompleted {
		t.Fatalf("handshake failed: %s", row.Error)
	}
	if row.KeyExchangeGroup != "X25519MLKEM768" {
		t.Fatalf("key_exchange_group = %q, want X25519MLKEM768", row.KeyExchangeGroup)
	}
}

func TestKeyExchangeGroup_ClassicalOnlyServer(t *testing.T) {
	addr := startTLSServer(t, tls.X25519)
	row := getTLSConnectionRowData(testContext(), addr, "TLS v1.3", "TLS_AES_128_GCM_SHA256", "")
	if !row.HandshakeCompleted {
		t.Fatalf("handshake failed: %s", row.Error)
	}
	if row.KeyExchangeGroup != "X25519" {
		t.Fatalf("key_exchange_group = %q, want X25519", row.KeyExchangeGroup)
	}
}

func TestKeyExchangeGroup_QualRestrictsOfferedGroup(t *testing.T) {
	addr := startTLSServer(t, tls.X25519MLKEM768, tls.X25519, tls.CurveP256)
	row := getTLSConnectionRowData(testContext(), addr, "TLS v1.3", "TLS_AES_128_GCM_SHA256", "CurveP256")
	if !row.HandshakeCompleted {
		t.Fatalf("handshake failed: %s", row.Error)
	}
	if row.KeyExchangeGroup != "CurveP256" {
		t.Fatalf("key_exchange_group = %q, want CurveP256", row.KeyExchangeGroup)
	}
}

func TestKeyExchangeGroup_QualFailsWhenServerLacksGroup(t *testing.T) {
	addr := startTLSServer(t, tls.X25519)
	row := getTLSConnectionRowData(testContext(), addr, "TLS v1.3", "TLS_AES_128_GCM_SHA256", "X25519MLKEM768")
	if row.HandshakeCompleted || row.Error == "" {
		t.Fatalf("handshake should fail when the server lacks X25519MLKEM768, got completed=%v error=%q", row.HandshakeCompleted, row.Error)
	}
	// The row keeps the requested group so a where clause on it still matches
	if row.KeyExchangeGroup != "X25519MLKEM768" {
		t.Fatalf("key_exchange_group = %q, want X25519MLKEM768", row.KeyExchangeGroup)
	}
}

func TestKeyExchangeGroup_InvalidName(t *testing.T) {
	row := getTLSConnectionRowData(testContext(), "127.0.0.1:1", "TLS v1.3", "TLS_AES_128_GCM_SHA256", "P-999")
	if !strings.Contains(row.Error, "not a valid key exchange group") {
		t.Fatalf("error = %q, want an invalid group error", row.Error)
	}
}
