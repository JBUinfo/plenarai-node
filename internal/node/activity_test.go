package node

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/plenarai/cli/internal/auth"
)

func TestActivityShowsJobsAndEachOutageOnce(t *testing.T) {
	var out bytes.Buffer
	a := &activity{out: &out}
	a.connected()
	a.job("Question received. Answering...", "Answer sent")("")
	a.job("Question received. Answering...", "Answer sent")("the model failed")
	a.disconnected(errors.New("EOF"))
	a.disconnected(errors.New("status 502"))
	a.connected()
	a.disconnected(auth.ErrSessionExpired)
	for text, want := range map[string]int{
		"Connected as node": 1, "Question received": 2, "Answer sent in": 1, "Total since start: 1": 1,
		"Not completed: the model failed": 1, "server is not available": 1, "Connected again": 1, "plenarai login": 1,
	} {
		if got := strings.Count(out.String(), text); got != want {
			t.Errorf("%q shown %d times, want %d\n%s", text, got, want, out.String())
		}
	}
}
