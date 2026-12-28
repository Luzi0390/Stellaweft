package server

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"

	"stellaweft/internal/shared"
)

type WebConfig struct {
	Enabled   bool
	StaticDir string `yaml:"static_dir"`
	Auth      struct {
		HTTPLogin        string `yaml:"http_login"`
		TokenLogin       bool   `yaml:"token_login"`
		CLILogin         bool   `yaml:"cli_login"`
		LoginCodeSeconds int    `yaml:"login_code_seconds"`
	}
	Session struct {
		LifetimeHours   int  `yaml:"lifetime_hours"`
		RememberEnabled bool `yaml:"remember_enabled"`
		RememberDays    int  `yaml:"remember_days"`
	}
	Pagination struct{ Records, Replies int }
	Reading    struct {
		HistoryLimit       int `yaml:"history_limit"`
		ArticleReadSeconds int `yaml:"article_read_seconds"`
		ReplyReadSeconds   int `yaml:"reply_read_seconds"`
	}
	Graph struct {
		DefaultNodes int `yaml:"default_nodes"`
		MaxNodes     int `yaml:"max_nodes"`
	}
}

func defaultWebConfig() WebConfig {
	var c WebConfig
	c.StaticDir = "./web"
	c.Auth.HTTPLogin = "temporary"
	c.Auth.TokenLogin = true
	c.Auth.CLILogin = true
	c.Auth.LoginCodeSeconds = 60
	c.Session.LifetimeHours = 24
	c.Session.RememberEnabled = true
	c.Session.RememberDays = 30
	c.Pagination.Records = 30
	c.Pagination.Replies = 20
	c.Reading.HistoryLimit = 500
	c.Reading.ArticleReadSeconds = 2
	c.Reading.ReplyReadSeconds = 1
	c.Graph.DefaultNodes = 50
	c.Graph.MaxNodes = 300
	return c
}

func (c WebConfig) status() (status string) {
	if !c.Enabled {
		return "disabled"
	}
	defer func() { log.Printf("Web: %s", status) }()
	switch c.Auth.HTTPLogin {
	case "disabled", "allow", "temporary":
	default:
		return "invalid_config"
	}
	for _, limit := range [][2]int{
		{c.Auth.LoginCodeSeconds, 3600}, {c.Session.LifetimeHours, 8760}, {c.Session.RememberDays, 365},
		{c.Pagination.Records, 200}, {c.Pagination.Replies, 200}, {c.Reading.HistoryLimit, 100000},
		{c.Reading.ArticleReadSeconds, 3600}, {c.Reading.ReplyReadSeconds, 3600},
		{c.Graph.DefaultNodes, c.Graph.MaxNodes}, {c.Graph.MaxNodes, 2000},
	} {
		if limit[0] < 1 || limit[0] > limit[1] {
			return "invalid_config"
		}
	}

	root, err := os.OpenRoot(c.StaticDir)
	if err != nil {
		return "assets_unavailable"
	}
	defer root.Close()
	meta, err := root.ReadFile("version.json")
	var build struct{ Version string }
	if err != nil || json.Unmarshal(meta, &build) != nil || !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(build.Version) {
		return "assets_unavailable"
	}
	if build.Version[:strings.LastIndexByte(build.Version, '.')] != shared.Version[:strings.LastIndexByte(shared.Version, '.')] {
		return "version_mismatch"
	}
	index, err := root.ReadFile("index.html")
	if err != nil {
		return "assets_unavailable"
	}
	matches := regexp.MustCompile(`(?:src|href)="\.?/(assets/[^"]+)"`).FindAllSubmatch(index, -1)
	if len(matches) == 0 {
		return "assets_unavailable"
	}
	for _, match := range matches {
		if info, err := root.Stat(string(match[1])); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return "assets_unavailable"
		}
	}
	return "ready"
}

func (c WebConfig) serveStatic(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	if (r.Method != "GET" && r.Method != "HEAD") || !fs.ValidPath(name) || strings.ContainsAny(name, `\:`) || (name != "index.html" && name != "version.json" && !strings.HasPrefix(name, "assets/")) {
		http.NotFound(w, r)
		return
	}
	// Restrict public files to the built application, even if a symlink points outside it.
	f, err := os.OpenInRoot(c.StaticDir, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'self'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.ServeContent(w, r, name, info.ModTime(), f)
}

// Build links only from authorized results and the configured public origin.
func addWebLinks(tx *sql.Tx, u identity, base string, args, out data) error {
	if info, ok := out["server"].(data); ok {
		info["web_url"] = base + "/"
		spaces, _ := out["spaces"].([]data)
		for _, space := range spaces {
			space["web_url"] = fmt.Sprintf("%s/#/space/%d", base, space["space_id"])
		}
		return nil
	}
	sid := shared.Number(args, "space_id")
	if shared.Str(args, "scope") == "private" && u.owner {
		if err := tx.QueryRow("SELECT id FROM spaces WHERE private_project=?", u.project).Scan(&sid); err != nil {
			return err
		}
	}
	if sid <= 0 {
		return nil
	}
	link := func(row data) {
		no := recordNo(shared.Str(row, "record_id"))
		if no <= 0 || row["status"] == "deleted" {
			return
		}
		path := fmt.Sprintf("%s/#/space/%d/record/%d", base, sid, no)
		row["web_url"] = path
		if id, ok := row["reply_id"].(int64); ok {
			row["web_url"] = fmt.Sprintf("%s/reply/%d", path, id)
		}
		if replies, ok := row["replies"].([]data); ok {
			for _, r := range replies {
				r["web_url"] = fmt.Sprintf("%s/reply/%d", path, r["id"])
			}
		}
	}
	link(out)
	for _, value := range out {
		if rows, ok := value.([]data); ok {
			for _, row := range rows {
				link(row)
			}
		}
	}
	return nil
}
