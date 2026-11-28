package cli

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden/fakeuntis"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

func TestMain(m *testing.M) {
	golden.UseUTC()
	setUmask()
	os.Exit(m.Run())
}

// logLine matches the log records the capture strips from stderr.
var logLine = regexp.MustCompile(`^\d\d:\d\d:\d\d \[[A-Z]+ *\] [\w.]+: `)

func stripLogs(s string) string {
	var b strings.Builder
	for _, l := range strings.SplitAfter(s, "\n") {
		if l != "" && !logLine.MatchString(l) {
			b.WriteString(l)
		}
	}
	return b.String()
}

var baseEnv = map[string]string{"HOME": "$ROOT/home", "XDG_CONFIG_HOME": "$ROOT/config",
	"XDG_DATA_HOME": "$ROOT/data", "COLUMNS": "100", "LINES": "24", "TZ": "UTC", "PATH": "", "LANG": "C.UTF-8"}

func envFor(root string, layers ...*pyjson.Object) map[string]string {
	env := map[string]string{}
	for k, v := range baseEnv {
		env[k] = v
	}
	for _, l := range layers {
		for _, k := range l.Keys() {
			if v := l.Get(k); v == nil {
				delete(env, k)
			} else {
				env[k] = pyjson.AsString(v)
			}
		}
	}
	for k, v := range env {
		env[k] = strings.ReplaceAll(v, "$ROOT", root)
	}
	return env
}

func setupSandbox(t *testing.T, root string, files *pyjson.Object) {
	for _, d := range []string{"home", "config", "data", "cwd"} {
		if err := os.Mkdir(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range files.Keys() {
		spec := files.Get(rel)
		content := spec
		mode := os.FileMode(0o644)
		if o, ok := spec.(*pyjson.Object); ok && o.Has("content") {
			content = o.Get("content")
			if m := o.GetStr("mode"); m != "" {
				var n uint32
				fmt.Sscanf(m, "%o", &n)
				mode = os.FileMode(n)
			}
		}
		text, ok := content.(string)
		if !ok {
			text = pyjson.Dumps(content, pyjson.Pretty)
		}
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.ReplaceAll(text, "$ROOT", root)), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
}

func snapshot(t *testing.T, root string) string {
	type entry struct {
		rel  string
		info os.FileInfo
	}
	var entries []entry
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if p == root {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		entries = append(entries, entry{filepath.ToSlash(rel), info})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(entries, func(a, b entry) int { return strings.Compare(a.rel, b.rel) })
	out := []pyjson.Value{}
	for _, e := range entries {
		mode := fmt.Sprintf("%04o", e.info.Mode().Perm())
		if e.info.IsDir() {
			out = append(out, pyjson.Obj("path", e.rel, "type", "dir", "mode", mode))
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, e.rel))
		if err != nil {
			t.Fatal(err)
		}
		content, enc := strings.ReplaceAll(string(data), root, "$ROOT"), "text"
		if !utf8.Valid(data) {
			content, enc = base64.StdEncoding.EncodeToString(data), "base64"
		}
		out = append(out, pyjson.Obj("path", e.rel, "type", "file", "mode", mode, "encoding", enc, "content", content))
	}
	return pyjson.Dumps(out, pyjson.Pretty) + "\n"
}

func TestCLIGolden(t *testing.T) {
	dir := filepath.Join(golden.Dir(), "cli")
	cases, err := filepath.Glob(filepath.Join(dir, "*.args"))
	if err != nil || len(cases) == 0 {
		t.Fatal("no CLI golden cases")
	}
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	for _, path := range cases {
		name := strings.TrimSuffix(filepath.Base(path), ".args")
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			v, err := pyjson.Loads(data)
			if err != nil {
				t.Fatal(err)
			}
			c := pyjson.AsObject(v)
			root := filepath.Join(t.TempDir(), "r")
			if err := os.Mkdir(root, 0o755); err != nil {
				t.Fatal(err)
			}
			setupSandbox(t, root, c.GetObj("files"))
			var stdout, stderr bytes.Buffer
			code := 0
			runs := append(slices.Clone(c.GetList("prepare")), c)
			for _, rv := range runs {
				run := pyjson.AsObject(rv)
				env := envFor(root, c.GetObj("env"), run.GetObj("env"))
				nowISO := pyjson.OrStr(pyjson.Or(run.Get("now"), pyjson.Or(c.Get("now"), "2026-10-06T10:05:00")))
				nt, err := pydate.DateTimeFromISO(nowISO)
				if err != nil {
					t.Fatal(err)
				}
				fixed, _ := time.ParseInLocation("2006-01-02T15:04:05", nt.ISOSeconds(), time.UTC)
				scen := pyjson.OrStr(pyjson.Or(run.Get("scenario"), pyjson.Or(c.Get("scenario"), "school")))
				s, err := fakeuntis.Load(filepath.Join(golden.Dir(), "fake"), scen)
				if err != nil {
					t.Fatal(err)
				}
				var argv []string
				for _, a := range run.GetList("argv") {
					argv = append(argv, strings.ReplaceAll(pyjson.AsString(a), "$ROOT", root))
				}
				if err := os.Chdir(filepath.Join(root, "cwd")); err != nil {
					t.Fatal(err)
				}
				stdout.Reset()
				stderr.Reset()
				code = Main(Env{
					Args:   argv,
					Stdin:  strings.NewReader(run.GetStr("stdin")),
					Stdout: &stdout, Stderr: &stderr,
					Getenv: func(k string) (string, bool) { v, ok := env[k]; return v, ok },
					Now:    func() time.Time { return fixed },
					HTTP:   &fakeuntis.Fake{S: s},
					LookPath: func(string) (string, error) {
						return "", fmt.Errorf("not found")
					},
				})
				os.Chdir(wd)
			}
			base := strings.TrimSuffix(path, ".args")
			read := func(ext string) string {
				b, err := os.ReadFile(base + ext)
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			golden.Compare(t, "stdout", strings.ReplaceAll(stdout.String(), root, "$ROOT"), read(".golden"))
			golden.Compare(t, "stderr", strings.ReplaceAll(stripLogs(stderr.String()), root, "$ROOT"), read(".stderr"))
			golden.Compare(t, "exit code", fmt.Sprintf("%d\n", code), read(".exit"))
			golden.Compare(t, "files", snapshot(t, root), read(".files"))
		})
	}
}
