// Package tui is the menu shown by running plenarai without a command.
package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/plenarai/cli/internal/auth"
	"github.com/plenarai/cli/internal/config"
	"github.com/plenarai/cli/internal/opaquechat"
)

var (
	titleStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	selectedStyle = lipgloss.NewStyle().Bold(true)
	statusStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	errorStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
)

const visibleRows = 10

// Options connects the menu with settings owned by the command line.
type Options struct {
	ProviderID   string
	SaveProvider func(id string) error
	OpenWeb      func() (string, error)
	// Notice is shown above the menu, for example why the last chat ended.
	Notice string
}

// Action is what the caller must do after the menu closes. Chats run outside
// the menu, as a normal terminal conversation.
type Action struct {
	Chat           bool
	ConversationID string // empty for a new conversation
}

type state int

const (
	stateLoading state = iota
	stateLoggedOut
	stateMenu
	stateLogin
	stateProviders
	stateConversations
)

const (
	itemProvider = iota
	itemStart
	itemResume
	itemWeb
	itemCredits
)

var menuItems = []string{"Choose an AI provider", "Start chatting", "Resume chatting", "Open my chats in the browser", "Buy more credits"}

type provider struct {
	UserID       string   `json:"user_id"`
	ModelName    string   `json:"model_name"`
	Availability string   `json:"availability"`
	MinCost      float64  `json:"min_question_cost"`
	MedianMS     *float64 `json:"median_latency_ms"`
}

// ResponseTime describes a provider's seven-day median, which includes the
// time questions wait in its queue.
func ResponseTime(medianMS *float64) string {
	if medianMS == nil {
		return "no response time yet"
	}
	seconds := *medianMS / 1000
	if seconds < 60 {
		return fmt.Sprintf("usually answers in %.1f s", seconds)
	}
	whole := int(math.Round(seconds))
	return fmt.Sprintf("usually answers in %d min %d s", whole/60, whole%60)
}

type account struct {
	ID      string `json:"id"`
	Email   string `json:"email"`
	balance float64
}

type (
	accountMsg struct {
		account account
		err     error
	}
	loginStartedMsg struct {
		login *auth.BrowserLogin
		err   error
	}
	loginDoneMsg struct {
		attempt int
		err     error
	}
	providersMsg struct {
		rows []provider
		err  error
	}
	conversationsMsg struct {
		rows []opaquechat.Saved
		err  error
	}
	webMsg struct {
		text string
		err  error
	}
	providerSavedMsg struct {
		provider provider
		err      error
	}
)

type Model struct {
	options       Options
	action        Action
	state         state
	account       account
	providers     []provider
	conversations []opaquechat.Saved
	providerName  string
	chatAfterPick bool
	login         *auth.BrowserLogin
	cancelLogin   context.CancelFunc
	attempt       int
	cursor        int
	loading       string
	notice        string
	failure       string
}

func NewModel(options Options) Model {
	m := Model{options: options, failure: options.Notice, state: stateLoggedOut}
	if _, err := auth.LoadTokens(); err == nil {
		m.state, m.loading = stateLoading, "Loading your account..."
	}
	return m
}

func (m Model) Init() tea.Cmd {
	if m.state == stateLoading {
		return loadAccount
	}
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case accountMsg:
		m.cursor = 0
		if errors.Is(msg.err, auth.ErrSessionExpired) || errors.Is(msg.err, auth.ErrNotLoggedIn) {
			m.state, m.failure = stateLoggedOut, "Your session has ended. Log in again to continue."
			return m, nil
		}
		m.state, m.account = stateMenu, msg.account
		if msg.err != nil {
			m.failure = msg.err.Error()
		}
		if m.options.ProviderID != "" {
			m.cursor = itemStart
		}
	case loginStartedMsg:
		if m.state != stateLoading {
			return m, nil
		}
		if msg.err != nil {
			m.state, m.failure = stateLoggedOut, msg.err.Error()
			return m, nil
		}
		m.state, m.login = stateLogin, msg.login
		m.attempt++
		ctx, cancel := context.WithCancel(context.Background())
		m.cancelLogin = cancel
		_ = auth.OpenBrowser(msg.login.URL) // the address is also on screen
		attempt, login := m.attempt, msg.login
		return m, func() tea.Msg { return loginDoneMsg{attempt, login.Wait(ctx)} }
	case loginDoneMsg:
		if m.state != stateLogin || msg.attempt != m.attempt {
			return m, nil // cancelled
		}
		m.cancelLogin()
		if msg.err != nil {
			m.state, m.failure = stateLoggedOut, msg.err.Error()
			return m, nil
		}
		return m.load("Loading your account...", loadAccount)
	case providersMsg:
		m.state, m.cursor = stateMenu, itemProvider
		switch {
		case msg.err != nil:
			m.failure = msg.err.Error()
		case len(msg.rows) == 0:
			m.notice = "No providers are online right now. Try again later."
		default:
			m.state, m.providers, m.cursor = stateProviders, msg.rows, 0
		}
	case providerSavedMsg:
		m.state, m.cursor = stateMenu, itemStart
		if msg.err != nil {
			m.failure = msg.err.Error()
			return m, nil
		}
		m.options.ProviderID, m.providerName = msg.provider.UserID, msg.provider.ModelName
		if m.chatAfterPick {
			m.action = Action{Chat: true}
			return m, tea.Quit
		}
		m.notice = "Provider saved. You can start chatting."
	case webMsg:
		m.state, m.cursor, m.notice = stateMenu, itemWeb, msg.text
		if msg.err != nil {
			m.failure = msg.err.Error()
		}
	case conversationsMsg:
		m.state, m.cursor = stateMenu, itemResume
		switch {
		case msg.err != nil:
			m.failure = msg.err.Error()
		case len(msg.rows) == 0:
			m.notice = "You have no conversations on this device yet. Choose \"Start chatting\"."
		default:
			m.state, m.conversations, m.cursor = stateConversations, msg.rows, 0
		}
	case tea.KeyMsg:
		return m.key(msg.String())
	}
	return m, nil
}

