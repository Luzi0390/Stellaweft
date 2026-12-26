package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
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

func validBindingToken(s string) bool {
	return strings.HasPrefix(s, "sw_") && len(s) == 46 && !strings.ContainsAny(s, "\x00\r\n \t")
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
	if err != nil || json.Unmarshal(raw, &p) != nil || p.Format != "stellaweft-binding-v1" || !validBindingToken(p.Token) || p.Created.IsZero() || (p.Method != "device" && p.Method != "invitation" && p.Method != "token") {
		return p, errors.New("invalid pending binding")
	}
	canonical, _ := json.Marshal(p)
	if _, err := parseOrigin(p.Origin); err != nil || !bytes.Equal(raw, canonical) {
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

func finishBinding(p pendingBinding, info data) error {
	role := str(info, "role")
	if p.Method == "invitation" && role != "guest" {
		return clientError("expected Guest project", "invalid_response")
	}
	config, err := yaml.Marshal(map[string]any{
		"server_url": p.Origin, "role": role, "notification_limit": defaultNoticeLimit,
		"notification_failure_threshold": defaultFailureThreshold, "notification_failure_cooldown": defaultFailureCooldown.String(),
	})
	if err != nil {
		return err
	}
	// Commit the config last. A retry can complete a matching partial write.
	for _, file := range []struct {
		name string
		body []byte
	}{
		{role + ".token", []byte(p.Token + "\n")}, {"config.yaml", config},
	} {
		path := ".stellaweft/" + file.name
		err = writeBindingFile(path, file.body)
		if errors.Is(err, os.ErrExist) {
			fi, e := os.Lstat(path)
			if e == nil && fi.Mode().IsRegular() && fi.Size() == int64(len(file.body)) {
				if raw, e := os.ReadFile(path); e == nil && bytes.Equal(raw, file.body) {
					continue
				}
			}
			return errors.New("conflicting local binding; keeping existing files")
		}
		if err != nil {
			return err
		}
	}
	if err = clearPending(p); err != nil {
		return err
	}
	fmt.Printf("Bound project %d (%s) in .stellaweft/\n", number(info, "project_id"), role)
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
		return false, clientError("capabilities", responseCode(resp))
	}
	var caps struct {
		Protocol int
		Features []string
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&caps) != nil || caps.Protocol != 1 || caps.Features == nil {
		return false, clientError("capabilities", "invalid_response")
	}
	return slices.Contains(caps.Features, method+"_activation"), nil
}

func activateBinding(client *http.Client, p pendingBinding, fields map[string]string) (data, error) {
	fields["token_digest"] = fmt.Sprintf("%x", digest(p.Token))
	payload, _ := json.Marshal(fields)
	path := "/v1/devices/activate"
	if p.Method == "invitation" {
		path = "/v1/invitations/activate"
	}
	resp, err := client.Post(p.Origin+path, "application/json", bytes.NewReader(payload))
	if err != nil {
		return nil, clientError("activation", networkCode(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		code := responseCode(resp)
		// A rejected code or invalid input rolled back. Never discard the
		// credential on ambiguous proxy errors or a lost success response.
		if resp.StatusCode == 400 && resp.Header.Get("Stellaweft-Error") == code {
			switch code {
			case "invalid_code", "code_expired", "invalid_project", "invalid_nickname", "nickname_taken":
				return nil, errors.Join(clientError("activation", code), clearPending(p))
			}
		}
		return nil, clientError("activation", code)
	}
	var result data
	if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&result) != nil || number(result, "project_id") < 1 || number(result, "credential_id") < 1 || result["token"] != nil {
		return nil, clientError("activation", "invalid_response")
	}
	return result, nil
}
