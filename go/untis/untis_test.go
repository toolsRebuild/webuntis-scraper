package untis

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden/fakeuntis"
)

const loginURL = "https://x.webuntis.com/WebUntis/?school=demo_school"

var day = time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC)

// sandbox is a Runner against the fake WebUntis with its own HOME.
func sandbox(t *testing.T, scenario string) (*Runner, string) {
	t.Helper()
	s, err := fakeuntis.Load(filepath.Join(golden.Dir(), "fake"), scenario)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	env := map[string]string{"HOME": root + "/home", "XDG_CONFIG_HOME": root + "/config", "XDG_DATA_HOME": root + "/data", "TZ": "UTC"}
	return &Runner{
		HTTP:   &fakeuntis.Fake{S: s},
		Getenv: func(k string) (string, bool) { v, ok := env[k]; return v, ok },
		Now:    func() time.Time { return time.Date(2026, 10, 6, 10, 5, 0, 0, time.UTC) },
	}, root
}

func TestLoginFetchWho(t *testing.T) {
	r, root := sandbox(t, "school")
	ctx := context.Background()

	// Nothing set up yet.
	if _, err := r.Fetch(ctx, Options{}, day, day); KindOf(err) != KindConfig {
		t.Fatalf("before login: %v (%s)", err, KindOf(err))
	}

	who, err := r.Login(ctx, Account{URL: " " + loginURL + " ", Username: " erika ", Password: "s3cret"})
	if err != nil || !strings.Contains(who, "Erika Beispiel") {
		t.Fatalf("login: %q, %v", who, err)
	}
	env, err := os.ReadFile(filepath.Join(root, "config", "untis", ".env"))
	if err != nil || !strings.Contains(string(env), `UNTIS_PASSWORD="s3cret"`) {
		t.Fatalf(".env = %q, %v", env, err)
	}

	// --who before any fetch asks WebUntis (afterwards it answers from the cache).
	got, err := r.Who(ctx, Options{}, "TCH1")
	if err != nil || len(got) != 1 || got[0] != (Lookup{Code: "TCH1", Kind: "teacher", Name: "Anna Alpha"}) {
		t.Errorf("who = %+v, %v", got, err)
	}

	payload, err := r.Fetch(ctx, Options{}, day, day)
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Meta struct {
			School string `json:"school"`
			User   string `json:"user"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(payload, &p); err != nil || p.Meta.School != "demo_school" || p.Meta.User != "Erika Beispiel" {
		t.Errorf("payload meta = %+v, %v", p.Meta, err)
	}

	if _, err := r.Who(ctx, Options{Offline: true}, "NOPE"); KindOf(err) != KindNotFound {
		t.Errorf("unknown code: %v (%s)", err, KindOf(err))
	}
}

func TestLoginRejectedSavesNothing(t *testing.T) {
	r, root := sandbox(t, "school")
	_, err := r.Login(context.Background(), Account{URL: loginURL, Username: "erika", Password: "wrong"})
	if KindOf(err) != KindLogin || !strings.HasPrefix(err.Error(), "login failed") {
		t.Fatalf("err = %v (%s)", err, KindOf(err))
	}
	if _, err := os.Stat(filepath.Join(root, "config", "untis")); !os.IsNotExist(err) {
		t.Errorf("something was saved: %v", err)
	}
	for _, a := range []Account{{Username: "a", Password: "b"}, {URL: loginURL, Password: "b"}, {URL: loginURL, Username: "a", Password: "b\nc"}} {
		if _, err := r.Login(context.Background(), a); KindOf(err) != KindBadRequest {
			t.Errorf("%+v: %v", a, err)
		}
	}
}

func TestLoginWithTheMobileKey(t *testing.T) {
	const key = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	r, root := sandbox(t, "school")
	who, err := r.Login(context.Background(), Account{URL: loginURL, Username: "erika", Password: "unused", MobileKey: key})
	if err != nil || !strings.Contains(who, "Erika Beispiel") {
		t.Fatalf("login: %q, %v", who, err)
	}
	env, err := os.ReadFile(filepath.Join(root, "config", "untis", ".env"))
	if err != nil || string(env) != `UNTIS_MOBILE_KEY="`+key+"\"\n" {
		t.Fatalf(".env = %q, %v", env, err)
	}
	if _, err := r.Fetch(context.Background(), Options{}, day, day); err != nil {
		t.Error(err)
	}
	_, err = r.Login(context.Background(), Account{URL: loginURL, Username: "erika", MobileKey: "AAAAAAAAAAAAAAAA"})
	if KindOf(err) != KindLogin || strings.Contains(err.Error(), "AAAA") {
		t.Errorf("wrong key: %v (%s)", err, KindOf(err))
	}
}

func TestLoginIntoAFolder(t *testing.T) {
	r, root := sandbox(t, "school")
	dir := filepath.Join(root, "elsewhere")
	if _, err := r.Login(context.Background(), Account{URL: loginURL, Username: "erika", Password: "s3cret", Dir: dir}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json")); err != nil {
		t.Error(err)
	}
	if _, err := r.Fetch(context.Background(), Options{ConfigPath: filepath.Join(dir, "config.json"), EnvPath: filepath.Join(dir, ".env")}, day, day); err != nil {
		t.Errorf("fetch with --config/--env: %v", err)
	}
}

func TestSearchSchools(t *testing.T) {
	r, _ := sandbox(t, "school")
	got, err := r.SearchSchools(context.Background(), " HTL ")
	if err != nil || len(got) != 3 || got[0].Name != "HTL A" || got[0].URL != "https://x.webuntis.com/WebUntis/?school=htl_a" {
		t.Errorf("schools = %+v, %v", got, err)
	}
	if got, err := r.SearchSchools(context.Background(), "Nothing"); err != nil || got == nil || len(got) != 0 {
		t.Errorf("no match: %+v, %v", got, err)
	}
	if _, err := r.SearchSchools(context.Background(), "Too"); KindOf(err) != KindBadRequest || !strings.Contains(err.Error(), "be more specific") {
		t.Errorf("too many: %v", err)
	}
	if _, err := r.SearchSchools(context.Background(), "Down"); KindOf(err) != KindUnreachable {
		t.Errorf("down: %v (%s)", err, KindOf(err))
	}
	if _, err := r.SearchSchools(context.Background(), " "); KindOf(err) != KindBadRequest {
		t.Errorf("empty: %v", err)
	}
}

func TestRunIsTheCommand(t *testing.T) {
	res, err := Run(context.Background(), []string{"--version"}, nil)
	if err != nil || res.ExitCode != 0 || strings.TrimSpace(string(res.Stdout)) != "untis "+Version {
		t.Errorf("%+v, %v", res, err)
	}
	res, _ = Run(context.Background(), []string{"--bogus"}, nil)
	if res.ExitCode != ExitConfig || !strings.Contains(string(res.Stderr), "unrecognized arguments: --bogus") {
		t.Errorf("usage error: %+v", res)
	}
}

func TestCancelled(t *testing.T) {
	r, _ := sandbox(t, "school")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.SearchSchools(ctx, "HTL"); KindOf(err) != KindCancelled {
		t.Errorf("err = %v (%s)", err, KindOf(err))
	}
}

func TestConcurrentCalls(t *testing.T) {
	r, _ := sandbox(t, "school")
	if _, err := r.Login(context.Background(), Account{URL: loginURL, Username: "erika", Password: "s3cret"}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); _, _ = r.Fetch(context.Background(), Options{}, day, day) }()
		go func() { defer wg.Done(); _, _ = r.Who(context.Background(), Options{}, "TCH1") }()
	}
	wg.Wait()
}

