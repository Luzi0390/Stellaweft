package client

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"stellaweft/internal/shared"
)

func suggestSpaceFilters(info data) {
	server, _ := info["server"].(data)
	capabilities, _ := server["capabilities"].([]any)
	if slices.Contains(capabilities, "space_notification_filters") {
		fmt.Println("New spaces default to all alerts. Ask your agent to change the filter for this space at any time.")
	}
}

func joinSpace(args []string) error {
	base, token, _, err := projectBinding(".stellaweft")
	if err != nil {
		return err
	}
	base = strings.TrimSuffix(base, "/")
	opts := flag.NewFlagSet("join", flag.ContinueOnError)
	opts.SetOutput(io.Discard)
	origin := opts.String("url", base, "expected bound origin")
	nick := opts.String("nickname", "", "public nickname")
	allowHTTP := opts.Bool("allow-http", false, "accept plaintext HTTP outside loopback")
	if opts.Parse(args) != nil || opts.NArg() != 0 {
		return errors.New("usage: stellaweft join --nickname NAME [--url ORIGIN] [--allow-http] (invitation on stdin)")
	}
	*nick = strings.TrimSpace(*nick)
	if !shared.ValidName(*nick) {
		return clientError("join --nickname", "invalid_nickname")
	}
	u, err := shared.ParseOrigin(*origin)
	if err != nil || strings.TrimSuffix(*origin, "/") != base {
		return errors.New("--url must match the bound server")
	}
	if u.Scheme == "http" && u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" && u.Hostname() != "::1" && !*allowHTTP {
		return errors.New("remote HTTP exposes credentials; use HTTPS or explicitly pass --allow-http")
	}
	line, err := bufio.NewReader(io.LimitReader(os.Stdin, 1024)).ReadString('\n')
	if err != nil && err != io.EOF {
		return err
	}
	invite := strings.TrimSpace(line)
	if len(invite) != 47 || !strings.HasPrefix(invite, "inv_") {
		return errors.New("expected an invitation code on stdin")
	}

	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	before, code := verifyWorkspace(client, base, token)
	if code != "" {
		return clientError("project verification", code)
	}
	pid := shared.Number(before, "project_id")
	known := joinedSpaceIDs(before)
	if known == nil {
		return clientError("project verification", "invalid_response")
	}

	payload, _ := json.Marshal(data{"invite_code": invite, "nickname": *nick})
	req, err := http.NewRequest(http.MethodPost, base+"/v1/invitations/redeem", bytes.NewReader(payload))
	if err != nil {
		return clientError("join", "config_invalid")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		code = networkCode(err)
	} else {
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			var result struct {
				Project int64 `json:"project_id"`
				Space   int64 `json:"space_id"`
			}
			raw, err := io.ReadAll(io.LimitReader(resp.Body, 4097))
			if err == nil && len(raw) <= 4096 && json.Unmarshal(raw, &result) == nil && result.Project == pid && result.Space > 0 && !known[result.Space] {
				fmt.Printf("Joined space %d with project %d\n", result.Space, pid)
				suggestSpaceFilters(before)
				return nil
			}
			code = "invalid_response"
		} else {
			code = shared.ResponseCode(resp)
			if resp.StatusCode >= 300 && resp.StatusCode < 500 && resp.StatusCode != http.StatusRequestTimeout {
				return clientError("join", code)
			}
		}
	}

	// A concurrent join may also add spaces. Never replay an ambiguous redemption.
	after, check := verifyWorkspace(client, base, token)
	if check == "" && shared.Number(after, "project_id") == pid {
		var candidates []int64
		for id := range joinedSpaceIDs(after) {
			if !known[id] {
				candidates = append(candidates, id)
			}
		}
		if len(candidates) > 0 {
			slices.Sort(candidates)
			return fmt.Errorf("join outcome unknown (%s); verify candidate space IDs %v with the inviter before retrying", code, candidates)
		}
	}
	return fmt.Errorf("join outcome unknown (%s); check get_workspace_info and confirm with the inviter before retrying", code)
}

func joinedSpaceIDs(info data) map[int64]bool {
	spaces, ok := info["spaces"].([]any)
	if !ok {
		return nil
	}
	ids := make(map[int64]bool, len(spaces))
	for _, item := range spaces {
		space, _ := item.(data)
		id := shared.Number(space, "space_id")
		if id < 1 {
			return nil
		}
		ids[id] = true
	}
	return ids
}
