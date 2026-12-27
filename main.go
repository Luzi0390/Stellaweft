package main

import (
	_ "embed"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

//go:embed VERSION
var versionFile string

var version = strings.TrimSpace(versionFile)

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
	usage := errors.New("usage: " + programName + " version | update [--check] [--version X.Y.Z] | rollback | uninstall [--purge] | setup --client codex|generic | doctor [--json] | bind [--url ORIGIN] [--token-file FILE|- | --device-code | --invite --nickname NAME --project NAME | --resume [--confirm-stale] | --cancel [--local-only]] [--legacy] [--allow-http] | join --nickname NAME [--url ORIGIN] [--allow-http] | codex-setup [--notifications] | notifications enable|disable|status | notify | codex" + serverUsage)
	if len(args) == 0 {
		return usage
	}
	switch args[0] {
	case "update":
		return updateClient(args[1:])
	case "rollback":
		if len(args) != 1 {
			return usage
		}
		return rollbackClient()
	case "uninstall":
		if len(args) > 2 || len(args) == 2 && args[1] != "--purge" {
			return usage
		}
		return uninstallClient(len(args) == 2)
	case "setup":
		if len(args) != 3 || args[1] != "--client" {
			return usage
		}
		switch args[2] {
		case "codex":
			return setupCodex(false)
		case "generic":
			return genericSetup()
		default:
			return usage
		}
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
	}
	return runServer(args, usage)
}
