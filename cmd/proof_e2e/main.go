// Command proof_e2e is a live end-to-end tester for bobtorrent's core value prop:
// "get paid to seed / download." It generates an Ed25519 identity, signs a
// proof-of-play message exactly as the /submit-proof handler re-derives it
// ("submit-proof:<address>:<score>"), submits it to a running supernode, and
// prints the reward/payout result. This proves the whole signed-proof -> threshold
// -> payout -> mint chain works against a live node, not just in unit tests.
//
// Usage (against a running supernode, e.g. start.bat):
//
//	go run ./cmd/proof_e2e -url http://localhost:8002 -score 1500
//
// It is non-destructive by design: the mint it triggers is the intended
// proof-of-play reward, already bounded by the per-proof cap in handleSubmitProof.
// Score must be >= 1000 to clear the reward threshold; the payout is score/100
// (capped). A score below 1000 is rejected, which is also useful to observe.
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/mr-tron/base58/base58"
)

func main() {
	url := flag.String("url", "http://localhost:8002", "supernode base URL")
	score := flag.Float64("score", 1500, "proof score (>= 1000 clears the reward threshold)")
	flag.Parse()

	// 1. Fresh Ed25519 identity. The reward address IS the base58 public key, so a
	// payout lands on a key the caller controls; the handler enforces that
	// proof.publicKey matches publicValues.address (no paying a stranger's address).
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		fmt.Println("keygen:", err)
		os.Exit(1)
	}
	pubB58 := base58.Encode(pub)

	// 2. Sign the canonical message the handler recomputes byte-for-byte.
	msg := "submit-proof:" + pubB58 + ":" + strconv.FormatFloat(*score, 'f', -1, 64)
	sigB58 := base58.Encode(ed25519.Sign(priv, []byte(msg)))

	// 3. Submit the signed proof.
	body, _ := json.Marshal(map[string]interface{}{
		"proof": map[string]interface{}{
			"publicValues": map[string]interface{}{"score": *score, "address": pubB58},
			"publicKey":    pubB58,
			"signature":    sigB58,
		},
	})
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Post(*url+"/submit-proof", "application/json", bytes.NewReader(body))
	if err != nil {
		fmt.Println("submit:", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)

	// 4. Report.
	fmt.Printf("signed proof: address=%s score=%g\n", pubB58, *score)
	fmt.Printf("POST %s/submit-proof -> HTTP %d\n%s\n", *url, resp.StatusCode, out)
	if resp.StatusCode == http.StatusOK && bytes.Contains(out, []byte(`"success":true`)) {
		fmt.Println("OK: proof accepted and reward minted (core get-paid flow works end-to-end).")
	} else {
		fmt.Println("NOTE: non-200 or failure body — expected when score < 1000 (reward threshold).")
	}
}
