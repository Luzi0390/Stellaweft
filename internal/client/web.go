package client

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"stellaweft/internal/shared"
)

func openWeb(args []string, out io.Writer) error {
	opts := flag.NewFlagSet("web", flag.ContinueOnError)
	opts.SetOutput(io.Discard)
	status := opts.Bool("status", false, "check availability without sending credentials")
	asJSON := opts.Bool("json", false, "machine-readable status")
	link := opts.Bool("link", false, "print a private, short-lived login link")
	sid := opts.Int64("space", 0, "space ID")
	record := opts.String("record", "", "record number, e.g. R128")
	graph := opts.Bool("graph", false, "open the graph")
	allowHTTP := opts.Bool("allow-http", false, "allow plaintext HTTP outside loopback")
	if opts.Parse(args) != nil || opts.NArg() != 0 || *sid < 0 || *graph && *record != "" || (*graph || *record != "") && *sid == 0 || *asJSON && !*status || *status && (*link || *sid != 0) {
		return errors.New("usage: web [--space ID [--record R123 | --graph]] [--link] [--allow-http] or web --status [--json]")
	}
	next := "/home"
	if *sid > 0 {
		next = fmt.Sprintf("/space/%d", *sid)
		if *graph {
			next += "/graph"
		}
		if *record != "" {
			n, e := strconv.ParseInt(strings.TrimPrefix(*record, "R"), 10, 64)
			if e != nil || n <= 0 || fmt.Sprintf("R%d", n) != *record {
				return errors.New("expected a record number such as R128")
			}
			next += fmt.Sprintf("/record/%d", n)
		}
	}
	base, token, _, err := projectBinding(".stellaweft")
	if err != nil {
		return err
	}
	base = strings.TrimSuffix(base, "/")
	u, err := shared.ParseOrigin(base)
	if err != nil {
		return err
	}
	if !*status && u.Scheme == "http" && u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" && u.Hostname() != "::1" && !*allowHTTP {
		return errors.New("remote HTTP exposes credentials; use HTTPS or explicitly pass --allow-http")
	}
	client := &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var health struct {
		Web string `json:"web"`
	}
	resp, err := client.Get(base + "/v1/health")
	if err != nil {
		return clientError("web", networkCode(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return clientError("web", shared.ResponseCode(resp))
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&health) != nil {
		return clientError("web", "invalid_response")
	}
	switch health.Web {
	case "ready", "disabled", "version_mismatch", "assets_unavailable", "invalid_config":
	default:
		health.Web = "unavailable"
	}
	if *status {
		if *asJSON {
			return json.NewEncoder(out).Encode(health)
		}
		fmt.Fprintln(out, "Web:", health.Web)
		return nil
	}
	if health.Web != "ready" {
		return fmt.Errorf("Web: %s; check the server configuration and Web assets", health.Web)
	}
	req, err := http.NewRequest("POST", base+"/v1/web/login-code", nil)
	if err != nil {
		return errors.New("invalid web origin")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err = client.Do(req)
	if err != nil {
		return clientError("web", networkCode(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return clientError("web", shared.ResponseCode(resp))
	}
	var result struct{ Code string }
	if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&result) != nil || !strings.HasPrefix(result.Code, "web_") {
		return clientError("web", "invalid_response")
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(result.Code[4:])
	if err != nil || len(raw) != 32 {
		return clientError("web", "invalid_response")
	}
	address := base + "/#login=" + url.QueryEscape(result.Code) + "&next=" + url.QueryEscape(next)
	if *link {
		_, err = fmt.Fprintln(out, address)
		return err
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", address)
	case "darwin":
		cmd = exec.Command("open", address)
	default:
		cmd = exec.Command("xdg-open", address)
	}
	if err = cmd.Run(); err != nil {
		return errors.New("could not open the browser; request web --link explicitly for a private one-time link")
	}
	return nil
}
