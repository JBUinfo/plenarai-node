package tui

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/plenarai/cli/internal/auth"
	"github.com/plenarai/cli/internal/config"
	"github.com/plenarai/cli/internal/questioner"
)

var (
	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	statusStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	errorStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
)

type state int

const (
	stateMenu state = iota
	stateAsk
	stateProviders
	stateWaiting
	stateResult
)

type provider struct {
	UserID       string  `json:"user_id"`
	ModelName    string  `json:"model_name"`
	Availability string  `json:"availability"`
	MinCost      float64 `json:"min_question_cost"`
}

type Model struct {
	providers    []provider
	providerID   string
	providerName string
	cost         float64
	state        state
	input        string
	result       string
	err          string
	cursor       int
	menuItems    []string
}

func NewModel() Model {
	return Model{
		state:     stateMenu,
		menuItems: []string{"Choose an AI provider", "Optional evaluated question", "Check balance", "Quit"},
	}
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch m.state {
		case stateMenu:
			switch msg.String() {
			case "up", "k":
				if m.cursor > 0 {
					m.cursor--
				}
			case "down", "j":
				if m.cursor < len(m.menuItems)-1 {
					m.cursor++
				}
			case "enter":
				switch m.cursor {
				case 0:
					rows, err := fetchProviders()
					if err != nil {
						m.err = err.Error()
						m.state = stateResult
						break
					}
					if len(rows) == 0 {
						m.result = "No providers online. Try again later or use optional evaluation."
						m.state = stateResult
						break
					}
					m.providers = rows
					m.cursor = 0
					m.state = stateProviders
					m.input = ""
				case 1:
					m.providerID = ""
					m.providerName = ""
					m.cost = 1
					m.state = stateAsk
					m.input = ""
				case 2:
					m.result = fetchBalance()
					m.state = stateResult
				case 3:
					return m, tea.Quit
				}
			case "q", "ctrl+c":
				return m, tea.Quit
			}
		case stateProviders:
			switch msg.String() {
			case "up", "k":
				if m.cursor > 0 {
					m.cursor--
				}
			case "down", "j":
				if m.cursor < len(m.providers)-1 {
					m.cursor++
				}
			case "enter":
				p := m.providers[m.cursor]
				m.cursor = 0
				m.providerID = p.UserID
				m.providerName = p.ModelName
				m.cost = math.Max(1, p.MinCost)
				m.state = stateAsk
				m.input = ""
			case "esc":
				m.state = stateMenu
				m.cursor = 0
			case "ctrl+c":
				return m, tea.Quit
			}
		case stateAsk:
			switch msg.String() {
			case "enter":
				if m.input != "" {
					m.result = submitAndWait(m.input, m.providerID, m.cost)
					m.state = stateResult
				}
			case "esc":
				m.state = stateMenu
			case "ctrl+c":
				return m, tea.Quit
			case "backspace":
				if len(m.input) > 0 {
					m.input = m.input[:len(m.input)-1]
				}
			default:
				if len(msg.String()) == 1 || msg.String() == " " {
					m.input += msg.String()
				}
			}
		case stateResult:
			switch msg.String() {
			case "esc", "enter":
				m.state = stateMenu
				m.result = ""
				m.err = ""
			case "q", "ctrl+c":
				return m, tea.Quit
			}
		}
	}
	return m, nil
}

func (m Model) View() string {
	var s strings.Builder
	s.WriteString(titleStyle.Render("  PlenarAI") + "\n\n")

	switch m.state {
	case stateMenu:
		for i, item := range m.menuItems {
			cursor := "  "
			if m.cursor == i {
				cursor = "> "
			}
			s.WriteString(cursor + item + "\n")
		}
		s.WriteString("\n" + statusStyle.Render("Use arrows to navigate, enter to select, q to quit"))
	case stateProviders:
		s.WriteString("Choose an online provider. Popularity is usage, not quality.\n\n")
		for i, p := range m.providers {
			mark := "  "
			if i == m.cursor {
				mark = "> "
			}
			fmt.Fprintf(&s, "%s%s (%s) · %.2f credits\n", mark, p.ModelName, p.UserID, math.Max(1, p.MinCost))
		}
		s.WriteString("\nEnter to select, esc to return")
	case stateAsk:
		if m.providerID != "" {
			fmt.Fprintf(&s, "Provider: %s (%s) · %.2f credits; no judges\n\n", m.providerName, m.providerID, m.cost)
		} else {
			s.WriteString("Optional evaluation · 1 credit; additional nodes and judges\n\n")
		}
		s.WriteString("Enter your question:\n\n")
		s.WriteString("> " + m.input + "█\n\n")
		s.WriteString(statusStyle.Render("Press enter to submit, esc to go back"))
	case stateResult:
		if m.err != "" {
			s.WriteString(errorStyle.Render(m.err) + "\n")
		} else {
			s.WriteString(m.result + "\n")
		}
		s.WriteString("\n" + statusStyle.Render("Press enter or esc to go back"))
	}

	return s.String()
}

func Run() error {
	p := tea.NewProgram(NewModel())
	_, err := p.Run()
	return err
}

func submitAndWait(question, providerID string, cost float64) string {
	result, err := questioner.Ask(question, providerID, cost)
	if err != nil {
		return fmt.Sprintf("Error: %v", err)
	}
	for range 30 {
		time.Sleep(2 * time.Second)
		poll, err := questioner.PollResult(result.QuestionID)
		if err != nil {
			continue
		}
		if poll.Status == "completed" {
			if providerID != "" {
				return "Direct answer (no judges):\n\n" + poll.Answer
			}
			return fmt.Sprintf("Answer (score %.2f):\n\n%s", poll.Score, poll.Answer)
		}
		if poll.Status == "failed" {
			return "Question failed - no responses received."
		}
	}
	return fmt.Sprintf("Timeout. Question ID: %s", result.QuestionID)
}

func fetchBalance() string {
	if _, err := auth.LoadTokens(); err != nil {
		return "Not logged in. Use 'plenarai login' first."
	}

	resp, err := auth.DoAuthenticated(func() (*http.Request, error) {
		return http.NewRequest(http.MethodGet, config.ServerURL+"/v0/wallet", nil)
	})
	if err != nil {
		return fmt.Sprintf("Connection error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Sprintf("Balance unavailable (status %d)", resp.StatusCode)
	}

	var wallet struct {
		BalanceCredits float64 `json:"balance_credits"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&wallet); err != nil {
		return "Failed to read balance"
	}

	return fmt.Sprintf("Balance: %.4f credits", wallet.BalanceCredits)
}

func fetchProviders() ([]provider, error) {
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Get(config.ServerURL + "/v0/providers?limit=100")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("catalog unavailable (%d)", resp.StatusCode)
	}
	var rows []provider
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		return nil, err
	}
	result := []provider{}
	for _, p := range rows {
		if p.Availability == "online" {
			result = append(result, p)
		}
	}
	return result, nil
}
