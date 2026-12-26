package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

//go:embed VERSION
var versionFile string

var version = strings.TrimSpace(versionFile)

const defaultUpdatesPageSize = 10
const configFile = "stellaweft.yaml"
const defaultConfig = `server:
  host: "127.0.0.1"
  port: 8080
  updates_page_size: 10
  public_url: ""
  allowed_hosts: ["localhost", "127.0.0.1"]
  tls:
    enabled: true
    cert: "./certs/server.crt"
    key: "./certs/server.key"
storage:
  path: "./data/stellaweft.db"
`

type config struct {
	Server struct {
		UpdatesPageSize int `yaml:"updates_page_size"`
		Host            string
		Port            int
		PublicURL       string   `yaml:"public_url"`
		AllowedHosts    []string `yaml:"allowed_hosts"`
		TLS             struct {
			Enabled   bool
			Cert, Key string
		}
	}
	Storage struct{ Path string }
}

func loadConfig() (config, error) {
	var c config
	c.Server.TLS.Enabled = true
	c.Server.UpdatesPageSize = defaultUpdatesPageSize
	f, err := os.Open(configFile)
	if err != nil {
		return c, err
	}
	defer f.Close()
	d := yaml.NewDecoder(f)
	d.KnownFields(true)
	if err = d.Decode(&c); err != nil {
		return c, err
	}
	if c.Server.UpdatesPageSize < 1 || c.Server.UpdatesPageSize > 100 {
		return c, errors.New("server.updates_page_size must be between 1 and 100")
	}
	if c.Server.Host == "" || c.Server.Port <= 0 || c.Server.Port > 65535 || len(c.Server.AllowedHosts) == 0 || c.Storage.Path == "" {
		return c, errors.New("invalid server or storage configuration")
	}
	if c.Server.PublicURL != "" {
		if _, err := parseOrigin(c.Server.PublicURL); err != nil {
			return c, err
		}
		c.Server.PublicURL = strings.TrimSuffix(c.Server.PublicURL, "/")
	}
	return c, nil
}

func parseOrigin(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#") || strings.HasSuffix(u.Host, ":") || (u.Path != "" && u.Path != "/") || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("public_url must be an HTTP(S) origin without credentials, path, query or fragment")
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return nil, errors.New("invalid public port")
		}
	}
	return u, nil
}

func writeNew(path, content string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(content)
	return errors.Join(err, f.Close())
}

func localDir(name string) error {
	info, err := os.Lstat(name)
	if os.IsNotExist(err) {
		return os.Mkdir(name, 0700)
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s must be a local directory", name)
	}
	return nil
}

