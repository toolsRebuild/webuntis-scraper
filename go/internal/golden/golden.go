// Package golden runs the golden files that tools/capture_golden.py
// generated from the Python implementation (go/testdata). It is only
// used by tests.
//
// Function cases live in testdata/func/<module>/<function>/<case>.input
// ({"args": [...], "kwargs": {...}}) and .golden (the result). Results are
// compared byte for byte in the canonical JSON of the capture script:
// dates as {"$date": iso}, datetimes as {"$datetime": iso}, sets as
// {"$set": [...]}, maps with non-string keys as {"$dict": [[k, v], ...]}
// and errors as {"$error": class, "message": text}.
package golden

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

// Dir returns the absolute path of go/testdata.
func Dir() string {
	wd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	for d := wd; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return filepath.Join(d, "testdata")
		}
		if filepath.Dir(d) == d {
			panic("go.mod not found above " + wd)
		}
	}
}

// Case is one function case.
type Case struct {
	Name   string
	Args   []pyjson.Value
	Kwargs *pyjson.Object
}

// Arg returns argument i (nil if there are fewer).
func (c Case) Arg(i int) pyjson.Value {
	if i < len(c.Args) {
		return c.Args[i]
	}
	return nil
}

// Kw returns keyword argument name and whether it was given.
func (c Case) Kw(name string) (pyjson.Value, bool) { return c.Kwargs.Lookup(name) }

// ArgOrKw returns positional argument i, or the keyword argument name.
func (c Case) ArgOrKw(i int, name string) (pyjson.Value, bool) {
	if i < len(c.Args) {
		return c.Args[i], true
	}
	return c.Kw(name)
}

// PyError is implemented by errors that name their Python exception class.
type PyError interface {
	error
	PyClass() string
}

// Error encodes err like the capture script ({"$error", "message"}).
func Error(err error) pyjson.Value {
	class := "ValueError"
	var pe PyError
	if errors.As(err, &pe) {
		class = pe.PyClass()
	}
	return pyjson.Obj("$error", class, "message", err.Error())
}

// Result encodes (value, err) of a call.
func Result(v pyjson.Value, err error) pyjson.Value {
	if err != nil {
		return Error(err)
	}
	return v
}

// DateV encodes a date.
func DateV(d pydate.Date) pyjson.Value { return pyjson.Obj("$date", d.ISO()) }

// DateTimeV encodes a datetime.
func DateTimeV(t pydate.DateTime) pyjson.Value { return pyjson.Obj("$datetime", t.ISO()) }

// SetV encodes a set of strings (sorted like the capture script: by their
// JSON text, which for strings is code point order).
func SetV(items []string) pyjson.Value {
	s := slices.Clone(items)
	slices.SortFunc(s, func(a, b string) int {
		return strings.Compare(pyjson.Dumps(a, pyjson.Default), pyjson.Dumps(b, pyjson.Default))
	})
	out := make([]pyjson.Value, len(s))
	for i, v := range s {
		out[i] = v
	}
	return pyjson.Obj("$set", out)
}

