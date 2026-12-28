package server

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"stellaweft/internal/shared"
)

const DefaultUpdatesPageSize = 10
const ConfigFile = "stellaweft.yaml"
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

type Config struct {
	Web    WebConfig `yaml:"web,omitempty"`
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

func LoadConfig() (Config, error) {
	var c Config
	c.Web = defaultWebConfig()
	c.Server.TLS.Enabled = true
	c.Server.UpdatesPageSize = DefaultUpdatesPageSize
	f, err := os.Open(ConfigFile)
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
		if _, err := shared.ParseOrigin(c.Server.PublicURL); err != nil {
			return c, err
		}
		c.Server.PublicURL = strings.TrimSuffix(c.Server.PublicURL, "/")
	}
	return c, nil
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
	if opts.NArg() != 0 || !shared.ValidName(*project) {
		return errors.New("expected --project NAME, --public-url URL or --allow-http")
	}
	var cfg Config
	s := &cfg.Server
	s.UpdatesPageSize = DefaultUpdatesPageSize
	s.Host, s.Port = "127.0.0.1", 38193
	s.AllowedHosts = []string{"localhost", "127.0.0.1"}
	cfg.Storage.Path = "./data/stellaweft.db"
	if *public != "" {
		u, err := shared.ParseOrigin(*public)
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
	path := ConfigFile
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
		if err := shared.LocalDir(dir); err != nil {
			return err
		}
	}
	if err := shared.WriteNew(path, string(raw)); err != nil {
		return err
	}
	db, err := OpenStore(cfg.Storage.Path, true)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	admin, owner, err := InitOwner(tx, *project)
	if err != nil {
		return err
	}
	if err := shared.WriteNew("credentials/admin.token", admin+"\n"); err != nil {
		return err
	}
	if err := shared.WriteNew("credentials/owner.token", owner+"\n"); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	log.Print("Owner project ready. Keep credentials/admin.token private. For another device, request a one-time code with owner-code.")
	if compose {
		fmt.Println(bind)
	}
	return nil
}

const Usage = " | start [--project NAME] [--public-url URL] [--allow-http] | owner-code | init | serve | project NAME | devices | revoke DEVICE_ID | recover PROJECT_ID | recover admin | backup [FILE]"

type logOutput func([]byte) (int, error)

func (write logOutput) Write(p []byte) (int, error) { return write(p) }

// The standard logger serializes writes. Keep one previous file and continue
// logging to stderr if the disk fills or rotation fails.
func installServiceLog(root *os.Root) (func(), error) {
	const name = "stellaweft.log"
	const flags = os.O_CREATE | os.O_APPEND | os.O_WRONLY
	file, err := root.OpenFile(name, flags, 0600)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	size := info.Size()
	previous := log.Writer()
	write := logOutput(func(p []byte) (int, error) {
		if file == nil {
			return len(p), nil
		}
		var err error
		if size+int64(len(p)) > 10<<20 {
			err = file.Close()
			file = nil
			if err == nil {
				err = root.Rename(name, name+".1")
			}
			if err == nil {
				file, err = root.OpenFile(name, flags, 0600)
			}
			size = 0
		}
		var n int
		if err == nil {
			n, err = file.Write(p)
			size += int64(n)
		}
		if err != nil {
			if file != nil {
				file.Close()
				file = nil
			}
			fmt.Fprintln(previous, "Service log unavailable, continuing on stderr")
		}
		return n, err
	})
	log.SetOutput(io.MultiWriter(previous, write))
	return func() {
		log.SetOutput(previous)
		if file != nil {
			file.Close()
		}
	}, nil
}

func Run(args []string, usage error) error {
	if len(args) == 0 {
		return usage
	}
	switch args[0] {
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
		if err := shared.WriteNew(ConfigFile, defaultConfig); err != nil {
			return err
		}
	}
	cfg, err := LoadConfig()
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
	db, err := OpenStore(cfg.Storage.Path, initDB)
	if err != nil {
		return err
	}
	defer db.Close()
	if args[0] == "serve" {
		// Older instances may have a read-only working directory and log to stderr.
		if _, err := os.Lstat("logs"); err == nil {
			if err := shared.LocalDir("logs"); err != nil {
				return err
			}
			root, err := os.OpenRoot("logs")
			if err != nil {
				return err
			}
			defer root.Close()
			restore, err := installServiceLog(root)
			if err != nil {
				return err
			}
			defer restore()
		}
		if err := UpgradeStore(db); err != nil {
			return err
		}
		if cfg.Web.Enabled {
			done := make(chan struct{})
			defer close(done)
			go expireWebSessions(db, done)
		}
		s := cfg.Server
		srv := http.Server{
			Addr:    net.JoinHostPort(s.Host, strconv.Itoa(s.Port)),
			Handler: handler(db, s.AllowedHosts, s.PublicURL, s.UpdatesPageSize, cfg.Web),
			// net/http diagnostics can include peer addresses and request data.
			ErrorLog: log.New(logOutput(func(p []byte) (int, error) {
				log.Print("event=http_transport_error")
				return len(p), nil
			}), "", 0),
			ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second,
			WriteTimeout: 60 * time.Second, IdleTimeout: 90 * time.Second,
		}
		if s.TLS.Enabled {
			log.Printf("HTTPS MCP listening on port %d", s.Port)
			return srv.ListenAndServeTLS(s.TLS.Cert, s.TLS.Key)
		}
		log.Printf("HTTP MCP listening on port %d. WARNING: tokens and content travel in plaintext.", s.Port)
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
			if err := shared.LocalDir("backups"); err != nil {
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
