// Package exporter is exporter.py: the payload as JSON files on disk.
package exporter

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/config"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/logx"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/privacy"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

// timestamped matches the files written by WriteJSON.
var timestamped = regexp.MustCompile(`^untis_\p{Nd}{8}_\p{Nd}{6}\.json$`)

// StripRaw removes every "raw" key, recursively.
func StripRaw(v pyjson.Value) pyjson.Value {
	switch x := v.(type) {
	case *pyjson.Object:
		out := pyjson.NewObject()
		for _, k := range x.Keys() {
			if k != "raw" {
				out.Set(k, StripRaw(x.Get(k)))
			}
		}
		return out
	case []pyjson.Value:
		out := make([]pyjson.Value, len(x))
		for i, e := range x {
			out[i] = StripRaw(e)
		}
		return out
	}
	return v
}

func maybeStrip(p pyjson.Value, keepRaw bool) pyjson.Value {
	if keepRaw {
		return p
	}
	return StripRaw(p)
}

// DumpJSON is the payload as JSON text, as it is written to the files.
func DumpJSON(payload pyjson.Value, pretty, keepRaw bool) string {
	if pretty {
		return pyjson.Dumps(maybeStrip(payload, keepRaw), pyjson.Pretty)
	}
	return pyjson.Dumps(maybeStrip(payload, keepRaw), pyjson.Compact)
}

// WriteJSON writes out_dir/untis_<timestamp>.json (mode 600).
func WriteJSON(payload pyjson.Value, outDir string, pretty, keepRaw bool, now pydate.DateTime, log logx.Named) (string, error) {
	if err := os.MkdirAll(outDir, 0o777); err != nil {
		return "", err
	}
	target := config.Join(outDir, "untis_"+now.Strftime("%Y%m%d_%H%M%S")+".json")
	if err := privacy.WritePrivateText(target, DumpJSON(payload, pretty, keepRaw)); err != nil {
		return "", err
	}
	if fi, err := os.Stat(target); err == nil {
		log.Infof("Wrote %s (%.1f KB)", target, float64(fi.Size())/1024)
	}
	return target, nil
}

// WriteLatest writes out_dir/latest.json (always indented).
func WriteLatest(payload pyjson.Value, outDir string, keepRaw bool) (string, error) {
	target := config.Join(outDir, "latest.json")
	if err := os.MkdirAll(filepath.Dir(target), 0o777); err != nil {
		return "", err
	}
	return target, privacy.WritePrivateText(target, pyjson.Dumps(maybeStrip(payload, keepRaw), pyjson.Pretty))
}

// Prune deletes all but the newest keep timestamped files (nil: keep all).
func Prune(outDir string, keep *int, log logx.Named) ([]string, error) {
	if keep == nil {
		return nil, nil
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return nil, nil
	}
	var files []string
	for _, e := range entries {
		p := config.Join(outDir, e.Name())
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && timestamped.MatchString(e.Name()) {
			files = append(files, p)
		}
	}
	slices.Sort(files)
	old := files
	if *keep > 0 {
		old = files[:max(len(files)-*keep, 0)]
	}
	for _, f := range old {
		if err := os.Remove(f); err != nil {
			return nil, err
		}
	}
	if len(old) > 0 {
		log.Infof("Deleted %d old JSON file(s) in %s", len(old), outDir)
	}
	return old, nil
}

// Export writes latest.json and, unless keep is 0, a timestamped file,
// then prunes to the newest keep files.
func Export(payload pyjson.Value, outDir string, pretty, keepRaw bool, keep *int, now pydate.DateTime, log logx.Named) ([]string, error) {
	var written []string
	if keep == nil || *keep != 0 {
		p, err := WriteJSON(payload, outDir, pretty, keepRaw, now, log)
		if err != nil {
			return nil, err
		}
		written = append(written, p)
	}
	p, err := WriteLatest(payload, outDir, keepRaw)
	if err != nil {
		return nil, err
	}
	written = append(written, p)
	if _, err := Prune(outDir, keep, log); err != nil {
		return nil, err
	}
	return written, nil
}
