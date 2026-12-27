package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"time"

	"gopkg.in/yaml.v3"

	"stellaweft/internal/shared"
)

const pendingDir = ".stellaweft/pending"
const pendingFile = pendingDir + "/binding.json"

// The whole record is private. One-time codes never go into it.
type pendingBinding struct {
	Format  string    `json:"format"`
	Origin  string    `json:"server_url"`
	Method  string    `json:"method"`
	Created time.Time `json:"created_at"`
	Token   string    `json:"token"`
}

func readPending() (pendingBinding, error) {
	var p pendingBinding
	for _, path := range []string{".stellaweft", pendingDir} {
		fi, err := os.Lstat(path)
		if err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
			return p, errors.New("expected a local pending binding directory")
		}
	}
	files, err := os.ReadDir(pendingDir)
	if err != nil || len(files) != 1 || files[0].Name() != "binding.json" || !files[0].Type().IsRegular() {
		return p, errors.New("unrecognized pending binding files")
	}
	fi, err := os.Lstat(pendingFile)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > 8192 {
		return p, errors.New("invalid pending file")
	}
	raw, err := os.ReadFile(pendingFile)
	if err != nil || json.Unmarshal(raw, &p) != nil || p.Format != "stellaweft-binding-v1" || !shared.ValidBindingToken(p.Token) || p.Created.IsZero() || (p.Method != "device" && p.Method != "invitation" && p.Method != "token") {
		return p, errors.New("invalid pending binding")
	}
	canonical, _ := json.Marshal(p)
	if _, err := shared.ParseOrigin(p.Origin); err != nil || !bytes.Equal(raw, canonical) {
		return p, errors.New("unexpected pending binding data")
	}
	return p, nil
}

// Exclusive creation protects existing bindings. Flush the pending credential
// before consuming a code, then flush each final file before removing it.
func writeBindingFile(path string, body []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(body)
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}

func stageBinding(p pendingBinding) error {
	if err := os.Mkdir(pendingDir, 0700); err != nil {
		return err
	}
	raw, err := json.Marshal(p)
	if err == nil {
		err = writeBindingFile(pendingFile, raw)
	}
	if err != nil {
		return errors.Join(err, os.Remove(pendingDir))
	}
	return nil
}

func clearPending(p pendingBinding) error {
	current, err := readPending()
	if err != nil || current != p {
		return errors.New("pending binding changed; keeping local files")
	}
	if err = os.Remove(pendingFile); err != nil {
		return err
	}
	return os.Remove(pendingDir)
}

func cancelPending(client *http.Client, p pendingBinding, localOnly bool) error {
	for _, file := range []string{"config.yaml", "owner.token", "guest.token"} {
		if _, err := os.Lstat(".stellaweft/" + file); !os.IsNotExist(err) {
			return errors.New("existing binding files; refusing to cancel")
		}
	}
	info, code := verifyWorkspace(client, p.Origin, p.Token)
	if code == "" {
		return fmt.Errorf("credential %d is active; revoke it before cancelling", shared.Number(info, "credential_id"))
	}
	if code != "unauthorized" && !localOnly {
		return clientError("could not verify credential; use --local-only only if you accept leaving a possible active credential", code)
	}
	if err := clearPending(p); err != nil {
		return err
	}
	fmt.Println("Local pending binding removed. No server credential was revoked.")
	return nil
}

