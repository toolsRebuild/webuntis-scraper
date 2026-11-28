package changes

import (
	"testing"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

func TestGolden(t *testing.T) {
	golden.RunFunc(t, "changes", "snapshot", func(c golden.Case) pyjson.Value {
		return Snapshot(pyjson.AsObject(c.Arg(0)), pyjson.AsString(c.Arg(1)), golden.DateTime(c.Arg(2)))
	})
	golden.RunFunc(t, "changes", "diff_payloads", func(c golden.Case) pyjson.Value {
		now := golden.DateTime(c.Arg(3))
		acc := pyjson.AsString(c.Arg(2))
		out := []pyjson.Value{}
		for _, ch := range Diff(Snapshot(pyjson.AsObject(c.Arg(0)), acc, now), Snapshot(pyjson.AsObject(c.Arg(1)), acc, now)) {
			out = append(out, ch.Value())
		}
		return out
	})
	golden.RunFunc(t, "changes", "format_change", func(c golden.Case) pyjson.Value {
		o := pyjson.AsObject(c.Arg(0))
		return FormatChange(Change{o.GetStr("date"), o.GetStr("time"), o.GetStr("subject"), o.GetStr("text")})
	})
}
