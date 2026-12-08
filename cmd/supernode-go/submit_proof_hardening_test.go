package main

import (
	"crypto/ed25519"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/mr-tron/base58/base58"
)

// Regression tests for the /submit-proof signed-proof hardening (v11.60.86).
//
// Before the fix, zkVerified was merely `score >= 1000` evaluated on the
// client-supplied score, so a fabricated {"proof":{"publicValues":{"score":
// 999999999,...}}} minted arbitrary balance (score/100) while the response
// falsely claimed zkVerified:true. These tests pin the exploit closed and prove
// the Ed25519 gate both rejects bad proofs and accepts a genuine signature.

// signProof builds an ed25519 signature over the canonical signed message
// "submit-proof:<address>:<score>" exactly as the handler recomputes it.
func signProof(t *testing.T, address string, score float64) (pubBase58, sigBase58 string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	pubBase58 = base58.Encode(pub)
	if address == "" {
		address = pubBase58
	}
	msg := "submit-proof:" + address + ":" + strconv.FormatFloat(score, 'f', -1, 64)
	sigBase58 = base58.Encode(ed25519.Sign(priv, []byte(msg)))
	return pubBase58, sigBase58
}

func submitProof(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/submit-proof", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handleSubmitProof(rec, req)
	return rec
}

func TestSubmitProofRejectsUnsignedFabricatedScore(t *testing.T) {
	t.Setenv("BOBTORRENT_REQUIRE_PROOF_SIGNATURE", "1")
	rec := submitProof(t, `{"proof":{"publicValues":{"score":999999999,"address":"Attacker"}}}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unsigned fabricated proof must be rejected 401, got %d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"zkVerified":true`) {
		t.Fatalf("must not claim zkVerified for an unauthenticated proof: %s", rec.Body.String())
	}
}

func TestSubmitProofRejectsInvalidSignature(t *testing.T) {
	t.Setenv("BOBTORRENT_REQUIRE_PROOF_SIGNATURE", "1")
	rec := submitProof(t, `{"proof":{"publicValues":{"score":2000,"address":"Addr"},"signature":"notavalidsig","publicKey":"Addr"}}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("invalid signature must be rejected 401, got %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "invalid proof signature") {
		t.Fatalf("expected invalid-proof-signature error, got %s", rec.Body.String())
	}
}

func TestSubmitProofRejectsPublicKeyMismatch(t *testing.T) {
	t.Setenv("BOBTORRENT_REQUIRE_PROOF_SIGNATURE", "1")
	rec := submitProof(t, `{"proof":{"publicValues":{"score":2000,"address":"AddrA"},"signature":"x","publicKey":"AddrB"}}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("publicKey/address mismatch must be rejected 400, got %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "must match") {
		t.Fatalf("expected publickey-mismatch error, got %s", rec.Body.String())
	}
}

// TestSubmitProofAcceptsGenuineSignature proves a real Ed25519 signature clears
// the auth gate. score is kept below 1000 so the handler stops at the score gate
// (400) without minting; reaching that gate (and not a 401) shows verification
// succeeded.
func TestSubmitProofAcceptsGenuineSignature(t *testing.T) {
	t.Setenv("BOBTORRENT_REQUIRE_PROOF_SIGNATURE", "1")
	pub, sig := signProof(t, "", 500)
	body := `{"proof":{"publicValues":{"score":500,"address":"` + pub + `"},"signature":"` + sig + `","publicKey":"` + pub + `"}}`
	rec := submitProof(t, body)
	if rec.Code == http.StatusUnauthorized {
		t.Fatalf("genuine signature was rejected at the auth gate: %d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 at the score gate (score<1000), got %d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "invalid proof signature") {
		t.Fatalf("genuine signature must not report invalid-proof-signature: %s", rec.Body.String())
	}
}
