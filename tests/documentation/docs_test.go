package docs

import (
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"stellaweft/internal/server"
	"stellaweft/internal/shared"
)

func TestMain(m *testing.M) {
	if err := os.Chdir("../.."); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func docText(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

const docsRepo = "https://github.com/Luzi0390/Stellaweft/blob/main/"

func TestDocumentationLinks(t *testing.T) {
	fences := regexp.MustCompile("(?ms)^```.*?^```[ \t]*$")
	links := regexp.MustCompile(`\]\(([^)\s]+)\)`)
	for _, pattern := range []string{"README*.md", "CHANGELOG*.md", "CONTRIBUTING*.md", "SECURITY*.md", "docs/*.md", "wiki/*.md", "skills/*/SKILL.md", ".github/PULL_REQUEST_TEMPLATE.md"} {
		files, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			file = filepath.ToSlash(file)
			body := fences.ReplaceAllString(docText(t, file), "")
			for _, link := range links.FindAllStringSubmatch(body, -1) {
				target, anchor, _ := strings.Cut(link[1], "#")
				switch {
				case strings.HasPrefix(target, docsRepo):
					target = strings.TrimPrefix(target, docsRepo)
				case strings.Contains(target, ":"):
					continue
				case target == "":
					target = file
				default:
					target = path.Join(path.Dir(file), target)
				}
				if !filepath.IsLocal(target) {
					t.Errorf("%s: link outside repository %s", file, link[1])
					continue
				}
				if _, err := os.Stat(target); err != nil {
					t.Errorf("%s: broken link %s (%v)", file, link[1], err)
				} else if anchor != "" && !strings.Contains(docText(t, target), `<a id="`+anchor+`"></a>`) {
					t.Errorf("%s: missing anchor in %s", file, link[1])
				}
			}
		}
	}
}

func TestDocumentationPairsAndAnchors(t *testing.T) {
	// Preserve links from old invitations, clients and bookmarked guides.
	pages := map[string]string{
		"README": "guest owner example", "CHANGELOG": "", "CONTRIBUTING": "", "SECURITY": "",
		"docs/usage":         "web compatibility invite manual recovery device another rejoin owner-device notifications binding collaboration",
		"docs/deployment":    "quickstart permissions web https backup native administration troubleshooting",
		"docs/configuration": "server web compose client preferences",
		"docs/notifications": "modes filters install hook updates troubleshooting",
		"docs/errors":        "",
		"wiki/Configuration": "server web compose client preferences", "wiki/Web": "",
		"wiki/Home": "", "wiki/Getting-Started": "", "wiki/Collaboration": "",
		"wiki/Notifications": "", "wiki/FAQ": "", "wiki/Troubleshooting": "",
	}
	sidebar := docText(t, "wiki/_Sidebar.md")
	for base, ids := range pages {
		for _, suffix := range []string{".md", ".en.md"} {
			file := base + suffix
			body := docText(t, file)
			other := path.Base(base) + ".en.md"
			if suffix == ".en.md" {
				other = path.Base(base) + ".md"
			}
			if strings.HasPrefix(file, "wiki/") {
				other = docsRepo + "wiki/" + other
				link := "](" + docsRepo + file + ")"
				if strings.Count(sidebar, link) != 1 {
					t.Errorf("wiki/_Sidebar.md: expected one link to %s", file)
				}
				home := "wiki/Home" + suffix
				if file != home && !strings.Contains(docText(t, home), link) {
					t.Errorf("%s: missing link to %s", home, file)
				}
				if file != home && !strings.Contains(body, "]("+docsRepo+home+")") {
					t.Errorf("%s: missing link back to %s", file, home)
				}
			}
			if !strings.Contains(body, "]("+other+")") {
				t.Errorf("%s: missing language switch to %s", file, other)
			}
			for _, id := range strings.Fields(ids) {
				if strings.Count(body, `<a id="`+id+`"></a>`) != 1 {
					t.Errorf("%s: expected one anchor %q", file, id)
				}
			}
		}
	}
}

func TestDocumentationConfig(t *testing.T) {
	for _, file := range []string{"docker-compose.yml", ".github/workflows/docker.yml", ".github/workflows/docs.yml", ".github/workflows/wiki.yml", ".github/ISSUE_TEMPLATE/bug_report.yml", ".github/ISSUE_TEMPLATE/feature_request.yml"} {
		var content map[string]any
		if err := yaml.Unmarshal([]byte(docText(t, file)), &content); err != nil {
			t.Errorf("%s: %v", file, err)
		}
	}
	template := docText(t, "deploy/stellaweft.docker.example.yaml")
	examples := regexp.MustCompile("(?ms)^```yaml\n(.*?)^```$")
	for _, file := range []string{"docs/configuration.md", "docs/configuration.en.md"} {
		wiki := strings.Replace(file, "docs/configuration", "wiki/Configuration", 1)
		fields := regexp.MustCompile("(?m)^\\| `.*$")
		if !reflect.DeepEqual(fields.FindAllString(docText(t, file), -1), fields.FindAllString(docText(t, wiki), -1)) {
			t.Errorf("configuration tables differ between %s and %s", file, wiki)
		}
		if !reflect.DeepEqual(examples.FindAllString(docText(t, file), -1), examples.FindAllString(docText(t, wiki), -1)) {
			t.Errorf("YAML examples differ between %s and %s", file, wiki)
		}
		t.Run(file, func(t *testing.T) {
			blocks := examples.FindAllStringSubmatch(docText(t, file), -1)
			if len(blocks) != 2 {
				t.Fatal("expected server and project examples")
			}
			t.Chdir(t.TempDir())
			load := func(s string) server.Config {
				t.Helper()
				if err := os.WriteFile(server.ConfigFile, []byte(s), 0600); err != nil {
					t.Fatal(err)
				}
				c, err := server.LoadConfig()
				if err != nil {
					t.Fatal(err)
				}
				return c
			}
			if !reflect.DeepEqual(load(blocks[0][1]), load(template)) {
				t.Error("server example differs from the Compose template")
			}
			var cfg map[string]string
			if err := yaml.Unmarshal([]byte(blocks[1][1]), &cfg); err != nil {
				t.Fatal(err)
			}
			if _, err := shared.ParseOrigin(cfg["server_url"]); err != nil {
				t.Error(err)
			}
			cooldown, err := time.ParseDuration(cfg["notification_failure_cooldown"])
			if len(cfg) != 6 || cfg["role"] != "guest" || cfg["notification_enabled"] != "true" ||
				cfg["notification_limit"] != strconv.Itoa(shared.DefaultNoticeLimit) ||
				cfg["notification_failure_threshold"] != strconv.Itoa(shared.DefaultFailureThreshold) ||
				err != nil || cooldown != shared.DefaultFailureCooldown {
				t.Error("project example does not match guest notification defaults")
			}
		})
	}
}

func TestDocumentationErrors(t *testing.T) {
	row := regexp.MustCompile("^\\| `([a-z_]+)` \\| `([a-z_]+)` \\|")
	for _, file := range []string{"docs/errors.md", "docs/errors.en.md"} {
		missing := maps.Clone(shared.Suggestions)
		retry := ""
		for line := range strings.SplitSeq(docText(t, file), "\n") {
			if strings.HasPrefix(line, "## ") {
				_, retry, _ = strings.Cut(line, "`retryable: ")
				retry, _, _ = strings.Cut(retry, "`")
			}
			if m := row.FindStringSubmatch(line); m != nil {
				code := m[1]
				if missing[code] != m[2] || retry != strconv.FormatBool(shared.Retryable(code)) {
					t.Errorf("%s: unexpected, duplicate or inconsistent entry %s", file, code)
				}
				delete(missing, code)
			}
		}
		for code := range missing {
			t.Errorf("%s: missing error code %s", file, code)
		}
	}
}

func TestDocumentationVersion(t *testing.T) {
	version := strings.TrimSpace(docText(t, "VERSION"))
	if version != shared.Version {
		t.Errorf("VERSION %s differs from the compiled version %s", version, shared.Version)
	}
	heading := regexp.MustCompile(`(?m)^## ([0-9]+\.[0-9]+\.[0-9]+)$`)
	for _, file := range []string{"CHANGELOG.md", "CHANGELOG.en.md"} {
		if got := heading.FindString(docText(t, file)); got != "## "+version {
			t.Errorf("%s: first version heading %q must match VERSION %s", file, got, version)
		}
	}
}
