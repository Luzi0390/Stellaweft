package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Only bind explicitly supplied credentials to a remote origin.
func bindProject(args []string) error {
	opts := flag.NewFlagSet("bind", flag.ContinueOnError)
	const local = "http://127.0.0.1:38193"
	origin := opts.String("url", local, "trusted service root URL without /mcp")
	file := opts.String("token-file", "", "project device token file or - for stdin")
	allowHTTP := opts.Bool("allow-http", false, "accept plaintext HTTP outside loopback")
	if err := opts.Parse(args); err != nil {
		return err
	}
	if opts.NArg() != 0 {
		return errors.New("use --token-file instead of passing a token as an argument")
	}
	u, err := parseOrigin(*origin)
	if err != nil {
		return err
	}
	if u.Scheme == "http" && u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" && u.Hostname() != "::1" && !*allowHTTP {
		return errors.New("remote HTTP exposes credentials; use HTTPS or explicitly pass --allow-http")
	}
	if _, err := os.Lstat(".stellaweft"); !os.IsNotExist(err) {
		return errors.New("existing .stellaweft directory; refusing to overwrite project binding")
	}
	base := strings.TrimSuffix(*origin, "/")
	if *file == "" {
		if base != local {
			return errors.New("specify --token-file for this server")
		}
		*file = "credentials/owner.token"
		if _, err := os.Stat(*file); os.IsNotExist(err) {
			*file = "data/owner.token"
		}
	}
	if strings.EqualFold(filepath.Base(*file), "admin.token") {
		return errors.New("use a project device token, never admin.token")
	}
	input := os.Stdin
	if *file != "-" {
		input, err = os.Open(*file)
		if err != nil {
			return err
		}
		defer input.Close()
	}
	raw, err := io.ReadAll(io.LimitReader(input, 1024))
	if err != nil {
		return err
	}
	token := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(token, "sw_") || len(token) != 46 {
		return errors.New("invalid project token format")
	}
	// Verify the actual role before persisting anything. Never follow redirects.
	req, err := http.NewRequest(http.MethodPost, base+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_workspace_info","arguments":{}}}`))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("project verification failed (HTTP %d)", resp.StatusCode)
	}
	var reply struct {
		Result struct {
			Content []struct{ Text string }
			IsError bool
		}
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&reply); err != nil || reply.Result.IsError || len(reply.Result.Content) == 0 {
		return errors.New("invalid workspace response")
	}
	var info struct {
		Role string
		ID   int64 `json:"project_id"`
	}
	if json.Unmarshal([]byte(reply.Result.Content[0].Text), &info) != nil || (info.Role != "owner" && info.Role != "guest") || info.ID < 1 {
		return errors.New("binding requires an Owner or Guest device token")
	}
	if err := ignoreBinding(); err != nil {
		return err
	}
	if err := os.Mkdir(".stellaweft", 0700); err != nil {
		return err
	}
	config, err := yaml.Marshal(map[string]string{"server_url": base, "role": info.Role})
	if err != nil {
		return err
	}
	if err := writeNew(".stellaweft/config.yaml", string(config)); err != nil {
		return err
	}
	if err := writeNew(".stellaweft/"+info.Role+".token", token+"\n"); err != nil {
		return err
	}
	fmt.Printf("Bound project %d (%s) in .stellaweft/\n", info.ID, info.Role)
	return nil
}

func ignoreBinding() error {
	const rule = "/.stellaweft/"
	if fi, err := os.Lstat(".gitignore"); err == nil && !fi.Mode().IsRegular() {
		return errors.New("expected a regular .gitignore")
	}
	raw, err := os.ReadFile(".gitignore")
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if !strings.Contains("\n"+strings.ReplaceAll(string(raw), "\r\n", "\n")+"\n", "\n"+rule+"\n") {
		f, err := os.OpenFile(".gitignore", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		line := rule + "\n"
		if len(raw) > 0 && raw[len(raw)-1] != '\n' {
			line = "\n" + line
		}
		_, err = f.WriteString(line)
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
	if exec.Command("git", "rev-parse", "--show-toplevel").Run() == nil {
		tracked, err := exec.Command("git", "ls-files", "--", ".stellaweft/").Output()
		if err != nil || len(tracked) != 0 {
			return errors.New("cannot bind over tracked .stellaweft files")
		}
		for _, file := range []string{"config.yaml", "owner.token", "guest.token"} {
			if exec.Command("git", "check-ignore", "-q", "--", ".stellaweft/"+file).Run() != nil {
				return errors.New("Git must ignore .stellaweft/ before binding")
			}
		}
	}
	return nil
}

func launchCodex() error {
	if fi, err := os.Lstat(".stellaweft"); err != nil || !fi.IsDir() {
		return errors.New("run stellaweft bind in this directory first")
	}
	root, err := os.OpenRoot(".stellaweft")
	if err != nil {
		return err
	}
	defer root.Close()
	raw, err := root.ReadFile("config.yaml")
	if err != nil {
		return err
	}
	var cfg map[string]string
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return errors.New("invalid project configuration")
	}
	role := cfg["role"]
	if role != "owner" && role != "guest" {
		return errors.New("expected an Owner or Guest project")
	}
	base := cfg["server_url"]
	if _, err := parseOrigin(base); err != nil {
		return err
	}
	raw, err = root.ReadFile(role + ".token")
	if err != nil {
		return err
	}
	// Scope the credential to this Codex invocation without changing the caller's environment.
	key := fmt.Sprintf("STELLAWEFT_%X", digest(base)[:8])
	client := fmt.Sprintf(`mcp_servers.stellaweft_project={url=%q,bearer_token_env_var=%q}`, base+"/mcp", key)
	cmd := exec.Command("codex", "-c", client)
	cmd.Env = append(os.Environ(), key+"="+strings.TrimSpace(string(raw)))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
