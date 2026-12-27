package client

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"stellaweft/internal/shared"
)

// Only bind explicitly supplied credentials to a remote origin.
func bindProject(args []string) error {
	opts := flag.NewFlagSet("bind", flag.ContinueOnError)
	opts.SetOutput(io.Discard)
	const local = "http://127.0.0.1:38193"
	origin := opts.String("url", "", "trusted service root URL without /mcp")
	file := opts.String("token-file", "", "project device token file or - for stdin")
	device := opts.Bool("device-code", false, "read device code from stdin")
	invite := opts.Bool("invite", false, "read an invitation from stdin for a new Guest project")
	nickname := opts.String("nickname", "", "public nickname")
	project := opts.String("project", "", "new Guest project name")
	resume := opts.Bool("resume", false, "resume the pending binding")
	cancel := opts.Bool("cancel", false, "cancel a pending binding after checking its credential")
	localOnly := opts.Bool("local-only", false, "allow local cancellation if the service cannot be reached")
	legacy := opts.Bool("legacy", false, "confirm the Owner verified a legacy server and accept one-time redemption")
	stale := opts.Bool("confirm-stale", false, "confirm a pending binding older than 24 hours")
	allowHTTP := opts.Bool("allow-http", false, "accept plaintext HTTP outside loopback")
	if opts.Parse(args) != nil || opts.NArg() != 0 {
		return errors.New("invalid bind arguments; supply credentials only via file or stdin")
	}
	activate := *device || *invite
	recovering := *resume || *cancel
	if *resume && *cancel || *localOnly && !*cancel || *stale && !*resume || *legacy && !activate {
		return errors.New("invalid recovery or legacy flags")
	}
	if *device && *invite || activate && *file != "" || recovering && (activate || *file != "") {
		return errors.New("choose one binding method")
	}
	if *invite {
		if !shared.ValidName(*nickname) || !shared.ValidName(*project) {
			return errors.New("--invite requires a valid --nickname and --project")
		}
	} else if *nickname != "" || *project != "" {
		return errors.New("--nickname and --project require --invite")
	}
	if *origin == "" {
		if recovering {
			return errors.New("confirm the original server using --url ORIGIN")
		}
		*origin = local
	}
	u, err := shared.ParseOrigin(*origin)
	if err != nil {
		return err
	}
	if u.Scheme == "http" && u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" && u.Hostname() != "::1" && !*allowHTTP {
		return errors.New("remote HTTP exposes credentials; use HTTPS or explicitly pass --allow-http")
	}
	base := strings.TrimSuffix(*origin, "/")
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if recovering {
		p, err := readPending()
		if err != nil {
			return err
		}
		if p.Origin != base {
			return errors.New("--url must match the original pending server")
		}
		if *cancel {
			return cancelPending(client, p, *localOnly)
		}
		if time.Since(p.Created) >= 24*time.Hour && !*stale {
			return errors.New("pending for at least 24 hours; verify the original project and server before passing --confirm-stale")
		}
		if err = ignoreLocal("/.stellaweft/"); err != nil {
			return err
		}
		info, code := verifyWorkspace(client, base, p.Token)
		if code != "" {
			return clientError("pending credential not verified; check activation or revocation before retrying", code)
		}
		return finishBinding(p, info)
	}
	if err = checkBindingDir(); err != nil {
		return err
	}
	method := "device"
	if *invite {
		method = "invitation"
	}
	if activate {
		*file = "-"
		supported, err := activationSupport(client, base, method)
		if err != nil {
			return err
		}
		if supported && *legacy {
			return errors.New("server supports activation; remove --legacy")
		}
		if !supported && !*legacy {
			return clientError("cannot confirm activation support; check proxy and confirm an old server with the Owner before opting into --legacy", "unsupported_feature")
		}
	}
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
	line, err := bufio.NewReader(io.LimitReader(input, 1024)).ReadString('\n')
	if err != nil && err != io.EOF {
		return err
	}
	value := strings.TrimSpace(line)
	p := pendingBinding{Format: "stellaweft-binding-v1", Origin: base, Created: time.Now().UTC(), Method: "token", Token: value}
	var info data
	var fields map[string]string
	if activate {
		if *invite {
			if !strings.HasPrefix(value, "inv_") || len(value) != 47 {
				return errors.New("expected an invitation code on stdin")
			}
			fields = map[string]string{"invite_code": value, "nickname": strings.TrimSpace(*nickname), "project_name": strings.TrimSpace(*project)}
		} else {
			if !strings.HasPrefix(value, "dev_") || len(value) != 47 {
				return errors.New("expected a device code on stdin")
			}
			fields = map[string]string{"device_code": value}
		}
		p.Method = method
		p.Token = shared.Secret("sw")
	} else {
		if !shared.ValidBindingToken(value) {
			return errors.New("invalid project token format")
		}
		var code string
		info, code = verifyWorkspace(client, base, value)
		if code != "" {
			return clientError("project verification", code)
		}
	}
	if err = ignoreLocal("/.stellaweft/"); err != nil {
		return err
	}
	if err = shared.LocalDir(".stellaweft"); err != nil {
		return err
	}
	if !*legacy {
		if err = stageBinding(p); err != nil {
			return err
		}
	}
	if activate {
		result, err := activateBinding(client, &p, fields, *legacy)
		if err != nil {
			if *legacy {
				return fmt.Errorf("%w; if the legacy outcome is uncertain, check with the Owner before retrying", err)
			}
			if _, e := os.Lstat(pendingFile); e == nil {
				return fmt.Errorf("%w; verify the original address and use bind --resume --url ORIGIN before retrying", err)
			}
			return err
		}
		var code string
		info, code = verifyWorkspace(client, base, p.Token)
		if code != "" {
			return clientError("activation pending; use bind --resume --url ORIGIN", code)
		}
		if *invite && !joinedSpaceIDs(info)[shared.Number(result, "space_id")] {
			return clientError("invited space unavailable", "invalid_response")
		}
		if shared.Number(info, "project_id") != shared.Number(result, "project_id") || !*legacy && shared.Number(info, "credential_id") != shared.Number(result, "credential_id") {
			return clientError("activation identity mismatch", "invalid_response")
		}
	}
	return finishBinding(p, info)
}

