package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func runBinding(t *testing.T, input string, args ...string) error {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	old := os.Stdin
	os.Stdin = reader
	defer func() { os.Stdin = old }()
	fmt.Fprintln(writer, input)
	writer.Close()
	return run(append([]string{"bind"}, args...))
}

func TestBindingRecovery(t *testing.T) {
	f := setup(t)
	t.Chdir(t.TempDir())
	backend := handler(f.db, []string{"127.0.0.1"}, f.url, defaultUpdatesPageSize)
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/devices/activate" {
			attempts.Add(1)
			backend.ServeHTTP(httptest.NewRecorder(), r)
			panic(http.ErrAbortHandler)
		}
		backend.ServeHTTP(w, r)
	}))
	defer srv.Close()
	code := str(f.ok(f.owner, "create_device_code", data{}), "device_code")
	if err := runBinding(t, code, "--url", srv.URL, "--device-code"); err == nil || strings.Contains(err.Error(), code) {
		t.Fatal("unexpected interrupted activation result")
	}
	p, err := readPending()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(pendingFile)
	if bytes.Contains(raw, []byte(code)) || p.Origin != srv.URL {
		t.Fatal("unsafe pending record")
	}
	if err := bindProject([]string{"--resume"}); err == nil {
		t.Fatal("implicit recovery origin")
	}
	if err := bindProject([]string{"--resume", "--url", f.url}); err == nil {
		t.Fatal("changed origin")
	}
	if err := bindProject([]string{"--device-code", "--url", srv.URL}); err == nil {
		t.Fatal("existing pending binding overwritten")
	}
	p.Created = time.Now().UTC().Add(-25 * time.Hour)
	raw, _ = json.Marshal(p)
	if err = os.WriteFile(pendingFile, raw, 0600); err != nil {
		t.Fatal(err)
	}
	resume := []string{"--resume", "--url", srv.URL}
	if err = bindProject(resume); err == nil || !strings.Contains(err.Error(), "confirm-stale") {
		t.Fatal("stale binding not confirmed")
	}
	// Simulate interruption after the final token write but before configuration.
	if err = writeNew(".stellaweft/owner.token", p.Token+"\n"); err != nil {
		t.Fatal(err)
	}
	if err = bindProject(append(resume, "--confirm-stale")); err != nil {
		t.Fatal(err)
	}
	base, token, _, err := projectBinding(".stellaweft")
	if err != nil || token != p.Token || base != srv.URL || attempts.Load() != 1 {
		t.Fatal("wrong credential or duplicate activation")
	}
	if _, err = os.Stat(pendingDir); !os.IsNotExist(err) {
		t.Fatal("pending record left behind")
	}
}

func TestBindingPreflight(t *testing.T) {
	f := setup(t)
	t.Chdir(t.TempDir())
	code := str(f.ok(f.owner, "create_device_code", data{}), "device_code")
	if err := writeNew(".stellaweft", "existing"); err != nil {
		t.Fatal(err)
	}
	if err := runBinding(t, code, "--url", f.url, "--device-code"); err == nil {
		t.Fatal("overwrote a local file")
	}
	t.Chdir(t.TempDir())
	if err := runBinding(t, code, "--url", f.url, "--device-code"); err != nil {
		t.Fatal(err)
	}
}

func TestBindInvite(t *testing.T) {
	t.Chdir(t.TempDir())
	f := setup(t)
	sid := f.space()
	invite := f.invite(sid)
	if err := runBinding(t, invite, "--invite", "--url", f.url); err == nil {
		t.Fatal("accepted missing nickname")
	}
	args := []string{"--invite", "--url", f.url, "--project", "Beta", "--nickname", "Alice"}
	if err := runBinding(t, invite, args...); err == nil || !strings.Contains(err.Error(), "nickname_taken") {
		t.Fatal("expected nickname conflict", err)
	}
	if _, err := os.Stat(pendingDir); !os.IsNotExist(err) {
		t.Fatal("rejected invitation blocked retry")
	}
	args[len(args)-1] = "李四"
	if err := runBinding(t, invite, args...); err != nil {
		t.Fatal(err)
	}
	_, token, _, err := projectBinding(".stellaweft")
	if err != nil {
		t.Fatal(err)
	}
	info := f.ok(token, "get_workspace_info", data{"space_id": sid})
	if str(info, "role") != "guest" || str(info, "project_name") != "Beta" || !joinedSpaceIDs(info)[sid] {
		t.Fatal("unexpected guest identity")
	}
	if err := runBinding(t, invite, args...); err == nil {
		t.Fatal("overwrote bound project")
	}
}
