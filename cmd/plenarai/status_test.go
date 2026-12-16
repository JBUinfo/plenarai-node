package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/plenarai/cli/internal/auth"
	"github.com/plenarai/cli/internal/config"
	"github.com/spf13/viper"
)

// An expired access token must be refreshed without losing the setup settings.
func TestStatusRefreshesSessionAndFindsLlamaModel(t *testing.T) {
	t.Cleanup(viper.Reset)
	viper.Reset()
	dir := filepath.Join(t.TempDir(), "profile")
	t.Setenv("PLENARAI_CONFIG_DIR", dir)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v0/auth/refresh" {
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "fresh", "refresh_token": "next"})
			return
		}
		if r.Header.Get("Authorization") != "Bearer fresh" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"email": "node@example.com"})
	}))
	defer server.Close()
	oldURL := config.ServerURL
	config.ServerURL = server.URL
	t.Cleanup(func() { config.ServerURL = oldURL })

	model := filepath.Join(t.TempDir(), "model.gguf")
	if err := os.WriteFile(model, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	viper.Set("llama.model_path", model)
	viper.Set("ollama.model", "")
	if err := auth.SaveTokens(&auth.TokenPair{AccessToken: "expired", RefreshToken: "current"}); err != nil {
		t.Fatal(err)
	}
	viper.Reset() // status runs in a new process

	var me struct {
		Email string `json:"email"`
	}
	if err := apiGet("/v0/users/me", &me); err != nil || me.Email != "node@example.com" {
		t.Fatalf("me=%+v err=%v", me, err)
	}
	viper.Reset()
	auth.LoadConfig()
	if got := configuredModel(); got != "model.gguf" {
		t.Fatalf("configuredModel() = %q", got)
	}
	if got := viper.GetString("refresh_token"); got != "next" {
		t.Fatalf("rotated refresh token not saved: %q", got)
	}

	// When the session cannot be renewed, the user is told to log in.
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	if err := depositStake(5); !errors.Is(err, auth.ErrSessionExpired) {
		t.Fatalf("depositStake error = %v", err)
	}
}