func checkBindingDir() error {
	dir, err := os.Lstat(".stellaweft")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !dir.IsDir() || dir.Mode()&os.ModeSymlink != 0 {
		return errors.New(".stellaweft must be a local directory")
	}
	files, err := os.ReadDir(".stellaweft")
	if err != nil {
		return err
	}
	client := "stellaweft-client"
	legacy := "stellaweft"
	if runtime.GOOS == "windows" {
		client += ".exe"
		legacy += ".exe"
	}
	for _, file := range files {
		if file.Name() == "pending" {
			return errors.New("pending binding; use bind --resume --url ORIGIN")
		}
		name := file.Name()
		if !file.Type().IsRegular() || (name != client && name != legacy && name != client+".previous" && name != client+".previous.sha256") {
			return errors.New("existing .stellaweft files; refusing to overwrite project binding")
		}
	}
	return nil
}

func verifyWorkspace(client *http.Client, base, token string) (data, string) {
	// Verify the role before committing the project binding.
	req, err := http.NewRequest(http.MethodPost, base+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_workspace_info","arguments":{}}}`))
	if err != nil {
		return nil, "invalid_response"
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, networkCode(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, shared.ResponseCode(resp)
	}
	var reply struct {
		Result struct {
			Content []struct{ Text string }
			IsError bool
		}
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&reply); err != nil || len(reply.Result.Content) == 0 {
		return nil, "invalid_response"
	}
	text := reply.Result.Content[0].Text
	if reply.Result.IsError && shared.Suggestions[text] != "" {
		return nil, text
	}
	var info data
	if reply.Result.IsError || json.Unmarshal([]byte(text), &info) != nil || (info["role"] != "owner" && info["role"] != "guest") || shared.Number(info, "project_id") < 1 {
		return nil, "invalid_response"
	}
	return info, ""
}

func ignoreLocal(rule string) error {
	path := strings.TrimPrefix(rule, "/")
	inGit := exec.Command("git", "rev-parse", "--show-toplevel").Run() == nil
	if inGit {
		tracked, err := exec.Command("git", "ls-files", "--", path).Output()
		if err != nil || len(tracked) != 0 {
			return fmt.Errorf("cannot bind over tracked %s", path)
		}
	}
	if !inGit || exec.Command("git", "check-ignore", "-q", "--", path).Run() != nil {
		if err := appendIgnore(rule); err != nil {
			return err
		}
	}
	if inGit {
		files := []string{path}
		if path == ".stellaweft/" {
			files = []string{
				path + "pending/binding.json", path + "config.yaml", path + "owner.token", path + "guest.token",
				path + "stellaweft", path + "stellaweft.exe", path + "stellaweft-client", path + "stellaweft-client.exe",
				path + "stellaweft-headers", path + "stellaweft-headers.exe",
				path + "stellaweft-notify", path + "stellaweft-notify.exe",
			}
		}
		for _, file := range files {
			if exec.Command("git", "check-ignore", "-q", "--", file).Run() != nil {
				return fmt.Errorf("Git must ignore %s", file)
			}
		}
	}
	return nil
}

func appendIgnore(rule string) error {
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
	return nil
}

func projectConfig(root *os.Root) (map[string]string, error) {
	raw, err := root.ReadFile("config.yaml")
	if err != nil {
		return nil, err
	}
	var cfg map[string]string
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, errors.New("invalid project configuration")
	}
	return cfg, nil
}

func projectBinding(dir string) (string, string, int, error) {
	if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() {
		return "", "", 0, errors.New("run stellaweft bind in this directory first")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", "", 0, err
	}
	defer root.Close()
	if _, err := root.Lstat("pending"); !os.IsNotExist(err) {
		return "", "", 0, errors.New("pending binding; run stellaweft doctor")
	}
	cfg, err := projectConfig(root)
	if err != nil {
		return "", "", 0, err
	}
	role := cfg["role"]
	if role != "owner" && role != "guest" {
		return "", "", 0, errors.New("expected an Owner or Guest project")
	}
	base := cfg["server_url"]
	if _, err := shared.ParseOrigin(base); err != nil {
		return "", "", 0, err
	}
	raw, err := root.ReadFile(role + ".token")
	if err != nil {
		return "", "", 0, err
	}
	token := strings.TrimSpace(string(raw))
	if !shared.ValidBindingToken(token) {
		return "", "", 0, errors.New("invalid project token")
	}
	limit, err := strconv.Atoi(cfg["notification_limit"])
	if err != nil || limit < 1 || limit > shared.MaxNoticeLimit {
		limit = shared.DefaultNoticeLimit
	}
	// Existing helpers have no switch. An explicit false or invalid value disables checks only.
	if enabled, ok := cfg["notification_enabled"]; ok && !strings.EqualFold(enabled, "true") {
		limit = 0
	}
	return base, token, limit, nil
}

func launchCodex() error {
	base, token, _, err := projectBinding(".stellaweft")
	if err != nil {
		return err
	}
	// Scope the credential to this Codex invocation without changing the caller's environment.
	key := fmt.Sprintf("STELLAWEFT_%X", shared.Digest(base)[:8])
	client := fmt.Sprintf(`mcp_servers.stellaweft_project={url=%q,bearer_token_env_var=%q}`, base+"/mcp", key)
	cmd := exec.Command("codex", "-c", client)
	cmd.Env = append(os.Environ(), key+"="+token)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// Codex starts this executable directly. No global variables or token in TOML.
func codexHeaders(dir string) error {
	out, err := os.Stdout.Stat()
	if err != nil || out.Mode()&os.ModeNamedPipe == 0 {
		return errors.New("only run as a Codex header helper")
	}
	_, token, _, err := projectBinding(dir)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]string{"Authorization": "Bearer " + token})
}

