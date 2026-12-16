package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/plenarai/cli/internal/auth"
	"github.com/plenarai/cli/internal/opaquechat"
	"github.com/spf13/viper"
)

func TestMenuFollowsTheSession(t *testing.T) {
	t.Cleanup(viper.Reset)
	viper.Reset()
	t.Setenv("PLENARAI_CONFIG_DIR", filepath.Join(t.TempDir(), "profile"))

	view := NewModel(Options{}).View()
	if !strings.Contains(view, "Log in") || strings.Contains(view, "Start chatting") {
		t.Fatalf("logged-out menu:\n%s", view)
	}

	next, _ := NewModel(Options{ProviderID: "node"}).Update(accountMsg{account: account{ID: "me", Email: "a@example.com", balance: 5}})
	m := next.(Model)
	for _, item := range menuItems {
		if !strings.Contains(m.View(), item) {
			t.Errorf("menu lacks %q", item)
		}
	}
	if strings.Contains(m.View(), "Log in") {
		t.Error("login offered to a logged-in user")
	}
	// Enter on the preselected "Start chatting" opens a new chat.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if got := next.(Model).action; got != (Action{Chat: true}) {
		t.Fatalf("start action = %+v", got)
	}
	next, _ = m.Update(conversationsMsg{rows: []opaquechat.Saved{{ID: "one"}, {ID: "two"}}})
	next, _ = next.Update(tea.KeyMsg{Type: tea.KeyDown})
	next, _ = next.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if got := next.(Model).action; got != (Action{Chat: true, ConversationID: "two"}) {
		t.Fatalf("resume action = %+v", got)
	}
	list, _ := m.Update(providersMsg{rows: []provider{{UserID: "me"}, {UserID: "other"}}})
	if strings.Count(list.View(), "your node") != 1 {
		t.Fatalf("own node not marked:\n%s", list.View())
	}
	next, _ = m.Update(accountMsg{err: auth.ErrSessionExpired})
	if view := next.View(); !strings.Contains(view, "Log in") || strings.Contains(view, "Start chatting") {
		t.Fatalf("expired session menu:\n%s", view)
	}
}

func TestResponseTime(t *testing.T) {
	for ms, want := range map[float64]string{4830: "usually answers in 4.8 s", 59990: "usually answers in 60.0 s", 119700: "usually answers in 2 min 0 s"} {
		if got := ResponseTime(&ms); got != want {
			t.Errorf("ResponseTime(%v) = %q, want %q", ms, got, want)
		}
	}
	if got := ResponseTime(nil); got != "no response time yet" {
		t.Errorf("without data = %q", got)
	}
}
