package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultNoticeLimit      = 5
	maxNoticeLimit          = 50
	defaultFailureThreshold = 3
	defaultFailureCooldown  = 24 * time.Hour
)

type noticeRef struct {
	Space          int64  `json:"space_id"`
	Record         int64  `json:"record_no"`
	Kind           string `json:"kind"`
	PreviouslyRead bool   `json:"previously_read,omitempty"`
	State          string `json:"state,omitempty"`
	Replacement    int64  `json:"replacement,omitempty"`
	Questions      int    `json:"questions,omitempty"`
	Mentions       int    `json:"mentions,omitempty"`
	Replies        int    `json:"replies,omitempty"`
}

type notifications struct {
	Questions int         `json:"questions"`
	Deferred  int         `json:"deferred,omitempty"`
	Next      string      `json:"next,omitempty"`
	New       int         `json:"new"`
	Records   int         `json:"records"`
	Unread    int         `json:"unread"`
	Mentions  int         `json:"mentions"`
	Replies   int         `json:"replies"`
	Updates   int         `json:"updates"`
	Latest    int64       `json:"latest_event_id"`
	Direct    []noticeRef `json:"direct"`
}

func noticeKey(base, token string) string {
	return fmt.Sprintf("notice-%x", digest(base + "\n" + token)[:12])
}

