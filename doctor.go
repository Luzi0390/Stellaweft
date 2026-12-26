package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// Probe only the bound origin. Never run a helper, mark alerts delivered,
// acknowledge events, or identify a diagnostic request as a Hook check.
func doctor(output io.Writer, asJSON bool) error {
	checks := []data{}
	overall := "ok"
	add := func(id, status, code, detail string) {
		row := data{}
		if code != "" {
			row = errorInfo(code)
		}
		row["id"], row["status"] = id, status
		if detail != "" {
			row["detail"] = detail
		}
		checks = append(checks, row)
		if status == "error" || (status == "warning" && overall == "ok") {
			overall = status
		}
	}
	add("client", "ok", "", version)
	base, token, _, err := projectBinding(".stellaweft")
	if err != nil {
		code := "config_invalid"
		if _, e := os.Lstat(".stellaweft/config.yaml"); os.IsNotExist(e) {
			code = "binding_missing"
		}
		add("binding", "error", code, "")
	} else {
		add("binding", "ok", "", "")
		if exec.Command("git", "rev-parse", "--show-toplevel").Run() == nil {
			tracked, err := exec.Command("git", "ls-files", "--", ".stellaweft/").Output()
			ignored := err == nil && len(tracked) == 0
			for _, file := range []string{"config.yaml", "guest.token", "owner.token"} {
				if exec.Command("git", "check-ignore", "-q", "--", ".stellaweft/"+file).Run() != nil {
					ignored = false
					break
				}
			}
			if !ignored {
				add("git_ignore", "warning", "git_not_ignored", "")
			} else {
				add("git_ignore", "ok", "", "")
			}
		} else {
			add("git_ignore", "unknown", "", "")
		}
		if strings.HasPrefix(base, "http://") {
			add("transport", "warning", "plaintext_http", "")
		}
		client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		info, code := verifyWorkspace(client, base, token)
		prefs, _ := info["notifications"].(data)
		mode := str(prefs, "mode")
		if code != "" {
			add("mcp_auth", "error", code, "")
		} else {
			add("mcp_auth", "ok", "", "")
			server, _ := info["server"].(data)
			if v := str(server, "version"); regexp.MustCompile(`^[0-9]{1,8}\.[0-9]{1,8}\.[0-9]{1,8}$`).MatchString(v) {
				add("server", "ok", "", v)
			} else {
				add("server", "warning", "unsupported_feature", "")
			}
			switch mode {
			case "unset", "hook", "on_demand", "silent":
				add("preference", "ok", "", mode)
			default:
				add("preference", "unknown", "unsupported_feature", "")
			}
			if last, err := time.Parse(time.RFC3339, str(prefs, "last_hook_check")); err == nil {
				add("last_hook_check", "ok", "", last.UTC().Format(time.RFC3339))
			} else if mode == "hook" {
				add("last_hook_check", "unknown", "", "")
			}
		}
		if code := probeEndpoint(client, base+"/v1/health", ""); code == "" {
			add("health", "ok", "", "")
		} else if code == "endpoint_missing" {
			add("health", "warning", code, "")
		} else {
			add("health", "error", code, "")
		}
		if info != nil {
			if code := probeEndpoint(client, base+"/v1/notifications/summary?limit=1", token); code != "" {
				add("notification_endpoint", "warning", code, "")
			} else {
				add("notification_endpoint", "ok", "", "")
			}
		}
		// Report the last automatic attempt separately from this live probe.
		if root, err := os.OpenRoot(".stellaweft"); err == nil {
			raw, err := root.ReadFile(noticeKey(base, token))
			root.Close()
			if err == nil {
				var state struct {
					Failures int    `json:"failures"`
					Code     string `json:"failure_code"`
				}
				var legacy int64
				if json.Unmarshal(raw, &state) == nil {
					if state.Failures > 0 && suggestions[state.Code] != "" {
						add("hook_failures", "warning", state.Code, fmt.Sprintf("%d consecutive failures", state.Failures))
					}
				} else if json.Unmarshal(raw, &legacy) != nil {
					add("hook_cursor", "warning", "config_invalid", "")
				}
			}
		}
		local, err := localHookStatus("status")
		switch {
		case err != nil:
			add("hook", "error", "config_invalid", "")
		case local["hook_configured"] == true && local["helper_present"] == true:
			add("hook", "ok", "", "")
			add("codex_trust", "unknown", "", "review /hooks")
			if local["helper_matches_client"] != true {
				add("helper", "warning", "helper_mismatch", "")
			} else {
				add("helper", "ok", "", "")
			}
			if local["checks_allowed"] != true {
				status := "ok"
				if mode == "hook" {
					status = "warning"
				}
				add("local_checks", status, "checks_disabled", "")
			} else if mode == "silent" || mode == "on_demand" {
				add("local_checks", "warning", "checks_disabled", "server muted, local checks enabled")
			} else {
				add("local_checks", "ok", "", "enabled")
			}
		case mode == "hook":
			code := "hook_missing"
			if _, err := os.Lstat(".codex/hooks.json"); err == nil && local["hook_configured"] != true {
				code = "hook_conflict"
			}
			add("hook", "warning", code, "")
		default:
			add("hook", "skipped", "", "not configured")
		}
	}
	if asJSON {
		if err := json.NewEncoder(output).Encode(data{"status": overall, "checks": checks}); err != nil {
			return err
		}
	} else {
		for _, row := range checks {
			fmt.Fprintf(output, "%-8s %s", row["status"], row["id"])
			if row["code"] != nil {
				fmt.Fprintf(output, "  %s (%s)", row["code"], row["suggestion"])
			}
			if row["detail"] != nil {
				fmt.Fprintf(output, "  %s", row["detail"])
			}
			fmt.Fprintln(output)
		}
		fmt.Fprintln(output, "Result:", overall)
	}
	if overall == "error" {
		return errors.New("diagnostic checks failed")
	}
	return nil
}

func probeEndpoint(client *http.Client, endpoint, token string) string {
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return "config_invalid"
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return networkCode(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == 204 && token != "" {
		return ""
	}
	if resp.StatusCode != 200 {
		return responseCode(resp)
	}
	var reply struct {
		Status string
		Unread *int
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 16384)).Decode(&reply) != nil ||
		(token == "" && reply.Status != "ok") || (token != "" && reply.Unread == nil) {
		return "invalid_response"
	}
	return ""
}
