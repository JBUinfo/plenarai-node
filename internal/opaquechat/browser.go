package opaquechat

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"encoding/base64"

	"github.com/plenarai/cli/internal/config"
	"github.com/plenarai/cli/internal/conversationer"
	"github.com/plenarai/cli/internal/opaque"
)

// browserChat is what the web needs to open a conversation. Its encrypted
// history is already on the server.
type browserChat struct {
	ID          string `json:"id"`
	Master      []byte `json:"master"`
	SigningSeed []byte `json:"signing_seed"`
	Title       string `json:"title,omitempty"`
}

// BrowserTransfer reports what a prepared transfer contains.
type BrowserTransfer struct {
	URL   string
	Chats int
	// Busy chats have an unfinished message and were left out.
	Busy int
	// WithRequirements counts chats whose /constraint texts stay in the CLI.
	WithRequirements int
}

// PrepareBrowserTransfer uploads the account's conversation keys, encrypted
// with a fresh key that only the returned URL contains. It goes after '#', the
// part of an address that browsers do not send to the server.
func PrepareBrowserTransfer(owner string) (BrowserTransfer, error) {
	var out BrowserTransfer
	v, err := OpenVault()
	if err != nil {
		return out, err
	}
	defer v.Close()
	entries := []*Entry{}
	for _, e := range v.Entries {
		if e.account() != owner || !e.CreationConfirmed {
			continue
		}
		if e.Pending != nil {
			out.Busy++
			continue
		}
		if len(e.Settings) > 0 {
			out.WithRequirements++
		}
		entries = append(entries, e)
	}
	out.Chats = len(entries)
	if len(entries) == 0 {
		return out, nil
	}
	key, sealed, err := SealBrowserTransfer(owner, entries)
	if err != nil {
		return out, err
	}
	defer opaque.Zero(key)
	var started struct {
		ID string `json:"id"`
	}
	if err := conversationer.Request("POST", "/v0/users/me/chat-transfers", map[string][]byte{"ciphertext": sealed}, nil, &started, http.StatusCreated); err != nil {
		var apiErr *conversationer.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusTooManyRequests {
			return out, fmt.Errorf("too many transfers; wait 10 minutes and try again")
		}
		return out, fmt.Errorf("the chats could not be prepared for the browser: %w", err)
	}
	out.URL = strings.TrimRight(config.ServerURL, "/") + "/import#" + url.PathEscape(started.ID) + "." + base64.RawURLEncoding.EncodeToString(key)
	return out, nil
}

// SealBrowserTransfer encrypts the keys of the given conversations with a new key.
func SealBrowserTransfer(owner string, entries []*Entry) (key, sealed []byte, err error) {
	chats := []browserChat{}
	for _, e := range entries {
		chats = append(chats, browserChat{ID: e.Create.ConversationID, Master: e.Master, SigningSeed: e.SigningSeed, Title: e.Title})
	}
	plain, err := json.Marshal(chats)
	if err != nil {
		return nil, nil, err
	}
	defer opaque.Zero(plain)
	if key, err = opaque.RandomKey(); err != nil {
		return nil, nil, err
	}
	sealed, err = opaque.SealRecord(key, "chat-transfer", []byte("plenarai-chat-transfer-v1:"+owner), plain)
	return key, sealed, err
}
