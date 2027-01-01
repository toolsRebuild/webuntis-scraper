package mobilekey

import (
	"testing"
	"time"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

func TestGolden(t *testing.T) {
	golden.RunFunc(t, "mobile_key", "one_time_code", func(c golden.Case) pyjson.Value {
		code, err := OneTimeCode(pyjson.AsString(c.Arg(0)), time.Unix(int64(golden.Int(c.Arg(1))), 0))
		return golden.Result(code, err)
	})
	golden.RunFunc(t, "mobile_key", "parse", func(c golden.Case) pyjson.Value {
		key, username, err := Parse(pyjson.AsString(c.Arg(0)))
		var user pyjson.Value
		if username != "" {
			user = username
		}
		return golden.Result([]pyjson.Value{key, user}, err)
	})
}
