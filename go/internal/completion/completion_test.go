package completion

import (
	"testing"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

func TestGolden(t *testing.T) {
	golden.RunFunc(t, "completion", "short_help", func(c golden.Case) pyjson.Value {
		limit := 70
		if v, ok := c.ArgOrKw(1, "limit"); ok {
			limit = golden.Int(v)
		}
		return ShortHelp(pyjson.AsString(c.Arg(0)), limit)
	})
	golden.RunFunc(t, "completion", "Option", func(c golden.Case) pyjson.Value {
		o := Option{Flags: golden.StrList(pyjson.AsObject(c.Arg(0)).Get("flags"))}
		return pyjson.Obj("long", golden.Strs(o.Long()), "short", golden.Strs(o.Short()))
	})
}
