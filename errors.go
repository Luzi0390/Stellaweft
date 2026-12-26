package main

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Only local identifiers may guide recovery. Never surface proxy bodies as advice.
var suggestions = map[string]string{
	"connection_refused": "check_server", "request_timeout": "retry_later", "dns_failed": "check_address",
	"network_error": "check_network", "tls_untrusted": "check_certificate", "redirect_blocked": "check_address",
	"unauthorized": "check_credential", "forbidden": "check_permissions",
	"invalid_host": "check_proxy", "invalid_origin": "check_proxy", "endpoint_missing": "check_proxy",
	"server_error": "contact_owner", "storage_error": "contact_owner", "rate_limited": "retry_later",
	"invalid_response": "check_server", "invalid_request": "check_arguments", "method_not_allowed": "check_arguments",
	"invalid_limit": "check_arguments", "invalid_cursor": "restart_page", "invalid_position": "fetch_updates",
	"invalid_code": "check_code", "code_expired": "request_new_code", "nickname_taken": "choose_nickname",
	"invalid_nickname": "choose_nickname", "invalid_name": "check_arguments", "invalid_project": "check_arguments",
	"invalid_space": "check_arguments", "owner_project_required": "check_permissions", "already_exists": "check_existing",
	"scope_required": "select_scope", "unavailable": "check_scope", "record_unavailable": "check_scope",
	"topic_unavailable": "check_scope", "unknown_member": "check_scope", "invalid_reference": "check_scope",
	"confirmation_required": "ask_user", "sensitive_content": "redact_locally", "reply_too_long": "shorten_reply",
	"not_question": "check_arguments", "missing_status": "check_arguments", "invalid_type": "check_arguments",
	"unknown_action": "check_arguments", "unsupported_feature": "check_version",
	"binding_pending": "resume_binding", "binding_incomplete": "check_binding", "binding_conflict": "check_binding",
	"binding_missing": "bind_project", "config_invalid": "check_config", "helper_mismatch": "check_client",
	"hook_conflict": "review_hooks", "hook_missing": "review_hooks", "checks_disabled": "check_preferences",
	"git_not_ignored": "check_gitignore", "plaintext_http": "use_https",
}

func retryable(code string) bool {
	return code == "request_timeout" || code == "rate_limited" || code == "network_error" || code == "connection_refused" || code == "server_error"
}

func errorInfo(code string) data {
	return data{"code": code, "retryable": retryable(code), "suggestion": suggestions[code]}
}

func toolError(code string) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: code}}}, errorInfo(code), nil
}

func httpError(w http.ResponseWriter, code string, status int) {
	w.Header().Set("Stellaweft-Error", code)
	w.Header().Set("Stellaweft-Retryable", strconv.FormatBool(retryable(code)))
	w.Header().Set("Stellaweft-Suggestion", suggestions[code])
	body := code
	switch code {
	case "invalid_host", "invalid_origin", "invalid_limit", "invalid_cursor":
		body = strings.ReplaceAll(code, "_", " ")
	case "method_not_allowed":
		body = w.Header().Get("Allow") + " required"
	case "unauthorized":
		if w.Header().Get("WWW-Authenticate") == "Bearer" {
			body = "project credential required"
		}
	}
	http.Error(w, body, status)
}

func networkCode(err error) string {
	var timeout net.Error
	var cert *tls.CertificateVerificationError
	var dns *net.DNSError
	switch {
	case errors.As(err, &cert):
		return "tls_untrusted"
	case errors.As(err, &timeout) && timeout.Timeout():
		return "request_timeout"
	case errors.As(err, &dns):
		return "dns_failed"
	case errors.Is(err, syscall.ECONNREFUSED) || (runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(10061))):
		return "connection_refused"
	default:
		return "network_error"
	}
}

// Recognize old plain-text responses as well as new headers. HTTP status wins
// over untrusted text on authentication failures, redirects and proxy errors.
func responseCode(resp *http.Response) string {
	switch resp.StatusCode {
	case 400, 403:
		code := resp.Header.Get("Stellaweft-Error")
		if code == "" {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 128))
			code = strings.TrimSpace(string(body))
		}
		if resp.StatusCode == 403 {
			switch code {
			case "invalid_host", "invalid host":
				return "invalid_host"
			case "invalid_origin", "invalid origin":
				return "invalid_origin"
			default:
				return "forbidden"
			}
		}
		if suggestions[code] != "" {
			return code
		}
		return "invalid_request"
	case 401:
		return "unauthorized"
	case 404:
		return "endpoint_missing"
	case 405:
		return "method_not_allowed"
	case 408, 504:
		return "request_timeout"
	case 429:
		return "rate_limited"
	}
	if resp.StatusCode == 500 && resp.Header.Get("Stellaweft-Error") == "storage_error" {
		return "storage_error"
	}
	if resp.StatusCode >= 500 {
		return "server_error"
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return "redirect_blocked"
	}
	return "invalid_response"
}

func clientError(stage, code string) error {
	return fmt.Errorf("%s: %s (suggestion=%s, retryable=%t)", stage, code, suggestions[code], retryable(code))
}
