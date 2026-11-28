package config

import (
	"testing"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

func TestResolveLanguageGolden(t *testing.T) {
	golden.RunFunc(t, "config", "resolve_language", func(c golden.Case) pyjson.Value {
		locale := ""
		if v, ok := c.ArgOrKw(1, "locale"); ok {
			locale = pyjson.AsString(v)
		}
		return golden.Result(ResolveLanguage(c.Arg(0), locale))
	})
}

func TestParseKeepGolden(t *testing.T) {
	golden.RunFunc(t, "config", "parse_keep", func(c golden.Case) pyjson.Value {
		k, err := ParseKeep(c.Arg(0))
		if err != nil {
			return golden.Error(err)
		}
		if k == nil {
			return nil
		}
		return int64(*k)
	})
}

func TestCoerceBoolGolden(t *testing.T) {
	golden.RunFunc(t, "config", "_coerce_bool", func(c golden.Case) pyjson.Value {
		return CoerceBool(c.Arg(0), c.Arg(1).(bool))
	})
}

func TestDerivedURLsGolden(t *testing.T) {
	golden.RunFunc(t, "config", "ScraperConfig", func(c golden.Case) pyjson.Value {
		kw := pyjson.AsObject(c.Arg(0))
		cfg := &ScraperConfig{Server: kw.GetStr("server"), School: kw.GetStr("school"),
			BaseURL: kw.GetStr("base_url")}
		cfg.DerivedURLs()
		return pyjson.Obj("server", cfg.Server, "school", cfg.School, "base_url", cfg.BaseURL,
			"login_url", cfg.LoginURL)
	})
}