func hookCommand(helper string) string {
	if runtime.GOOS == "windows" {
		return "& '" + helper + "'"
	}
	return "'" + helper + "'"
}

// Inspect the exact command without running it or printing any local paths.
func hasProjectHook(helper string) bool {
	raw, err := os.ReadFile(".codex/hooks.json")
	var cfg struct {
		Hooks map[string][]struct {
			Hooks []struct{ Type, Command string }
		}
	}
	if err != nil || json.Unmarshal(raw, &cfg) != nil {
		return false
	}
	for _, group := range cfg.Hooks["UserPromptSubmit"] {
		for _, h := range group.Hooks {
			if h.Type == "command" && h.Command == hookCommand(helper) {
				return true
			}
		}
	}
	return false
}

// The Hook runs a copy of the client. Older copies ignore notification_enabled.
func clientHash(path string) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return nil
	}
	return h.Sum(nil)
}

func localNotifications(action string, output io.Writer) error {
	status, err := localHookStatus(action)
	if err != nil {
		return err
	}
	return json.NewEncoder(output).Encode(status)
}

func localHookStatus(action string) (data, error) {
	const dir = ".stellaweft"
	_, _, limit, err := projectBinding(dir)
	if err != nil {
		return nil, err
	}
	helper, err := filepath.Abs(filepath.Join(dir, "stellaweft-notify"))
	if err != nil {
		return nil, err
	}
	if runtime.GOOS == "windows" {
		helper += ".exe"
	}
	fi, err := os.Lstat(helper)
	present := err == nil && fi.Mode().IsRegular()
	configured := hasProjectHook(helper)
	enabled := limit > 0
	if action != "status" {
		if action == "enable" && (!present || !configured) {
			return nil, errors.New("missing project Hook or helper; check codex-setup --notifications and /hooks")
		}
		enabled = action == "enable"
		if err := saveNotificationSwitch(dir, enabled); err != nil {
			return nil, err
		}
	}
	status := data{"checks_allowed": enabled, "hook_configured": configured, "helper_present": present, "trust": "unknown", "scope": "local", "server_mode": "unknown"}
	if present {
		exe, err := os.Executable()
		sum := clientHash(helper)
		match := err == nil && sum != nil && bytes.Equal(sum, clientHash(exe))
		status["helper_matches_client"] = match
		if !match {
			status["warning"] = "Helper differs from this client and may ignore the switch. Verify or update the helper before relying on it."
		}
	}
	return status, nil
}