// Quick setup never modifies an existing instance or reissues its credentials.
func setupOwner(args []string, compose bool) error {
	opts := flag.NewFlagSet("start", flag.ContinueOnError)
	project := opts.String("project", "Stellaweft", "initial Owner project")
	public := opts.String("public-url", "", "external origin for invitations")
	allowHTTP := opts.Bool("allow-http", false, "expose HTTP on all interfaces with an explicit http:// origin")
	if err := opts.Parse(args); err != nil {
		return err
	}
	*project = strings.TrimSpace(*project)
	if opts.NArg() != 0 || !validName(*project) {
		return errors.New("expected --project NAME, --public-url URL or --allow-http")
	}
	var cfg config
	s := &cfg.Server
	s.UpdatesPageSize = defaultUpdatesPageSize
	s.Host, s.Port = "127.0.0.1", 38193
	s.AllowedHosts = []string{"localhost", "127.0.0.1"}
	cfg.Storage.Path = "./data/stellaweft.db"
	if *public != "" {
		u, err := parseOrigin(*public)
		if err != nil {
			return err
		}
		s.PublicURL = strings.TrimSuffix(*public, "/")
		if u.Scheme == "http" {
			if !*allowHTTP {
				return errors.New("direct HTTP exposes credentials and requires --allow-http")
			}
			s.Host = "0.0.0.0"
			s.AllowedHosts = append(s.AllowedHosts, strings.ToLower(u.Hostname()))
		}
	}
	if *allowHTTP && s.Host != "0.0.0.0" {
		return errors.New("--allow-http requires --public-url http://HOST:PORT")
	}
	bind := s.Host
	path := configFile
	if compose {
		s.Host = "0.0.0.0" // Compose controls host publication
		path = "data/stellaweft.docker.yaml"
	}
	if _, err := os.Stat(path); err == nil {
		if len(args) != 0 || compose {
			return fmt.Errorf("existing configuration %s: start without setup flags or edit the file", path)
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	for _, name := range []string{cfg.Storage.Path, "data/admin.token", "data/owner.token", "credentials/admin.token", "credentials/owner.token"} {
		if _, err := os.Lstat(name); !os.IsNotExist(err) {
			return fmt.Errorf("refusing to initialize over %s; check existing configuration", name)
		}
	}
	raw, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	for _, dir := range []string{"data", "credentials", "backups", "logs"} {
		if err := localDir(dir); err != nil {
			return err
		}
	}
	if err := writeNew(path, string(raw)); err != nil {
		return err
	}
	db, err := openStore(cfg.Storage.Path, true)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(schema); err != nil {
		return err
	}
	admin, err := issue(tx, nil)
	if err != nil {
		return err
	}
	pid, err := createProject(tx, *project, true)
	if err != nil {
		return err
	}
	owner, err := issue(tx, pid)
	if err != nil {
		return err
	}
	if err := writeNew("credentials/admin.token", admin+"\n"); err != nil {
		return err
	}
	if err := writeNew("credentials/owner.token", owner+"\n"); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	log.Printf("Owner project %q ready. Keep credentials/admin.token private. For another device, request a one-time code with owner-code.", *project)
	if compose {
		fmt.Println(bind)
	}
	return nil
}

func main() {
	if exe, err := os.Executable(); err == nil {
		switch strings.TrimSuffix(filepath.Base(exe), ".exe") {
		case "stellaweft-notify":
			checkNotifications(filepath.Dir(exe), os.Stdout, true)
			return
		case "stellaweft-headers":
			if err := codexHeaders(filepath.Dir(exe)); err != nil {
				log.Fatal(err)
			}
			return
		}
	}
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	usage := errors.New("usage: stellaweft version | doctor [--json] | start [--project NAME] [--public-url URL] [--allow-http] | owner-code | bind [--url ORIGIN] [--token-file FILE|- | --device-code | --invite --nickname NAME --project NAME | --resume [--confirm-stale] | --cancel [--local-only]] [--legacy] [--allow-http] | join --nickname NAME [--url ORIGIN] [--allow-http] | codex-setup [--notifications] | notifications enable|disable|status | notify | codex | init | serve | project NAME | devices | revoke DEVICE_ID | recover PROJECT_ID | recover admin | backup [FILE]")
	if len(args) == 0 {
		return usage
	}
	switch args[0] {
	case "doctor":
		if len(args) > 2 || (len(args) == 2 && args[1] != "--json") {
			return usage
		}
		return doctor(os.Stdout, len(args) == 2)
	case "version":
		if len(args) != 1 {
			return usage
		}
		fmt.Println(version)
		return nil
	case "join":
		return joinSpace(args[1:])
	case "bind":
		return bindProject(args[1:])
	case "notifications":
		if len(args) != 2 || (args[1] != "enable" && args[1] != "disable" && args[1] != "status") {
			return usage
		}
		return localNotifications(args[1], os.Stdout)
	case "notify":
		if len(args) != 1 {
			return usage
		}
		checkNotifications(".stellaweft", os.Stdout, false)
		return nil
	case "codex-setup":
		if len(args) == 2 && args[1] == "--notifications" {
			return setupCodex(true)
		}
		if len(args) != 1 {
			return usage
		}
		return setupCodex(false)
	case "codex":
		if len(args) != 1 {
			return usage
		}
		return launchCodex()
	case "start":
		if err := setupOwner(args[1:], false); err != nil {
			return err
		}
		args = []string{"serve"}
	case "setup-compose":
		return setupOwner(args[1:], true)
	}
	initDB := args[0] == "init"
	if initDB {
		if _, err := os.Stat("data/stellaweft.db"); !os.IsNotExist(err) {
			return errors.New("data/stellaweft.db already exists")
		}
		if err := writeNew(configFile, defaultConfig); err != nil {
			return err
		}
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	if initDB {
		if err = os.MkdirAll(filepath.Dir(cfg.Storage.Path), 0700); err != nil {
			return err
		}
	} else if _, err = os.Stat(cfg.Storage.Path); err != nil {
		return err
	}
	db, err := openStore(cfg.Storage.Path, initDB)
	if err != nil {
		return err
	}
	defer db.Close()
	if args[0] == "serve" {
		// Older instances may have a read-only working directory and log to stderr.
		if _, err := os.Lstat("logs"); err == nil {
			if err := localDir("logs"); err != nil {
				return err
			}
			root, err := os.OpenRoot("logs")
			if err != nil {
				return err
			}
			defer root.Close()
			file, err := root.OpenFile("stellaweft.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			defer file.Close()
			previous := log.Writer()
			log.SetOutput(io.MultiWriter(previous, file))
			defer log.SetOutput(previous)
		}
		if err := upgradeStore(db); err != nil {
			return err
		}
		s := cfg.Server
		srv := http.Server{
			Addr:              net.JoinHostPort(s.Host, strconv.Itoa(s.Port)),
			Handler:           handler(db, s.AllowedHosts, s.PublicURL, s.UpdatesPageSize),
			ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second,
			WriteTimeout: 60 * time.Second, IdleTimeout: 90 * time.Second,
		}
		if s.TLS.Enabled {
			log.Printf("HTTPS MCP: https://%s/mcp", srv.Addr)
			return srv.ListenAndServeTLS(s.TLS.Cert, s.TLS.Key)
		}
		log.Printf("HTTP MCP: http://%s/mcp. WARNING: tokens and content travel in plaintext.", srv.Addr)
		return srv.ListenAndServe()
	}
	if args[0] == "backup" && len(args) <= 2 {
		name := time.Now().UTC().Format("20060102-150405.000000000") + ".db"
		if len(args) == 2 {
			name = args[1]
		}
		if name == "" || strings.ContainsAny(name, "?#") || strings.HasPrefix(name, "file:") {
			return errors.New("invalid backup name")
		}
		if filepath.Base(name) == name {
			if err := localDir("backups"); err != nil {
				return err
			}
			name = filepath.Join("backups", name)
		}
		// Preserve explicit paths inside the deployment, including /app/data in Compose.
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		parent, err := filepath.EvalSymlinks(filepath.Dir(name))
		if err != nil {
			return err
		}
		target, err := filepath.Abs(filepath.Join(parent, filepath.Base(name)))
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(cwd, target)
		if err != nil || !filepath.IsLocal(rel) {
			return errors.New("backup must stay in the deployment directory")
		}
		if _, err = os.Lstat(target); !os.IsNotExist(err) {
			return errors.New("backup path must be new")
		}
		_, err = db.Exec("VACUUM INTO ?", target)
		if err == nil {
			fmt.Println(rel)
		}
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var out any
	var token string
	switch {
	case initDB:
		if _, err = tx.Exec(schema); err == nil {
			token, err = issue(tx, nil)
		}
	case args[0] == "project" && len(args) == 2:
		var pid int64
		pid, err = createProject(tx, strings.TrimSpace(args[1]), true)
		if err == nil {
			token, err = issue(tx, pid)
		}
	case args[0] == "owner-code" && len(args) == 1:
		raw, e := os.ReadFile("credentials/owner.token")
		if e != nil {
			return e
		}
		owner, e := authenticate(tx, strings.TrimSpace(string(raw)))
		if e != nil || !owner.owner {
			return errors.New("an active Owner credential is required")
		}
		code, e := makeCode(tx, owner, 0)
		if e != nil {
			return e
		}
		origin := cfg.Server.PublicURL
		if origin == "" {
			origin = "[请填写已核实的服务根地址]"
		}
		token = fmt.Sprintf(`Stellaweft Owner 设备绑定（仅本人使用，授予整个项目权限）
服务根地址：%s
项目 ID：%d
一次性设备码：%s
截止：%s
先核实地址和项目。用 stellaweft bind --url <服务根地址> --device-code 从标准输入读取设备码。
公网 HTTP 须先确认风险再加 --allow-http。不要显示令牌。
执行 stellaweft codex-setup，重新打开受信任项目后用 get_workspace_info 核验。`,
			origin, owner.project, code["device_code"], time.Unix(code["expires_unix"].(int64), 0).UTC().Format(time.RFC3339))
	case args[0] == "devices":
		out, err = query(tx, `SELECT c.id,c.project,p.name,c.revoked,c.created FROM credentials c LEFT JOIN projects p ON p.id=c.project`)
	case args[0] == "revoke" && len(args) == 2:
		err = change(tx, "UPDATE credentials SET revoked=1 WHERE id=? AND revoked=0", args[1])
	case args[0] == "recover" && len(args) == 2:
		var pid any
		if args[1] == "admin" {
			_, err = tx.Exec("UPDATE credentials SET revoked=1 WHERE project IS NULL")
		} else {
			id, e := strconv.ParseInt(args[1], 10, 64)
			if e != nil || id < 1 {
				return usage
			}
			pid = id
			_, err = tx.Exec("UPDATE credentials SET revoked=1 WHERE project=?", id)
		}
		if err == nil {
			token, err = issue(tx, pid)
		}
	default:
		return usage
	}
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if token != "" {
		_, err = fmt.Println(token)
		return err
	}
	if out != nil {
		return json.NewEncoder(os.Stdout).Encode(out)
	}
	return nil
}
