package client

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	goversion "go/version"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"stellaweft/internal/shared"
)

var stableClientVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func fetchRelease(url string, limit int64) ([]byte, error) {
	client := http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) >= 10 {
			return errors.New("invalid release redirect")
		}
		return nil
	}}
	res, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub release request failed (HTTP %d)", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if int64(len(b)) > limit {
		return nil, errors.New("release file too large")
	}
	return b, err
}

func updateClient(args []string) error {
	opts := flag.NewFlagSet("update", flag.ContinueOnError)
	check := opts.Bool("check", false, "show target version without installing")
	target := opts.String("version", "", "stable version X.Y.Z")
	if err := opts.Parse(args); err != nil {
		return err
	}
	endpoint := "latest"
	opts.Visit(func(f *flag.Flag) {
		if f.Name == "version" {
			endpoint = "tags/v" + *target
		}
	})
	if opts.NArg() != 0 || endpoint != "latest" && !stableClientVersion.MatchString(*target) {
		return errors.New("usage: update [--check] [--version X.Y.Z]")
	}
	paths, err := clientUpdatePaths()
	if err != nil {
		return err
	}
	raw, err := fetchRelease("https://api.github.com/repos/Luzi0390/Stellaweft/releases/"+endpoint, 1<<20)
	if err != nil {
		return err
	}
	var release struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
	}
	if json.Unmarshal(raw, &release) != nil || release.Draft || release.Prerelease {
		return errors.New("expected a stable GitHub release")
	}
	next, tagged := strings.CutPrefix(release.Tag, "v")
	if !tagged || !stableClientVersion.MatchString(next) || *target != "" && next != *target {
		return errors.New("expected a stable GitHub release matching the requested version")
	}

	fmt.Printf("current: %s, target: %s\n", version, next)
	if *check || next == version || endpoint == "latest" && goversion.Compare("go"+next, "go"+version) < 0 {
		return nil
	}
	asset := "stellaweft-client-" + runtime.GOOS + "-" + runtime.GOARCH + filepath.Ext(paths[0])
	base := "https://github.com/Luzi0390/Stellaweft/releases/download/" + release.Tag + "/"
	sums, err := fetchRelease(base+"SHA256SUMS", 1<<20)
	if err != nil {
		return err
	}
	var digest string
	for line := range strings.SplitSeq(string(sums), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == asset {
			if digest != "" {
				return errors.New("duplicate client checksum")
			}
			digest = fields[0]
		}
	}
	if len(digest) != 64 {
		return errors.New("missing client checksum")
	}
	binary, err := fetchRelease(base+asset, 128<<20)
	if err != nil {
		return err
	}
	return replaceClient(paths, binary, next, digest)
}

func rollbackClient() error {
	paths, err := clientUpdatePaths()
	if err != nil {
		return err
	}
	prev := paths[0] + ".previous"
	metadata, err := os.ReadFile(prev + ".sha256")
	if err != nil {
		return fmt.Errorf("cannot read previous client checksum: %w", err)
	}
	fields := strings.Fields(string(metadata))
	if len(fields) != 2 || !stableClientVersion.MatchString(fields[1]) {
		return errors.New("invalid previous client metadata")
	}
	binary, err := os.ReadFile(prev)
	if err != nil {
		return err
	}
	return replaceClient(paths, binary, fields[1], fields[0])
}

func clientUpdatePaths() ([]string, error) {
	dir, err := os.Lstat(".stellaweft")
	if err != nil || !dir.IsDir() || dir.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("expected a local .stellaweft directory")
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	self, err := os.Stat(exe)
	if err != nil {
		return nil, err
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	main := filepath.Join(".stellaweft", "stellaweft-client"+suffix)
	paths := []string{main}
	headers := filepath.Join(".stellaweft", "stellaweft-headers"+suffix)
	notify := filepath.Join(".stellaweft", "stellaweft-notify"+suffix)
	for _, path := range []string{main, main + ".previous", main + ".previous.sha256", headers, notify} {
		info, err := os.Lstat(path)
		if os.IsNotExist(err) && path != main {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("expected regular file: %s", path)
		}
		if path == main && !os.SameFile(self, info) {
			return nil, errors.New("run the installed .stellaweft project client")
		}
		if path == headers || path == notify {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

func replaceClient(paths []string, binary []byte, next, digest string) (err error) {
	if !strings.EqualFold(fmt.Sprintf("%x", sha256.Sum256(binary)), digest) {
		return errors.New("client SHA256 verification failed")
	}
	main := paths[0]
	tmp := filepath.Join(filepath.Dir(main), ".update")
	if err = os.Mkdir(tmp, 0700); err != nil {
		return err
	}
	// Keep the running executable as the backup: Windows may deny deleting a live image.
	var moved [][2]string
	defer func() {
		if err != nil {
			for i := len(moved) - 1; i >= 0; i-- {
				if undo := os.Rename(moved[i][1], moved[i][0]); undo != nil {
					err = errors.Join(err, fmt.Errorf("recovery failed; keep %s for manual recovery: %w", tmp, undo))
					return
				}
			}
		}
		if cleanup := os.RemoveAll(tmp); cleanup != nil {
			fmt.Fprintln(os.Stderr, "could not clean update directory:", cleanup)
		}
	}()
	staged := func(path string) string { return filepath.Join(tmp, filepath.Base(path)) }
	for _, path := range paths {
		if err = os.WriteFile(staged(path), binary, 0700); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, staged(main), "version").Output()
	if err != nil || !bytes.Equal(bytes.TrimSpace(out), []byte(next)) {
		return errors.New("client version verification failed")
	}
	previous := main + ".previous"
	metadata := previous + ".sha256"
	hash := clientHash(main)
	if hash == nil {
		return errors.New("cannot hash installed client")
	}
	if err = shared.WriteNew(staged(metadata), fmt.Sprintf("%x  %s\n", hash, version)); err != nil {
		return err
	}
	move := func(from, to string) error {
		if e := os.Rename(from, to); e != nil {
			return fmt.Errorf("close other client processes and retry: %w", e)
		}
		moved = append(moved, [2]string{from, to})
		return nil
	}
	for _, path := range []string{previous, metadata} {
		if _, e := os.Lstat(path); !os.IsNotExist(e) {
			if err = move(path, staged(path)+".old"); err != nil {
				return err
			}
		}
	}
	if err = move(staged(metadata), metadata); err != nil {
		return err
	}
	for _, path := range paths {
		backup := staged(path) + ".old"
		if path == main {
			backup = previous
		}
		if err = move(path, backup); err != nil {
			return err
		}
		if err = move(staged(path), path); err != nil {
			return err
		}
	}
	out, err = exec.CommandContext(ctx, main, "version").Output()
	if err != nil || !bytes.Equal(bytes.TrimSpace(out), []byte(next)) {
		return errors.New("installed client self-check failed")
	}
	fmt.Printf("Installed client %s (previous: %s)\n", next, version)
	return nil
}