// Strs converts strings to a list value.
func Strs(s []string) []pyjson.Value {
	out := make([]pyjson.Value, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

// Date decodes {"$date": iso}.
func Date(v pyjson.Value) pydate.Date {
	d, err := pydate.FromISO(pyjson.AsObject(v).GetStr("$date"))
	if err != nil {
		panic(err)
	}
	return d
}

// OptDate decodes {"$date": iso} or null.
func OptDate(v pyjson.Value) (pydate.Date, bool) {
	if v == nil {
		return pydate.Date{}, false
	}
	return Date(v), true
}

// DateTime decodes {"$datetime": iso}.
func DateTime(v pyjson.Value) pydate.DateTime {
	t, err := pydate.DateTimeFromISO(pyjson.AsObject(v).GetStr("$datetime"))
	if err != nil {
		panic(err)
	}
	return t
}

// OptDateTime decodes {"$datetime": iso} or null.
func OptDateTime(v pyjson.Value) (pydate.DateTime, bool) {
	if v == nil {
		return pydate.DateTime{}, false
	}
	return DateTime(v), true
}

// StrList decodes a list of strings (null -> nil).
func StrList(v pyjson.Value) []string {
	var out []string
	for _, e := range pyjson.AsList(v) {
		out = append(out, pyjson.AsString(e))
	}
	return out
}

// Set decodes {"$set": [...]} of strings (null -> nil, ok false).
func Set(v pyjson.Value) ([]string, bool) {
	o := pyjson.AsObject(v)
	if o == nil {
		return nil, false
	}
	return StrList(o.Get("$set")), true
}

// Int decodes an integer argument.
func Int(v pyjson.Value) int {
	switch x := v.(type) {
	case int64:
		return int(x)
	case bool:
		if x {
			return 1
		}
	}
	return 0
}

func resolveRefs(v pyjson.Value, dir string) pyjson.Value {
	switch x := v.(type) {
	case []pyjson.Value:
		for i, e := range x {
			x[i] = resolveRefs(e, dir)
		}
	case *pyjson.Object:
		if x.Len() == 1 && x.Has("$ref") {
			return load(filepath.Join(dir, "shared", x.GetStr("$ref")+".json"))
		}
		for _, k := range x.Keys() {
			x.Set(k, resolveRefs(x.Get(k), dir))
		}
	}
	return v
}

func load(path string) pyjson.Value {
	data, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	v, err := pyjson.Loads(data)
	if err != nil {
		panic(fmt.Sprintf("%s: %v", path, err))
	}
	return v
}

// RunFunc runs every case of testdata/func/<module>/<function> through fn
// and compares the encoded result with the golden file.
func RunFunc(t *testing.T, module, function string, fn func(c Case) pyjson.Value) {
	t.Helper()
	t.Run(function, func(t *testing.T) { runFunc(t, module, function, fn) })
}

func runFunc(t *testing.T, module, function string, fn func(c Case) pyjson.Value) {
	t.Helper()
	funcDir := filepath.Join(Dir(), "func")
	dir := filepath.Join(funcDir, module, function)
	inputs, err := filepath.Glob(filepath.Join(dir, "*.input"))
	if err != nil || len(inputs) == 0 {
		t.Fatalf("no golden cases in %s", dir)
	}
	for _, in := range inputs {
		name := strings.TrimSuffix(filepath.Base(in), ".input")
		t.Run(name, func(t *testing.T) {
			raw := resolveRefs(load(in), funcDir)
			o := pyjson.AsObject(raw)
			c := Case{Name: name, Args: o.GetList("args"), Kwargs: o.GetObj("kwargs")}
			if c.Kwargs == nil {
				c.Kwargs = pyjson.NewObject()
			}
			got := pyjson.Dumps(fn(c), pyjson.Pretty) + "\n"
			want, err := os.ReadFile(strings.TrimSuffix(in, ".input") + ".golden")
			if err != nil {
				t.Fatal(err)
			}
			Compare(t, "result", got, string(want))
		})
	}
}

// Compare fails the test with a readable line diff when got != want.
func Compare(t *testing.T, what, got, want string) {
	t.Helper()
	if got == want {
		return
	}
	t.Errorf("%s differs from golden:\n%s", what, Diff(want, got))
}

// Diff returns a short unified-style diff of two texts (- want, + got).
func Diff(want, got string) string {
	w, g := strings.SplitAfter(want, "\n"), strings.SplitAfter(got, "\n")
	var b strings.Builder
	i := 0
	for i < len(w) && i < len(g) && w[i] == g[i] {
		i++
	}
	je, jg := len(w), len(g)
	for je > i && jg > i && w[je-1] == g[jg-1] {
		je--
		jg--
	}
	fmt.Fprintf(&b, "@@ line %d @@\n", i+1)
	for k := max(i-2, 0); k < i; k++ {
		fmt.Fprintf(&b, "  %q\n", w[k])
	}
	shown := 0
	for k := i; k < je && shown < 40; k, shown = k+1, shown+1 {
		fmt.Fprintf(&b, "- %q\n", w[k])
	}
	shown = 0
	for k := i; k < jg && shown < 40; k, shown = k+1, shown+1 {
		fmt.Fprintf(&b, "+ %q\n", g[k])
	}
	return b.String()
}

// UseUTC makes the local time zone UTC, as in the capture (TZ=UTC). Call
// it from TestMain of packages whose results depend on the time zone.
func UseUTC() { time.Local = time.UTC }

// CaptureNow is the fixed clock of the capture (date.today() / datetime.now()).
var CaptureNow = pydate.NewDateTime(2026, 10, 6, 10, 5, 0)

// KwBool returns a bool keyword argument (def when absent or None).
func (c Case) KwBool(name string, def bool) bool {
	if v, ok := c.Kw(name); ok && v != nil {
		return pyjson.Truthy(v)
	}
	return def
}

// KwInt returns an int keyword argument (def when absent or None).
func (c Case) KwInt(name string, def int) int {
	if v, ok := c.Kw(name); ok && v != nil {
		return Int(v)
	}
	return def
}

// KwStr returns a string keyword argument (def when absent or None).
func (c Case) KwStr(name, def string) string {
	if v, ok := c.Kw(name); ok && v != nil {
		return pyjson.AsString(v)
	}
	return def
}

// KwDate returns a date keyword argument (the capture's today by default).
func (c Case) KwDate(name string) pydate.Date {
	if v, ok := c.Kw(name); ok && v != nil {
		return Date(v)
	}
	return CaptureNow.Date()
}

// KwDateTime returns a datetime keyword argument (the capture's now by default).
func (c Case) KwDateTime(name string) pydate.DateTime {
	if v, ok := c.Kw(name); ok && v != nil {
		return DateTime(v)
	}
	return CaptureNow
}
