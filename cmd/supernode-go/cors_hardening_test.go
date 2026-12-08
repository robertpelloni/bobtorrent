package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Regression tests for the withCORS hardening (v11.60.87). The old middleware sent
// `Access-Control-Allow-Origin: *`, letting any website drive the state-mutating
// endpoints (submit-proof, publish-manifest, burn, ...) from a victim's browser.
// Now only loopback / same-host / explicitly-listed origins are trusted, and
// cross-origin mutations are rejected server-side.

func corsHandler() http.HandlerFunc {
	return withCORS(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
}

func TestWithCORSRejectsCrossOriginMutation(t *testing.T) {
	t.Setenv("BOBTORRENT_CORS_ORIGINS", "")
	req := httptest.NewRequest(http.MethodPost, "/submit-proof", nil)
	req.Header.Set("Origin", "https://evil.com")
	rec := httptest.NewRecorder()
	corsHandler()(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin POST must be rejected 403, got %d", rec.Code)
	}
}

func TestWithCORSAllowsLoopbackMutation(t *testing.T) {
	t.Setenv("BOBTORRENT_CORS_ORIGINS", "")
	req := httptest.NewRequest(http.MethodPost, "/submit-proof", nil)
	req.Header.Set("Origin", "http://localhost:8002")
	rec := httptest.NewRecorder()
	corsHandler()(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("loopback POST must be allowed, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:8002" {
		t.Fatalf("expected echoed trusted origin, got %q", got)
	}
}

func TestWithCORSAllowsNonBrowserClient(t *testing.T) {
	t.Setenv("BOBTORRENT_CORS_ORIGINS", "")
	req := httptest.NewRequest(http.MethodPost, "/submit-proof", nil) // no Origin = curl/Go
	rec := httptest.NewRecorder()
	corsHandler()(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("no-Origin (curl/Go) POST must be allowed, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("non-browser request should get no ACAO header, got %q", got)
	}
}

func TestWithCORSUntrustedGetGetsNoACAO(t *testing.T) {
	t.Setenv("BOBTORRENT_CORS_ORIGINS", "")
	req := httptest.NewRequest(http.MethodGet, "/status", nil)
	req.Header.Set("Origin", "https://evil.com")
	rec := httptest.NewRecorder()
	corsHandler()(rec, req)
	// A cross-origin GET is still served (server-side), but the untrusted origin
	// must not receive the ACAO header, so the browser blocks the read.
	if rec.Code != http.StatusOK {
		t.Fatalf("cross-origin GET should be served, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("untrusted origin must not receive ACAO, got %q", got)
	}
}

func TestWithCORSHonorsEnvAllowlist(t *testing.T) {
	t.Setenv("BOBTORRENT_CORS_ORIGINS", "https://app.example.com")
	req := httptest.NewRequest(http.MethodPost, "/submit-proof", nil)
	req.Header.Set("Origin", "https://app.example.com")
	rec := httptest.NewRecorder()
	corsHandler()(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("allow-listed origin POST must be allowed, got %d", rec.Code)
	}
}
