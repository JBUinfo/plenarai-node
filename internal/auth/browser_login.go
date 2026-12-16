package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/plenarai/cli/internal/config"
)

var ErrLoginExpired = errors.New("the login code expired before it was approved. Start the login again")

// BrowserLogin is a login waiting for approval in the browser. The device code
// stays in this process; only the short user code is shown.
type BrowserLogin struct {
	URL        string
	UserCode   string
	deviceCode string
	interval   time.Duration
	expires    time.Time
}

var loginClient = &http.Client{Timeout: 20 * time.Second}

func StartBrowserLogin(ctx context.Context) (*BrowserLogin, error) {
	var out struct {
		DeviceCode string `json:"device_code"`
		UserCode   string `json:"user_code"`
		ExpiresIn  int    `json:"expires_in"`
		Interval   int    `json:"interval"`
	}
	status, err := postLogin(ctx, "/v0/auth/device", struct{}{}, &out)
	if err != nil {
		return nil, fmt.Errorf("could not reach %s. Check your internet connection: %w", config.ServerURL, err)
	}
	if status == http.StatusTooManyRequests {
		return nil, fmt.Errorf("too many login attempts; wait 10 minutes and try again")
	}
	if status != http.StatusOK || out.DeviceCode == "" || out.UserCode == "" || out.ExpiresIn < 1 {
		return nil, fmt.Errorf("the server could not start the login (status %d). Try again in a minute", status)
	}
	return &BrowserLogin{
		URL:        strings.TrimRight(config.ServerURL, "/") + "/connect?code=" + url.QueryEscape(out.UserCode),
		UserCode:   out.UserCode,
		deviceCode: out.DeviceCode,
		interval:   time.Duration(max(out.Interval, 1)) * time.Second,
		expires:    time.Now().Add(time.Duration(out.ExpiresIn) * time.Second),
	}, nil
}

// Wait polls until the login is approved, expires or ctx ends, then saves the
// session. Temporary server or network failures do not end it.
func (b *BrowserLogin) Wait(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(b.interval):
		}
		if time.Now().After(b.expires) {
			return ErrLoginExpired
		}
		var tokens TokenPair
		status, err := postLogin(ctx, "/v0/auth/device/token", map[string]string{"device_code": b.deviceCode}, &tokens)
		switch {
		case err != nil:
			continue
		case status == http.StatusOK && tokens.AccessToken != "" && tokens.RefreshToken != "":
			return SaveTokens(&tokens)
		case status == http.StatusBadRequest:
			return ErrLoginExpired
		}
	}
}

func postLogin(ctx context.Context, path string, body, out any) (int, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, config.ServerURL+path, bytes.NewReader(raw))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := loginClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(out); err != nil {
			return 0, err
		}
	}
	return resp.StatusCode, nil
}

// OpenBrowser opens a page of the PlenarAI website. Callers also print the
// address, because there may be no browser on this machine.
func OpenBrowser(address string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", address)
	case "darwin":
		cmd = exec.Command("open", address)
	default:
		cmd = exec.Command("xdg-open", address)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