func (m Model) key(key string) (tea.Model, tea.Cmd) {
	if key == "ctrl+c" || key == "q" {
		if m.cancelLogin != nil {
			m.cancelLogin()
		}
		m.action = Action{}
		return m, tea.Quit
	}
	if m.state == stateLoading {
		return m, nil
	}
	if key == "esc" {
		switch m.state {
		case stateLogin:
			m.cancelLogin()
			m.state = stateLoggedOut
		case stateProviders:
			m.state, m.cursor = stateMenu, itemProvider
		case stateConversations:
			m.state, m.cursor = stateMenu, itemResume
		}
		return m, nil
	}
	if m.state == stateLogin {
		return m, nil
	}
	switch key {
	case "up", "k":
		m.cursor = max(m.cursor-1, 0)
	case "down", "j":
		m.cursor = min(m.cursor+1, m.rows()-1)
	case "enter":
		m.notice, m.failure = "", ""
		return m.choose()
	}
	return m, nil
}

func (m Model) rows() int {
	switch m.state {
	case stateMenu:
		return len(menuItems)
	case stateProviders:
		return len(m.providers)
	case stateConversations:
		return len(m.conversations)
	}
	return 1
}

func (m Model) choose() (tea.Model, tea.Cmd) {
	switch m.state {
	case stateLoggedOut:
		return m.load("Opening your browser...", func() tea.Msg {
			login, err := auth.StartBrowserLogin(context.Background())
			return loginStartedMsg{login, err}
		})
	case stateProviders:
		p, save := m.providers[m.cursor], m.options.SaveProvider
		return m.load("Saving provider...", func() tea.Msg { return providerSavedMsg{p, save(p.UserID)} })
	case stateConversations:
		m.action = Action{Chat: true, ConversationID: m.conversations[m.cursor].ID}
		return m, tea.Quit
	}
	switch m.cursor {
	case itemProvider, itemStart:
		m.chatAfterPick = m.cursor == itemStart
		if m.chatAfterPick && m.options.ProviderID != "" {
			m.action = Action{Chat: true}
			return m, tea.Quit
		}
		return m.load("Looking for online providers...", func() tea.Msg {
			rows, err := fetchProviders()
			return providersMsg{rows, err}
		})
	case itemResume:
		owner := m.account.ID
		return m.load("Loading your conversations...", func() tea.Msg {
			if owner == "" {
				return conversationsMsg{err: errors.New("your account could not be loaded. Check your connection and open plenarai again")}
			}
			rows, err := opaquechat.List(owner)
			return conversationsMsg{rows, err}
		})
	case itemWeb:
		openWeb := m.options.OpenWeb
		return m.load("Preparing your chats...", func() tea.Msg {
			text, err := openWeb()
			return webMsg{text, err}
		})
	case itemCredits:
		page := strings.TrimRight(config.ServerURL, "/") + "/wallet"
		_ = auth.OpenBrowser(page)
		m.notice = "Opening your wallet in the browser: " + page
	}
	return m, nil
}

func (m Model) load(text string, cmd tea.Cmd) (tea.Model, tea.Cmd) {
	m.state, m.loading = stateLoading, text
	return m, cmd
}

