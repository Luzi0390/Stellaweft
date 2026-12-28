package client

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"stellaweft/internal/shared"
)

func TestWebCLIPrivateLink(t *testing.T) {
	t.Chdir(t.TempDir())
	token, code := shared.Secret("sw"), shared.Secret("web")
	sent := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/health" && r.Header.Get("Authorization") == "" {
			fmt.Fprint(w, `{"web":"ready"}`)
			return
		}
		if r.URL.Path != "/v1/web/login-code" || r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("unexpected request")
		}
		fmt.Fprintf(w, `{"code":%q}`, code)
		sent = true
	}))
	defer server.Close()
	if err := os.Mkdir(".stellaweft", 0700); err != nil {
		t.Fatal(err)
	}
	for path, value := range map[string]string{"config.yaml": "role: guest\nserver_url: " + server.URL + "\n", "guest.token": token} {
		if err := os.WriteFile(".stellaweft/"+path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := openWeb([]string{"--status", "--json"}, &out); err != nil || sent || strings.TrimSpace(out.String()) != `{"web":"ready"}` {
		t.Fatal("unexpected status output", err)
	}
	out.Reset()
	if err := openWeb([]string{"--link", "--space", "2", "--record", "R128"}, &out); err != nil {
		t.Fatal(err)
	}
	link, err := url.Parse(strings.TrimSpace(out.String()))
	if err != nil || link.RawQuery != "" || strings.Contains(out.String(), token) {
		t.Fatal("invalid temporary link")
	}
	q, err := url.ParseQuery(link.Fragment)
	if err != nil || q.Get("login") != code || q.Get("next") != "/space/2/record/128" {
		t.Fatal("invalid destination")
	}
	for _, args := range [][]string{{"--json", "--link"}, {"--status", "--link"}, {"--graph"}, {"--space", "1", "--record", "R1#"}} {
		if openWeb(args, &out) == nil {
			t.Fatal("invalid argument combination allowed")
		}
	}
}
