package live

import (
	"testing"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

func TestGolden(t *testing.T) {
	golden.RunFunc(t, "live", "parse_interval", func(c golden.Case) pyjson.Value {
		n, err := ParseInterval(pyjson.AsString(c.Arg(0)))
		return golden.Result(int64(n), err)
	})
	golden.RunFunc(t, "live", "color_mode", func(c golden.Case) pyjson.Value {
		return ColorMode(pyjson.AsString(c.Arg(0)), c.Arg(1).(bool), pyjson.AsObject(c.Arg(2)).Has("NO_COLOR"))
	})
	golden.RunFunc(t, "live", "format_interval", func(c golden.Case) pyjson.Value {
		return FormatInterval(golden.Int(c.Arg(0)))
	})
	golden.RunFunc(t, "live", "footer", func(c golden.Case) pyjson.Value {
		var up *pydate.DateTime
		if v, ok := golden.OptDateTime(c.Arg(0)); ok {
			up = &v
		}
		var e *string
		if c.Arg(3) != nil {
			s := pyjson.AsString(c.Arg(3))
			e = &s
		}
		return Footer(up, golden.Int(c.Arg(1)), golden.DateTime(c.Arg(2)), e)
	})
	golden.RunFunc(t, "live", "frame", func(c golden.Case) pyjson.Value {
		return Frame(pyjson.AsString(c.Arg(0)), pyjson.AsString(c.Arg(1)), c.Arg(2).(bool))
	})
}