func (m Model) View() string {
	var s strings.Builder
	s.WriteString("\n" + titleStyle.Render("  PlenarAI") + "\n\n")
	if m.failure != "" {
		s.WriteString(errorStyle.Render(m.failure) + "\n\n")
	}
	if m.notice != "" {
		s.WriteString(m.notice + "\n\n")
	}
	help := "Up/down to move, enter to select, q to quit"
	switch m.state {
	case stateLoading:
		s.WriteString(m.loading + "\n")
		help = "q to quit"
	case stateLoggedOut:
		s.WriteString(row(true, "Log in"))
		help = "Enter to open your browser, q to quit. You can also create an account there."
	case stateLogin:
		fmt.Fprintf(&s, "Continue in your browser. If it did not open, visit:\n\n  %s\n\n", m.login.URL)
		fmt.Fprintf(&s, "Check that it shows this code: %s\n\nWaiting for you to log in...\n", selectedStyle.Render(m.login.UserCode))
		help = "Esc to cancel, q to quit"
	case stateMenu:
		if m.account.Email != "" {
			fmt.Fprintf(&s, "%s · %.2f credits\n", clean(m.account.Email), m.account.balance)
		}
		name := m.providerName
		if name == "" {
			name = m.options.ProviderID
		}
		if name == "" {
			name = "none chosen yet"
		}
		fmt.Fprintf(&s, "Provider: %s\n\n", clean(name))
		for i, item := range menuItems {
			s.WriteString(row(i == m.cursor, item))
		}
	case stateProviders:
		s.WriteString("Choose a provider\n\n")
		from, to := window(m.cursor, len(m.providers))
		for i := from; i < to; i++ {
			p := m.providers[i]
			own := ""
			if p.UserID == m.account.ID {
				own = " · your node"
			}
			s.WriteString(row(i == m.cursor, fmt.Sprintf("%s · %.2f credits per message · %s · %s%s", clean(p.ModelName), math.Max(1, p.MinCost), ResponseTime(p.MedianMS), short(p.UserID), own)))
		}
		help = fmt.Sprintf("%d of %d. Enter to select, esc to go back", m.cursor+1, len(m.providers))
	case stateConversations:
		s.WriteString("Resume a conversation\n\n")
		from, to := window(m.cursor, len(m.conversations))
		for i := from; i < to; i++ {
			c := m.conversations[i]
			title := c.Title
			if title == "" {
				title = "Conversation " + short(c.ID)
			}
			if !c.UpdatedAt.IsZero() {
				title += " · " + c.UpdatedAt.Local().Format("2006-01-02 15:04")
			}
			s.WriteString(row(i == m.cursor, clean(title)+" · provider "+short(c.ProviderID)))
		}
		help = fmt.Sprintf("%d of %d. Enter to resume, esc to go back", m.cursor+1, len(m.conversations))
	}
	s.WriteString("\n" + statusStyle.Render(help) + "\n")
	return s.String()
}

func row(selected bool, text string) string {
	if selected {
		return selectedStyle.Render("> "+text) + "\n"
	}
	return "  " + text + "\n"
}

// window keeps the cursor visible in lists longer than the screen.
func window(cursor, total int) (int, int) {
	from := max(min(cursor-visibleRows/2, total-visibleRows), 0)
	return from, min(from+visibleRows, total)
}

func short(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// clean removes control characters: model names come from other people.
func clean(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, text)
}

func Run(options Options) (Action, error) {
	final, err := tea.NewProgram(NewModel(options)).Run()
	if err != nil {
		return Action{}, err
	}
	return final.(Model).action, nil
}

func loadAccount() tea.Msg {
	var a account
	if err := get("/v0/users/me", &a); err != nil {
		return accountMsg{err: err}
	}
	var wallet struct {
		BalanceCredits float64 `json:"balance_credits"`
	}
	err := get("/v0/wallet", &wallet)
	a.balance = wallet.BalanceCredits
	return accountMsg{a, err}
}

func get(path string, out any) error {
	resp, err := auth.DoAuthenticated(func() (*http.Request, error) {
		return http.NewRequest(http.MethodGet, config.ServerURL+path, nil)
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the server is not available (status %d). Try again in a minute", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func fetchProviders() ([]provider, error) {
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Get(config.ServerURL + "/v0/providers?limit=100")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the provider list is not available (status %d). Try again in a minute", resp.StatusCode)
	}
	var rows []provider
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		return nil, err
	}
	online := []provider{}
	for _, p := range rows {
		if p.Availability == "online" {
			online = append(online, p)
		}
	}
	return online, nil
}
