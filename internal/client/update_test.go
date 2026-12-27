package client

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The child process runs a copy of the test executable as an installed client.
func TestMain(m *testing.M) {
	if os.Getenv("STELLAWEFT_UPDATE_TEST") == "1" && len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Println(os.Getenv("STELLAWEFT_TEST_VERSION"))
		return
	}
	os.Exit(m.Run())
}

func TestClientUpdate(t *testing.T) {
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	client := filepath.Join(".stellaweft", "stellaweft-client"+suffix)
	helper := filepath.Join(".stellaweft", "stellaweft-notify"+suffix)
	previous := client + ".previous"
	if os.Getenv("STELLAWEFT_UPDATE_TEST") != "1" {
		tmp := t.TempDir()
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		binary, err := os.ReadFile(exe)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.Mkdir(filepath.Join(tmp, ".stellaweft"), 0700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(tmp, client)
		if err = os.WriteFile(path, binary, 0700); err != nil {
			t.Fatal(err)
		}
		for _, mode := range []string{"update", "rollback"} {
			cmd := exec.Command(path, "-test.run=^TestClientUpdate$")
			cmd.Dir = tmp
			cmd.Env = append(os.Environ(), "STELLAWEFT_UPDATE_TEST=1", "STELLAWEFT_TEST_MODE="+mode)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%s: %v\n%s", mode, err, out)
			}
		}
		if !bytes.Equal(clientHash(path), clientHash(exe)) {
			t.Fatal("rollback did not restore original")
		}
		return
	}
	if filepath.Base(os.Args[0]) != filepath.Base(client) {
		t.Fatal("expected temporary project client")
	}
	const target = "99.0.0"
	if os.Getenv("STELLAWEFT_TEST_MODE") == "rollback" {
		t.Setenv("STELLAWEFT_TEST_VERSION", version)
		version = target
		if err := rollbackClient(); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(clientHash(helper), clientHash(client)) {
			t.Fatal("rollback left stale helper")
		}
		return
	}
	if err := os.WriteFile(helper, []byte("old helper"), 0700); err != nil {
		t.Fatal(err)
	}
	original := clientHash(client)
	binary, err := os.ReadFile(client)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "darwin" { // Preserve the Mach-O code signature.
		binary = append(binary, 0)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(binary))
	asset := "stellaweft-client-" + runtime.GOOS + "-" + runtime.GOARCH + suffix
	base := "https://github.com/Luzi0390/Stellaweft/releases/download/v" + target + "/"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch "https://" + r.Host + r.URL.Path {
		case "https://api.github.com/repos/Luzi0390/Stellaweft/releases/latest":
			fmt.Fprintf(w, `{"tag_name":"v%s","draft":false,"prerelease":false}`, target)
		case base + "SHA256SUMS":
			fmt.Fprintf(w, "%s  %s\n", digest, asset)
		case base + asset:
			w.Write(binary)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	tr := server.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.ServerName = "example.com"
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	http.DefaultTransport = tr
	if err := updateClient([]string{"--check"}); err != nil {
		t.Fatal(err)
	}
	if err := replaceClient([]string{client}, binary, target, "bad"); err == nil {
		t.Fatal("accepted wrong digest")
	}
	t.Setenv("STELLAWEFT_TEST_VERSION", version)
	if err := replaceClient([]string{client}, binary, target, digest); err == nil || !strings.Contains(err.Error(), "version verification") {
		t.Fatalf("wrong version: %v", err)
	}
	t.Setenv("STELLAWEFT_TEST_VERSION", target)
	if err := replaceClient([]string{client, helper, "missing"}, binary, target, digest); err == nil {
		t.Fatal("missing helper accepted")
	}
	if b, err := os.ReadFile(helper); err != nil || !bytes.Equal(original, clientHash(client)) || string(b) != "old helper" {
		t.Fatal("partial replacement was not undone")
	}
	if _, err := os.Stat(previous); !os.IsNotExist(err) {
		t.Fatal("unexpected backup")
	}
	if err := updateClient(nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(clientHash(previous), original) || !bytes.Equal(clientHash(helper), clientHash(client)) || runtime.GOOS != "darwin" && bytes.Equal(clientHash(client), original) {
		t.Fatal("wrong client or backup")
	}
	if _, err := os.Stat(filepath.Join(".stellaweft", "stellaweft-headers"+suffix)); !os.IsNotExist(err) {
		t.Fatal("created absent helper")
	}
}