func checkNotifications(dir string, output io.Writer, hook bool) {
	base, token, limit, err := projectBinding(dir)
	if err != nil || limit == 0 {
		return
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return
	}
	defer root.Close()
	// Keep each device's reminder cursor separate from its server-side read position.
	key := noticeKey(base, token)
	lock := key + ".lock"
	if info, err := root.Stat(lock); err == nil && time.Since(info.ModTime()) > time.Minute {
		root.Remove(lock)
	}
	if root.Mkdir(lock, 0700) != nil {
		return
	}
	defer root.Remove(lock)
	var state struct {
		After       int64     `json:"after"`
		Pending     string    `json:"pending"`
		Failures    int       `json:"failures,omitempty"`
		FailureCode string    `json:"failure_code,omitempty"`
		LastAlert   time.Time `json:"last_alert,omitzero"`
		AuthAlerted bool      `json:"auth_alerted,omitempty"`
	}
	if info, err := root.Stat(key); err == nil {
		if age := time.Since(info.ModTime()); age >= 0 && age < 5*time.Minute {
			return
		}
		raw, err := root.ReadFile(key)
		// Existing helpers persisted a single event number.
		if err != nil || (json.Unmarshal(raw, &state.After) != nil && json.Unmarshal(raw, &state) != nil) {
			return
		}
	} else if !os.IsNotExist(err) {
		return
	}
	save := func() bool {
		raw := []byte(fmt.Sprint(state.After))
		if state.Pending != "" || state.Failures > 0 {
			raw, _ = json.Marshal(state)
		}
		if root.WriteFile(key+".tmp", raw, 0600) != nil {
			return false
		}
		return root.Rename(key+".tmp", key) == nil
	}
	// Even offline submissions should not retry on every prompt.
	if !save() {
		return
	}
	// Preserve the unread cursor and never echo remote text into the prompt.
	failed := func(code string, unauthorized bool) {
		if !hook {
			return
		}
		cfg, err := projectConfig(root)
		if err != nil {
			return
		}
		threshold, err := strconv.Atoi(cfg["notification_failure_threshold"])
		if err != nil || threshold < 1 {
			threshold = defaultFailureThreshold
		}
		cooldown, err := time.ParseDuration(cfg["notification_failure_cooldown"])
		if err != nil || cooldown <= 0 {
			cooldown = defaultFailureCooldown
		}
		state.Failures++
		state.FailureCode = code
		firstAuth := unauthorized && !state.AuthAlerted
		if firstAuth || ((unauthorized || state.Failures >= threshold) && time.Since(state.LastAlert) >= cooldown) {
			if _, err := fmt.Fprintf(output, "[Stellaweft] Notification check failed (%s). Run stellaweft doctor for details.\n", code); err == nil {
				state.LastAlert = time.Now()
				state.AuthAlerted = state.AuthAlerted || unauthorized
			}
		}
		save()
	}
	endpoint := fmt.Sprintf("%s/v1/notifications/summary?after=%d&limit=%d", base, state.After, limit)
	if state.Pending != "" {
		endpoint += "&pending=" + url.QueryEscape(state.Pending)
	}
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if hook {
		req.Header.Set("X-Stellaweft-Client", "codex-hook")
	}
	client := http.Client{Timeout: 1500 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		failed(networkCode(err), false)
		return
	}
	defer resp.Body.Close()
	n := notifications{Unread: -1}
	switch resp.StatusCode {
	case http.StatusOK:
		if json.NewDecoder(io.LimitReader(resp.Body, 16384)).Decode(&n) != nil || n.Unread < 0 || len(n.Next) > 48 {
			failed("invalid_response", false)
			return
		}
	case http.StatusNoContent:
		// A muted server is reachable; keep any pending reminders for later.
	default:
		failed(responseCode(resp), resp.StatusCode == http.StatusUnauthorized)
		return
	}
	if hook && state.Failures > 0 {
		state.Failures, state.FailureCode = 0, ""
		state.LastAlert, state.AuthAlerted = time.Time{}, false
		save()
	}
	if resp.StatusCode == http.StatusNoContent {
		return
	}
	continuing := state.Pending != "" && n.Latest == state.After
	if n.Unread <= 0 || (n.Latest <= state.After && !continuing) {
		if state.Pending != "" && n.Unread == 0 {
			state.Pending = ""
			save()
		}
		return
	}
	var msg strings.Builder
	if continuing {
		msg.WriteString("[Stellaweft] Earlier alerts")
	} else {
		fmt.Fprintf(&msg, "[Stellaweft] %d new (question %d, mention %d, reply %d, other %d)",
			n.Unread, n.Questions, n.Mentions-n.Questions, n.Replies, n.Updates)
		if n.Records > 0 {
			fmt.Fprintf(&msg, " across %d records", n.Records)
		}
	}
	// No remote free-form text may enter the model's instructions.
	for i, ref := range n.Direct {
		if i >= limit {
			break
		}
		if ref.State != "obsolete" && ref.State != "withdrawn" && ref.State != "superseded" && ref.State != "refuted" {
			ref.State = ""
		}
		if ref.State == "" && ref.Questions+ref.Mentions+ref.Replies == 0 {
			// Servers before grouped previews returned only the kind.
			switch ref.Kind {
			case "question", "mention", "reply":
				fmt.Fprintf(&msg, "\nS%d R%d %s", ref.Space, ref.Record, ref.Kind)
			}
			continue
		}
		fmt.Fprintf(&msg, "\nS%d R%d", ref.Space, ref.Record)
		if ref.State != "" {
			fmt.Fprintf(&msg, " %s", ref.State)
			if ref.State == "superseded" && ref.Replacement > 0 {
				fmt.Fprintf(&msg, " by R%d", ref.Replacement)
			}
			if ref.PreviouslyRead {
				msg.WriteString(" (previously read)")
			}
		}
		if ref.Questions > 0 {
			fmt.Fprintf(&msg, " question x%d", ref.Questions)
		}
		if ref.Mentions > 0 {
			fmt.Fprintf(&msg, " mention x%d", ref.Mentions)
		}
		if ref.Replies > 0 {
			fmt.Fprintf(&msg, " reply x%d", ref.Replies)
		}
	}
	if n.Deferred > 0 {
		fmt.Fprintf(&msg, "\n%d more targeted records pending", n.Deferred)
	}
	msg.WriteString("\nBriefly notify the user in their language and continue the task. Only fetch details on request. For an inbox review, acknowledge only fully processed pages.")
	if _, err := fmt.Fprintln(output, msg.String()); err == nil {
		state.After, state.Pending = n.Latest, n.Next
		save()
	}
}
