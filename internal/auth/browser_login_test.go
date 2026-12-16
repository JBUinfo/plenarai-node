package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/plenarai/cli/internal/config"
	"github.com/spf13/viper"
)

func TestBrowserLoginWaitsForApproval(t *testing.T) {
	t.Cleanup(viper.Reset)
	viper.Reset()
	t.Setenv("PLENARAI_CONFIG_DIR", filepath.Join(t.TempDir(), "profile"))
	polls, expired := 0, false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v0/auth/device" {
			_ = json.NewEncoder(w).Encode(map[string]any{"device_code": "secret", "user_code": "BCDF-GHJK", "expires_in": 60, "interval": 1})
			return
		}
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		polls++
		switch {
		case expired || body["device_code"] != "secret":
			w.WriteHeader(http.StatusBadRequest)
		case polls == 1:
			w.WriteHeader(http.StatusBadGateway) // a restart must not end the login
		case polls == 2:
			w.WriteHeader(http.StatusAccepted)
		default:
			_ = json.NewEncoder(w).Encode(TokenPair{AccessToken: "access", RefreshToken: "refresh"})
		}
	}))
	defer server.Close()
	oldURL := config.ServerURL
	config.ServerURL = server.URL
	t.Cleanup(func() { config.ServerURL = oldURL })

	login, err := StartBrowserLogin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if login.URL != server.URL+"/connect?code=BCDF-GHJK" {
		t.Fatalf("URL = %q", login.URL)
	}
	login.interval = time.Millisecond
	if err := login.Wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	if tokens, err := LoadTokens(); err != nil || tokens.RefreshToken != "refresh" || polls != 3 {
		t.Fatalf("tokens=%+v err=%v polls=%d", tokens, err, polls)
	}
	expired = true
	if err := login.Wait(context.Background()); !errors.Is(err, ErrLoginExpired) {
		t.Fatalf("expired login error = %v", err)
	}
}
