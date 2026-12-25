package main

import (
	"encoding/json"
	"errors"
	"fmt"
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

const configFile = "stellaweft.yaml"
const defaultConfig = `server:
  host: "127.0.0.1"
  port: 8080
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
		Host         string
		Port         int
		PublicURL    string   `yaml:"public_url"`
		AllowedHosts []string `yaml:"allowed_hosts"`
		TLS          struct {
			Enabled   bool
			Cert, Key string
		}
	}
	Storage struct{ Path string }
}

func loadConfig() (config, error) {
	var c config
	c.Server.TLS.Enabled = true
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
	if c.Server.Host == "" || c.Server.Port <= 0 || c.Server.Port > 65535 || len(c.Server.AllowedHosts) == 0 || c.Storage.Path == "" {
		return c, errors.New("invalid server or storage configuration")
	}
	if c.Server.PublicURL != "" {
		u, err := url.Parse(c.Server.PublicURL)
		if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || (u.Scheme != "http" && u.Scheme != "https") {
			return c, errors.New("public_url must be an HTTP(S) origin without credentials")
		}
		c.Server.PublicURL = strings.TrimSuffix(c.Server.PublicURL, "/")
	}
	return c, nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	usage := errors.New("usage: stellaweft init | serve | project NAME | devices | revoke DEVICE_ID | recover PROJECT_ID | recover admin | backup FILE")
	if len(args) == 0 {
		return usage
	}
	initDB := args[0] == "init"
	if initDB {
		if _, err := os.Stat("data/stellaweft.db"); !os.IsNotExist(err) {
			return errors.New("data/stellaweft.db already exists")
		}
		f, err := os.OpenFile(configFile, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = f.WriteString(defaultConfig)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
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
		s := cfg.Server
		srv := http.Server{
			Addr:              net.JoinHostPort(s.Host, strconv.Itoa(s.Port)),
			Handler:           handler(db, s.AllowedHosts, s.PublicURL),
			ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second,
			WriteTimeout: 60 * time.Second, IdleTimeout: 90 * time.Second,
		}
		if s.TLS.Enabled {
			return srv.ListenAndServeTLS(s.TLS.Cert, s.TLS.Key)
		}
		log.Printf("WARNING: HTTP enabled on %s. Tokens and content travel in plaintext.", srv.Addr)
		return srv.ListenAndServe()
	}
	if args[0] == "backup" && len(args) == 2 {
		if _, err = os.Stat(args[1]); !os.IsNotExist(err) {
			return errors.New("backup path must be new")
		}
		_, err = db.Exec("VACUUM INTO ?", args[1])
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