func finishBinding(p pendingBinding, info data) error {
	role := shared.Str(info, "role")
	if p.Method == "invitation" && role != "guest" {
		return clientError("expected Guest project", "invalid_response")
	}
	config, err := yaml.Marshal(map[string]any{
		"server_url": p.Origin, "role": role, "notification_limit": shared.DefaultNoticeLimit,
		"notification_failure_threshold": shared.DefaultFailureThreshold, "notification_failure_cooldown": shared.DefaultFailureCooldown.String(),
	})
	if err != nil {
		return err
	}
	// Verify all existing files before writing either one. Only an exact
	// match can be left over from a previously interrupted commit.
	current, err := readPending()
	if err != nil || current != p {
		return errors.New("pending binding changed; refusing to complete")
	}
	files := map[string][]byte{role + ".token": []byte(p.Token + "\n"), "config.yaml": config}
	for _, name := range []string{"owner.token", "guest.token", "config.yaml"} {
		path := ".stellaweft/" + name
		fi, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		body, ok := files[name]
		if err == nil && ok && fi.Mode().IsRegular() && fi.Size() == int64(len(body)) {
			if raw, e := os.ReadFile(path); e == nil && bytes.Equal(raw, body) {
				delete(files, name)
				continue
			}
		}
		return errors.New("conflicting local binding; keeping existing files")
	}
	for _, name := range []string{role + ".token", "config.yaml"} {
		if body, ok := files[name]; ok {
			if err := writeBindingFile(".stellaweft/"+name, body); err != nil {
				return err
			}
		}
	}
	if err = clearPending(p); err != nil {
		return err
	}
	spaces, _ := info["spaces"].([]any)
	fmt.Printf("Bound project %d (%s) in .stellaweft/; visible spaces: %d\n", shared.Number(info, "project_id"), role, len(spaces))
	if _, hint := clientCompatibility(version, info); hint != "" {
		fmt.Println(hint)
	}
	if _, err := os.Lstat(".codex/config.toml"); os.IsNotExist(err) {
		fmt.Println("For Codex, run stellaweft codex-setup if needed. Verify the connection with get_workspace_info.")
	} else {
		fmt.Println("Review the existing Codex setup and verify the connection with get_workspace_info.")
	}
	if p.Method == "invitation" {
		suggestSpaceFilters(info)
	}
	prefs, _ := info["notifications"].(data)
	switch mode := shared.Str(prefs, "mode"); mode {
	case "unset":
		fmt.Println("Reminders: on demand by default. Choose on_demand, hook or silent. Hook installation requires separate consent.")
	case "on_demand", "hook", "silent":
		fmt.Println("Reminder preference:", mode, "(check local setup with stellaweft doctor)")
	}
	return nil
}

func activationSupport(client *http.Client, base, method string) (bool, error) {
	resp, err := client.Get(base + "/v1/capabilities")
	if err != nil {
		return false, clientError("capabilities", networkCode(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return false, clientError("capabilities", shared.ResponseCode(resp))
	}
	var caps struct {
		Protocol int
		Features []string
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4097))
	if err != nil || len(raw) > 4096 || json.Unmarshal(raw, &caps) != nil || caps.Protocol != 1 || caps.Features == nil {
		return false, clientError("capabilities", "invalid_response")
	}
	return slices.Contains(caps.Features, method+"_activation"), nil
}

func activateBinding(client *http.Client, p *pendingBinding, fields map[string]string, legacy bool) (data, error) {
	path := "/v1/devices/"
	if p.Method == "invitation" {
		path = "/v1/invitations/"
	}
	if legacy {
		// Reserve the directory before redeeming. Old servers return the credential once.
		if err := os.Mkdir(pendingDir, 0700); err != nil {
			return nil, err
		}
		defer os.Remove(pendingDir) // only succeeds if still empty
		path += "redeem"
	} else {
		fields["token_digest"] = fmt.Sprintf("%x", shared.Digest(p.Token))
		path += "activate"
	}
	payload, _ := json.Marshal(fields)
	resp, err := client.Post(p.Origin+path, "application/json", bytes.NewReader(payload))
	if err != nil {
		return nil, clientError("activation", networkCode(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		code := shared.ResponseCode(resp)
		// A rejected code or invalid input rolled back. Never discard the
		// credential on ambiguous proxy errors or a lost success response.
		if !legacy && resp.StatusCode == 400 && resp.Header.Get("Stellaweft-Error") == code {
			switch code {
			case "invalid_code", "code_expired", "invalid_project", "invalid_nickname", "nickname_taken":
				return nil, errors.Join(clientError("activation", code), clearPending(*p))
			}
		}
		return nil, clientError("activation", code)
	}
	var result data
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4097))
	if err != nil || len(raw) > 4096 || json.Unmarshal(raw, &result) != nil || shared.Number(result, "project_id") < 1 {
		return nil, clientError("activation", "invalid_response")
	}
	if legacy {
		p.Token = shared.Str(result, "token")
		if !shared.ValidBindingToken(p.Token) {
			return nil, clientError("legacy redemption", "invalid_response")
		}
		record, _ := json.Marshal(p)
		if err := writeBindingFile(pendingFile, record); err != nil {
			return nil, fmt.Errorf("legacy credential could not be saved; ask Owner to revoke it: %w", err)
		}
	} else if shared.Number(result, "credential_id") < 1 || result["token"] != nil {
		return nil, clientError("activation", "invalid_response")
	}
	return result, nil
}
