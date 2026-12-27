package client

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"stellaweft/internal/shared"
)

// Delete only generated files. A hand-edited configuration belongs to the user.
func uninstallClient(purge bool) error {
	paths, err := clientUpdatePaths()
	if err != nil {
		return err
	}
	main := paths[0]
	if _, err := os.Lstat(".stellaweft/.update"); !os.IsNotExist(err) {
		return errors.New("update or recovery in progress")
	}
	if _, err := os.Lstat(pendingDir); !os.IsNotExist(err) {
		return errors.New("resolve the pending binding before uninstalling")
	}
	if purge {
		fmt.Fprintln(os.Stderr, "Remove this local binding and credential? Server access will not be revoked. Type PURGE to confirm:")
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if strings.TrimSpace(line) != "PURGE" {
			return errors.New("purge cancelled")
		}
	}
	base, token, _, bindingErr := projectBinding(".stellaweft")
	remove := []string{main + ".previous", main + ".previous.sha256"}
	if bindingErr == nil {
		remove = append(remove, filepath.Join(".stellaweft", noticeKey(base, token)))
		if purge {
			root, err := os.OpenRoot(".stellaweft")
			if err != nil {
				return err
			}
			cfg, err := projectConfig(root)
			root.Close()
			if err != nil {
				return err
			}
			role := cfg["role"]
			if role != "owner" && role != "guest" {
				return errors.New("invalid project role")
			}
			remove = append(remove, filepath.Join(".stellaweft", role+".token"), ".stellaweft/config.yaml")
		}
	} else if purge && !os.IsNotExist(bindingErr) {
		return bindingErr
	}
	if dir, err := os.Lstat(".codex"); !os.IsNotExist(err) && (err != nil || !dir.IsDir() || dir.Mode()&os.ModeSymlink != 0) {
		return errors.New("expected a local .codex directory")
	}
	for _, helper := range paths[1:] {
		notify := strings.HasPrefix(filepath.Base(helper), "stellaweft-notify")
		config := ".codex/config.toml"
		if notify {
			config = ".codex/hooks.json"
		}
		abs, err := filepath.Abs(helper)
		if err != nil {
			return err
		}
		if fi, err := os.Lstat(config); !os.IsNotExist(err) {
			if err != nil || !fi.Mode().IsRegular() {
				return fmt.Errorf("review %s before uninstalling", config)
			}
			raw, err := os.ReadFile(config)
			if err != nil {
				return err
			}
			if string(raw) == codexConfig(base, abs, notify) {
				remove = append(remove, config)
			} else if bytes.Contains(raw, []byte(filepath.Base(helper))) {
				return fmt.Errorf("preserved modified %s; detach the Stellaweft helper before uninstalling", config)
			}
		}
		remove = append(remove, helper)
	}
	for _, path := range remove {
		fi, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !fi.Mode().IsRegular() {
			return fmt.Errorf("expected regular file: %s", path)
		}
	}
	for _, path := range remove {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if runtime.GOOS != "windows" {
		return os.Remove(main)
	}
	// Windows locks the running executable. Retire it under a unique name before exit.
	retired := main + "." + shared.Secret("uninstall")
	if err := os.Rename(main, retired); err != nil {
		return err
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command",
		`Wait-Process -Id $env:STELLAWEFT_EXIT_PID -ErrorAction SilentlyContinue; Remove-Item -LiteralPath $env:STELLAWEFT_RETIRED -ErrorAction Stop`)
	cmd.Env = append(os.Environ(), "STELLAWEFT_EXIT_PID="+strconv.Itoa(os.Getpid()), "STELLAWEFT_RETIRED="+retired)
	if err := cmd.Start(); err != nil {
		return errors.Join(err, os.Rename(retired, main))
	}
	return cmd.Process.Release()
}
