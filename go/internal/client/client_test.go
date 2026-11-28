package client

import (
	"testing"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

func TestGolden(t *testing.T) {
	golden.RunFunc(t, "untis_client", "_weeks", func(c golden.Case) pyjson.Value {
		out := []pyjson.Value{}
		for _, w := range Weeks(golden.Date(c.Arg(0)), golden.Date(c.Arg(1))) {
			out = append(out, []pyjson.Value{golden.DateV(w.Start), golden.DateV(w.End)})
		}
		return out
	})
	golden.RunFunc(t, "untis_client", "_decode_jwt_claims", func(c golden.Case) pyjson.Value {
		if o := DecodeJWTClaims(pyjson.AsString(c.Arg(0))); o != nil {
			return o
		}
		return nil
	})
	golden.RunFunc(t, "untis_client", "_time_grid", func(c golden.Case) pyjson.Value {
		return TimeGrid(pyjson.AsObject(c.Arg(0)))
	})
	golden.RunFunc(t, "untis_client", "_with_reasons", func(c golden.Case) pyjson.Value {
		return WithReasons(pyjson.AsList(c.Arg(0)), pyjson.AsList(c.Arg(1)))
	})
	golden.RunFunc(t, "untis_client", "_school_year_bound", func(c golden.Case) pyjson.Value {
		if d, ok := SchoolYearBound(pyjson.AsObject(c.Arg(0)), pyjson.AsString(c.Arg(1))); ok {
			return golden.DateV(d)
		}
		return nil
	})
}
