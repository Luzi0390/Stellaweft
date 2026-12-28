package client

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"stellaweft/internal/shared"
)

var version = shared.Version

type data = shared.Data

// Run dispatches project-local helpers and client commands. The full binary
// delegates unrecognized commands to the server.
func Run(args []string, programName, serverUsage string, runServer func([]string, error) error) error {
	if exe, err := os.Executable(); err == nil {
		switch strings.TrimSuffix(filepath.Base(exe), ".exe") {
		case "stellaweft-notify":
			checkNotifications(filepath.Dir(exe), os.Stdout, true)
			return nil
		case "stellaweft-headers":
			return codexHeaders(filepath.Dir(exe))
		}
	}
	usage := errors.New("usage: " + programName + " version | web [--space ID [--record R123 | --graph]] [--link] [--allow-http] | web --status [--json] | update [--check] [--version X.Y.Z] | rollback | uninstall [--purge] | setup --client codex|generic | doctor [--json] | bind [--url ORIGIN] [--token-file FILE|- | --device-code | --invite --nickname NAME --project NAME | --resume [--confirm-stale] | --cancel [--local-only]] [--legacy] [--allow-http] | join --nickname NAME [--url ORIGIN] [--allow-http] | codex-setup [--notifications] | notifications enable|disable|status | notify | codex" + serverUsage)
	if len(args) == 0 {
		return usage
	}
	switch args[0] {
	case "web":
		return openWeb(args[1:], os.Stdout)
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
	if runServer == nil {
		return usage
	}
	return runServer(args, usage)
}