func saveNotificationSwitch(dir string, enabled bool) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	const name = "config.yaml"
	if fi, err := root.Lstat(name); err != nil || !fi.Mode().IsRegular() {
		return errors.New("expected regular project configuration")
	}
	raw, err := root.ReadFile(name)
	if err != nil {
		return err
	}
	var doc yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	if decoder.Decode(&doc) != nil || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode || decoder.Decode(new(yaml.Node)) != io.EOF {
		return errors.New("invalid project configuration")
	}
	fields := doc.Content[0]
	var value *yaml.Node
	for i := 0; i < len(fields.Content); i += 2 {
		if fields.Content[i].Value == "notification_enabled" {
			value = fields.Content[i+1]
			break
		}
	}
	if value == nil {
		value = &yaml.Node{}
		fields.Content = append(fields.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "notification_enabled"}, value)
	}
	value.Kind, value.Tag, value.Value, value.Style = yaml.ScalarNode, "!!bool", strconv.FormatBool(enabled), 0
	raw, err = yaml.Marshal(&doc)
	if err != nil {
		return err
	}
	tmp := name + ".tmp"
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if err = errors.Join(err, f.Close()); err == nil {
		err = root.Rename(tmp, name)
	}
	if err != nil {
		root.Remove(tmp)
	}
	return err
}

func setupCodex(notify bool) error {
	base, _, limit, err := projectBinding(".stellaweft")
	if err != nil {
		return err
	}
	if err := shared.LocalDir(".codex"); err != nil {
		return err
	}
	path, program := ".codex/config.toml", "stellaweft-headers"
	if notify {
		path, program = ".codex/hooks.json", "stellaweft-notify"
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return fmt.Errorf("existing %s; refusing to overwrite", path)
	}
	if err := ignoreLocal("/.stellaweft/"); err != nil {
		return err
	}
	if err := ignoreLocal("/" + path); err != nil {
		return err
	}
	helper, err := filepath.Abs(filepath.Join(".stellaweft", program))
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		helper += ".exe"
	}
	if strings.ContainsAny(helper, "\r\n\"$%`!&|;<>^'()") {
		return errors.New("unsupported shell characters in project path")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	src, err := os.Open(exe)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(helper, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	if err = errors.Join(err, dst.Close()); err != nil {
		os.Remove(helper)
		return err
	}
	config := codexConfig(base, helper, notify)
	if err := shared.WriteNew(path, config); err != nil {
		os.Remove(helper)
		return err
	}
	if notify {
		if limit == 0 {
			fmt.Println("Local checks are disabled. Run stellaweft notifications enable to allow checks.")
		}
		fmt.Println("Review the project's UserPromptSubmit hook in Codex (/hooks) and verify notifications.mode with get_workspace_info.")
	} else {
		fmt.Println("Reopen this trusted project in Codex and verify get_workspace_info.")
		fmt.Println("If notifications.mode is unset on first setup, choose on demand (default), silent or Hook via set_notification_mode.")
		fmt.Println("Only if you choose automatic checks, run: stellaweft codex-setup --notifications")
	}
	return nil
}

func codexConfig(base, helper string, notify bool) string {
	command := "'" + helper + "'"
	if runtime.GOOS == "windows" {
		command = helper
	}
	config := fmt.Sprintf("[mcp_servers.stellaweft_project]\nurl = %q\nhttp_headers_helper = %q\n", base+"/mcp", command)
	if notify {
		command = hookCommand(helper)
		hook := data{"type": "command", "command": command, "timeout": 3}
		raw, _ := json.MarshalIndent(data{"hooks": data{"UserPromptSubmit": []data{{"hooks": []data{hook}}}}}, "", "  ")
		config = string(raw) + "\n"
	}
	return config
}

func genericSetup() error {
	base, _, _, err := projectBinding(".stellaweft")
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(".stellaweft")
	if err != nil {
		return err
	}
	defer root.Close()
	cfg, err := projectConfig(root)
	if err != nil {
		return err
	}
	role := cfg["role"]
	if role != "owner" && role != "guest" {
		return errors.New("expected project role")
	}
	return json.NewEncoder(os.Stdout).Encode(data{
		"transport": "streamable_http", "url": base + "/mcp", "authentication": "Bearer", "token_file": ".stellaweft/" + role + ".token",
		"instructions": "Use the client's project-scoped secret storage. Never print the token. Verify with get_workspace_info. Ask before installing any hook.",
	})
}
