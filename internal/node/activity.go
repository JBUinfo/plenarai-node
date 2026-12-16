package node

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/plenarai/cli/internal/auth"
)

// activity tells the operator what the node is doing. It never receives the
// text of questions or answers.
type activity struct {
	mu       sync.Mutex
	out      io.Writer
	answered int
	problem  string // last connection problem shown, to avoid repeating it
	online   bool   // connected at least once
}

var console = &activity{out: os.Stdout}

func (a *activity) say(format string, args ...any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.write(format, args...)
}

func (a *activity) write(format string, args ...any) {
	fmt.Fprintf(a.out, "%s  %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
}

// job announces a question or scoring job. The returned function reports how it
// ended; an empty failure means the result was sent.
func (a *activity) job(received, sent string) func(failure string) {
	start := time.Now()
	a.say("%s", received)
	return func(failure string) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if failure != "" {
			a.write("Not completed: %s.", failure)
			return
		}
		a.answered++
		a.write("%s in %.1f s. Total since start: %d.", sent, time.Since(start).Seconds(), a.answered)
	}
}

func (a *activity) connected() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.online {
		a.write("Connected again. Waiting for questions...")
	} else {
		a.write("Connected as node. Waiting for questions...")
	}
	a.online, a.problem = true, ""
}

// disconnected shows each problem once; retries continue in silence.
func (a *activity) disconnected(err error) {
	text := "The server is not available. Retrying automatically, no action needed..."
	if errors.Is(err, auth.ErrSessionExpired) || errors.Is(err, auth.ErrNotLoggedIn) || errors.Is(err, errTooManyNodes) {
		text = err.Error()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if text != a.problem {
		a.problem = text
		a.write("%s", text)
	}
}
