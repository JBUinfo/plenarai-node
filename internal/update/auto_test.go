package update

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/plenarai/cli/internal/config"
)

// GitHub alone must not be able to update every node.
func TestAutoNeedsTheWebsiteToConfirmTheRelease(t *testing.T) {
	program := []byte("new program")
	sum := sha256.Sum256(program)
	good := hex.EncodeToString(sum[:]) + "  " + AssetName() + "\n"
	website := strings.Repeat("0", 64) + "  " + AssetName() + "\n"
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases":
			_ = json.NewEncoder(w).Encode([]Release{{TagName: "v9.0.0", Assets: []Asset{{AssetName(), server.URL + "/program"}, {"SHA256SUMS.txt", server.URL + "/sums"}}}})
		case "/program":
			_, _ = w.Write(program)
		case "/sums":
			_, _ = w.Write([]byte(good))
		case "/downloads/SHA256SUMS.txt":
			_, _ = w.Write([]byte(website))
		}
	}))
	defer server.Close()
	oldReleases, oldURL, oldVersion := releasesURL, config.ServerURL, config.Version
	t.Cleanup(func() { releasesURL, config.ServerURL, config.Version = oldReleases, oldURL, oldVersion })
	releasesURL, config.ServerURL, config.Version = server.URL+"/releases", server.URL, "v1.0.0"

	before, err := Executable()
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(before)
	if err != nil {
		t.Fatal(err)
	}
	if tag, err := Auto(); err == nil || tag != "" || !strings.Contains(err.Error(), "not confirmed") {
		t.Fatalf("Auto() = %q, %v", tag, err)
	}
	if now, err := os.ReadFile(before); err != nil || len(now) != len(original) {
		t.Fatal("the program was replaced without confirmation")
	}
	for _, version := range []string{"dev", "v1.0.0-beta.1.local", "v9.0.0"} {
		config.Version = version
		if tag, err := Auto(); tag != "" || err != nil {
			t.Errorf("version %s: Auto() = %q, %v", version, tag, err)
		}
	}
}