func TestErrorOf(t *testing.T) {
	e := ErrorOf(Result{ExitCode: 3, Stderr: []byte("10:05:00 [INFO ] untis.x: trying\nuntis: login failed: bad password\n")}, false)
	if e.Kind != KindLogin || e.Msg != "login failed: bad password" {
		t.Errorf("%+v", e)
	}
	e = ErrorOf(Result{ExitCode: 2, Stdout: []byte("untis init: --list needs --search NAME\n")}, true)
	if e.Kind != KindBadRequest || e.Msg != "--list needs --search NAME" {
		t.Errorf("%+v", e)
	}
	if e := ErrorOf(Result{ExitCode: 7}, false); e.Kind != KindInternal || e.Msg == "" {
		t.Errorf("%+v", e)
	}
}

func TestFetchArgs(t *testing.T) {
	o := Options{ConfigPath: "/c.json", EnvPath: "/.env", Transport: "http", MaxAge: "5m", Extra: []string{"--long"}}
	want := "--config /c.json --env /.env --transport http --json - --from 2026-10-06 --to 2026-10-07 --max-age 5m --long"
	if got := strings.Join(o.FetchArgs(day, day.AddDate(0, 0, 1)), " "); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	o.Offline = true
	if got := strings.Join(o.FetchArgs(day, day), " "); !strings.Contains(got, "--offline") || strings.Contains(got, "--max-age") {
		t.Errorf("offline: %s", got)
	}
}
