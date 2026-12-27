package client

import (
	"encoding/json"
	"errors"
	"fmt"
	goversion "go/version"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"stellaweft/internal/shared"
)

// Inspect local state first. Pending credentials must never be probed by doctor.
func inspectBinding() (string, string) {
	const dir = ".stellaweft"
	fi, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return "binding_missing", "unbound"
	}
	if err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return "binding_conflict", "conflict"
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "binding_conflict", "conflict"
	}
	var pending, config, owner, guest, other bool
	for _, entry := range entries {
		switch entry.Name() {
		case "pending":
			pending = true
		case "config.yaml", "owner.token", "guest.token":
			if !entry.Type().IsRegular() {
				return "binding_conflict", "conflict"
			}
			switch entry.Name() {
			case "config.yaml":
				config = true
			case "owner.token":
				owner = true
			case "guest.token":
				guest = true
			}
		case "stellaweft", "stellaweft.exe", "stellaweft-client", "stellaweft-client.exe", "stellaweft-client.previous", "stellaweft-client.previous.sha256", "stellaweft-client.exe.previous", "stellaweft-client.exe.previous.sha256":
			if !entry.Type().IsRegular() {
				return "binding_conflict", "conflict"
			}
		default:
			other = true
		}
	}
	if owner && guest {
		return "binding_conflict", "conflict"
	}
	if pending {
		p, err := readPending()
		if err != nil || other || config && !(owner || guest) {
			return "binding_conflict", "conflict"
		}
		if owner || guest {
			path := dir + "/guest.token"
			if owner {
				path = dir + "/owner.token"
			}
			raw, err := os.ReadFile(path)
			if err != nil || string(raw) != p.Token+"\n" {
				return "binding_conflict", "conflict"
			}
		}
		detail := "pending; confirm the original server before bind --resume --url ORIGIN"
		if time.Since(p.Created) >= 24*time.Hour {
			detail += "; verify the project again before --confirm-stale"
		}
		return "binding_pending", detail
	}
	if !config && !owner && !guest {
		if other {
			return "binding_conflict", "conflict"
		}
		return "binding_missing", "unbound"
	}
	if !config || !(owner || guest) {
		return "binding_incomplete", "incomplete"
	}
	return "", "bound"
}

// A version warning never disables an operation. Check the required capability
// at the point of use, including when an older server has no version policy.
func clientCompatibility(current string, info data) (data, string) {
	result := data{
		"current": current, "minimum": "", "recommended": "", "status": "unknown",
		"upgrade_required": false, "upgrade_recommended": false,
	}
	server, _ := info["server"].(data)
	policy, _ := server["client"].(data)
	minimum, recommended := shared.Str(policy, "minimum_version"), shared.Str(policy, "recommended_version")
	if len(minimum) > 26 || len(recommended) > 26 ||
		!stableClientVersion.MatchString(minimum) || !stableClientVersion.MatchString(recommended) ||
		goversion.Compare("go"+minimum, "go"+recommended) > 0 {
		return result, ""
	}
	result["minimum"], result["recommended"] = minimum, recommended
	if goversion.Compare("go"+current, "go"+minimum) < 0 {
		result["status"], result["upgrade_required"] = "below_minimum", true
		return result, "Below minimum client version " + minimum + ". Check support for the requested operation."
	}
	result["status"] = "compatible"
	if goversion.Compare("go"+current, "go"+recommended) < 0 {
		result["upgrade_recommended"] = true
		return result, "Optional client update to " + recommended + ". Run update --check to see available releases."
	}
	return result, ""
}

// Probe only the bound origin. Never run a helper, mark alerts delivered,
// acknowledge events, or identify a diagnostic request as a Hook check.
func doctor(output io.Writer, asJSON bool) error {
	checks := []data{}
	compatibility, _ := clientCompatibility(version, nil)
	overall := "ok"
	add := func(id, status, code, detail string) {
		row := data{}
		if code != "" {
			row = shared.ErrorInfo(code)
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
	bindingCode, detail := inspectBinding()
	if bindingCode != "" {
		add("binding", "error", bindingCode, detail)
	} else if base, token, _, err := projectBinding(".stellaweft"); err != nil {
		add("binding", "error", "config_invalid", "incomplete")
	} else {
		add("binding", "ok", "", "bound")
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
		mode := shared.Str(prefs, "mode")
		if code != "" {
			add("mcp_auth", "error", code, "")
		} else {
			add("mcp_auth", "ok", "", "")
			server, _ := info["server"].(data)
			if v := shared.Str(server, "version"); regexp.MustCompile(`^[0-9]{1,8}\.[0-9]{1,8}\.[0-9]{1,8}$`).MatchString(v) {
				add("server", "ok", "", v)
			} else {
				add("server", "warning", "unsupported_feature", "")
			}
			var hint string
			compatibility, hint = clientCompatibility(version, info)
			switch {
			case hint != "":
				add("compatibility", "warning", "", hint)
			case compatibility["status"] == "unknown":
				add("compatibility", "unknown", "", "")
			default:
				add("compatibility", "ok", "", "")
			}
			switch mode {
			case "unset", "hook", "on_demand", "silent":
				add("preference", "ok", "", mode)
			default:
				add("preference", "unknown", "unsupported_feature", "")
			}
			if last, err := time.Parse(time.RFC3339, shared.Str(prefs, "last_hook_check")); err == nil {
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
					if state.Failures > 0 && shared.Suggestions[state.Code] != "" {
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
		if err := json.NewEncoder(output).Encode(data{"status": overall, "checks": checks, "compatibility": compatibility}); err != nil {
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
		return shared.ResponseCode(resp)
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
