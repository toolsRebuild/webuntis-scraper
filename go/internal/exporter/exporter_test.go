package exporter

import (
	"testing"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

func TestGolden(t *testing.T) {
	golden.RunFunc(t, "exporter", "dump_json", func(c golden.Case) pyjson.Value {
		pretty, keepRaw := true, false
		if v, ok := c.Kw("pretty"); ok {
			pretty = v.(bool)
		}
		if v, ok := c.Kw("keep_raw"); ok {
			keepRaw = v.(bool)
		}
		return DumpJSON(c.Arg(0), pretty, keepRaw)
	})
	golden.RunFunc(t, "exporter", "_strip_raw", func(c golden.Case) pyjson.Value {
		return StripRaw(c.Arg(0))
	})
}
