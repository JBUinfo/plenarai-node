package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/plenarai/cli/internal/auth"
	"github.com/plenarai/cli/internal/config"
	"github.com/plenarai/cli/internal/opaque"
	"github.com/plenarai/cli/internal/opaquechat"
	"github.com/spf13/viper"
)

func TestSavedFingerprintStaysWithItsNode(t *testing.T) {
	t.Cleanup(viper.Reset)
	viper.Reset()
	viper.Set("provider.node_id", "node-a")
	viper.Set("provider.fingerprint", "pin-a")
	for _, c := range [][4]string{
		{"", "", "node-a", "pin-a"},
		{"node-a", "", "node-a", "pin-a"},
		{"node-b", "", "node-b", ""},
		{"", "pin-x", "node-a", "pin-x"},
	} {
		if id, pin := withSavedProvider(c[0], c[1]); id != c[2] || pin != c[3] {
			t.Errorf("withSavedProvider(%q, %q) = %q, %q", c[0], c[1], id, pin)
		}
	}
}

// Repeating 'node --stake 5' must not charge again.
func TestDepositStakeChargesOnlyTheDifference(t *testing.T) {
	t.Cleanup(viper.Reset)
	viper.Reset()
	t.Setenv("PLENARAI_CONFIG_DIR", filepath.Join(t.TempDir(), "profile"))
	if err := auth.SaveTokens(&auth.TokenPair{AccessToken: "a", RefreshToken: "r"}); err != nil {
		t.Fatal(err)
	}
	stake := 0.0
	deposits := []float64{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var body struct{ Amount float64 }
			_ = json.NewDecoder(r.Body).Decode(&body)
			stake += body.Amount
			deposits = append(deposits, body.Amount)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"stake_amount": stake})
	}))
	defer server.Close()
	oldURL := config.ServerURL
	config.ServerURL = server.URL
	t.Cleanup(func() { config.ServerURL = oldURL })
	for _, target := range []float64{5, 5, 12} {
		if err := depositStake(target); err != nil {
			t.Fatal(err)
		}
	}
	if err := depositStake(13); err == nil {
		t.Error("a deposit below the server minimum was sent")
	}
	if len(deposits) != 2 || deposits[0] != 5 || deposits[1] != 7 {
		t.Fatalf("deposits = %v, want [5 7]", deposits)
	}
}

// The first fingerprint is added automatically; changed keys must be refused.
func TestAutomaticFingerprintIsPinned(t *testing.T) {
	t.Cleanup(viper.Reset)
	viper.Reset()
	t.Setenv("PLENARAI_CONFIG_DIR", filepath.Join(t.TempDir(), "profile"))
	if err := auth.SaveTokens(&auth.TokenPair{AccessToken: "a", RefreshToken: "r"}); err != nil {
		t.Fatal(err)
	}
	const id = "5a3fe87f-1b2f-4bef-abd8-942402dfc331"
	encryption, signing := make([]byte, 32), make([]byte, 32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(opaquechat.Provider{ID: id, EncryptionKey: encryption, SigningKey: signing, ModelRevision: id, Fingerprint: opaque.Fingerprint(encryption, signing), ContextWindowTokens: 4096})
	}))
	defer server.Close()
	oldURL := config.ServerURL
	config.ServerURL = server.URL
	t.Cleanup(func() { config.ServerURL = oldURL })

	if err := saveProvider(id, ""); err != nil {
		t.Fatal(err)
	}
	pin, err := resolveFingerprint(id, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, saved := savedProvider(); saved != pin || pin != opaque.Fingerprint(encryption, signing) {
		t.Fatalf("saved fingerprint = %q, want %q", saved, pin)
	}
	if _, err := opaquechat.GetProvider(id, pin); err != nil {
		t.Fatal(err)
	}
	encryption[0] = 1
	if _, err := opaquechat.GetProvider(withSavedProvider(id, "")); err == nil || !strings.Contains(err.Error(), "WARNING") {
		t.Fatalf("changed keys were accepted: %v", err)
	}
}
