package server

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"stellaweft/internal/shared"
)

func TestCLI(t *testing.T) {
	usage := errors.New(Usage)
	t.Chdir(t.TempDir())
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stdout
	os.Stdout = writer
	defer func() { os.Stdout = previous; writer.Close(); reader.Close() }()
	for _, args := range [][]string{{"init"}, {"project", "Test"}, {"devices"}, {"revoke", "2"}, {"recover", "1"}, {"recover", "admin"}, {"backup", "snapshot.db"}} {
		if err = Run(args, usage); err != nil {
			t.Fatal(args[0], err)
		}
	}
	if Run([]string{"init"}, usage) == nil || Run([]string{"backup", "snapshot.db"}, usage) == nil {
		t.Fatal("overwrote existing state")
	}
	db, err := OpenStore(filepath.Join("backups", "snapshot.db"), false)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err = db.QueryRow("SELECT count(*) FROM credentials WHERE revoked=0").Scan(&count); err != nil || count != 2 {
		t.Fatal("unexpected credentials after restore", err, count)
	}
}

func TestQuickStart(t *testing.T) {
	usage := errors.New(Usage)
	t.Chdir(t.TempDir())
	for _, args := range [][]string{
		{"--public-url", "http://example.org:38193"},
		{"--public-url", "https://example.org/mcp"},
		{"--allow-http"},
		{"--public-url", "https://example.org", "--allow-http"},
		{"--public-url", "https://user@example.org"},
	} {
		if setupOwner(args, false) == nil {
			t.Fatal("unsafe setup accepted")
		}
	}
	if err := setupOwner(nil, false); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"credentials", "data", "backups", "logs"} {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			t.Fatal(dir, err)
		}
	}
	if err := Run([]string{"backup"}, usage); err != nil {
		t.Fatal(err)
	}
	if snapshots, _ := filepath.Glob("backups/*.db"); len(snapshots) != 1 {
		t.Fatal("missing portable backup")
	}
	if Run([]string{"backup", "../outside.db"}, usage) == nil {
		t.Fatal("backup escaped deployment")
	}
	cfg, err := LoadConfig()
	if err != nil || cfg.Server.Host != "127.0.0.1" || cfg.Server.Port != 38193 || cfg.Server.UpdatesPageSize != 10 || cfg.Server.TLS.Enabled {
		t.Fatal("wrong defaults", err)
	}
	for _, size := range []int{-1, 0, 101, 1, 100, 10} {
		cfg.Server.UpdatesPageSize = size
		raw, err := yaml.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(ConfigFile, raw, 0600); err != nil {
			t.Fatal(err)
		}
		got, err := LoadConfig()
		if size < 1 || size > 100 {
			if err == nil {
				t.Fatal("accepted invalid page size", size)
			}
		} else if err != nil || got.Server.UpdatesPageSize != size {
			t.Fatal(size, err)
		}
	}
	if err := setupOwner(nil, false); err != nil {
		t.Fatal(err)
	}
	if setupOwner([]string{"--project", "duplicate"}, false) == nil {
		t.Fatal("ignored existing instance")
	}
	db, err := OpenStore(cfg.Storage.Path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err = db.QueryRow("SELECT count(*) FROM credentials").Scan(&n); err != nil || n != 2 {
		t.Fatal("credentials recreated", err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, role := range []string{"admin", "owner"} {
		raw, err := os.ReadFile("credentials/" + role + ".token")
		if err != nil {
			t.Fatal(err)
		}
		user, err := authenticate(tx, strings.TrimSpace(string(raw)))
		if err != nil || user.owner != (role == "owner") || (user.project == 0) != (role == "admin") {
			t.Fatal("wrong identity", role, err)
		}
	}
}

func TestServiceLogRotation(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	const name = "stellaweft.log"
	for range 2 {
		file, err := root.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		err = file.Truncate(10 << 20)
		file.Close()
		if err != nil {
			t.Fatal(err)
		}
		restore, err := installServiceLog(root)
		if err != nil {
			t.Fatal(err)
		}
		log.Print("rotation check")
		restore()
		info, err := root.Stat(name + ".1")
		if err != nil || info.Size() != 10<<20 {
			t.Fatal("missing previous log", err)
		}
		p, err := root.ReadFile(name)
		if err != nil || len(p) > 256 || !strings.Contains(string(p), "rotation check") {
			t.Fatal("missing current log", err)
		}
	}
}

func TestPublicSetup(t *testing.T) {
	for _, scheme := range []string{"https", "http"} {
		t.Run(scheme, func(t *testing.T) {
			t.Chdir(t.TempDir())
			origin := scheme + "://research.example.org:38193"
			args := []string{"--public-url", origin + "/", "--project", "星纬"}
			host := "127.0.0.1"
			if scheme == "http" {
				args = append(args, "--allow-http")
				host = "0.0.0.0"
			}
			if err := setupOwner(args, false); err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadConfig()
			if err != nil || cfg.Server.Host != host || cfg.Server.PublicURL != origin || cfg.Server.TLS.Enabled {
				t.Fatal("wrong exposure", err)
			}
			if scheme == "http" && cfg.Server.AllowedHosts[len(cfg.Server.AllowedHosts)-1] != "research.example.org" {
				t.Fatal("missing hostname")
			}
		})
	}
}

func TestActivationRequiresValidBearer(t *testing.T) {
	db, err := OpenStore(filepath.Join(t.TempDir(), "test.db"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, _, err := InitOwner(tx, "Alpha"); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"", "not-a-token", "sw_" + strings.Repeat("!", 43)} {
		// Credential records can now contain client-submitted digests.
		if _, err := registerCredential(tx, 1, shared.Digest(invalid)); err != nil {
			t.Fatal(err)
		}
		if _, err := authenticate(tx, invalid); err == nil {
			t.Fatal("accepted invalid bearer format")
		}
	}
}
