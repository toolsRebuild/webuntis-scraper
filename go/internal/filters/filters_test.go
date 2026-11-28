package filters

import (
	"testing"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

func TestGolden(t *testing.T) {
	golden.RunFunc(t, "filters", "parse_subjects", func(c golden.Case) pyjson.Value {
		terms, err := ParseSubjects(pyjson.AsString(c.Arg(0)))
		return golden.Result(golden.Strs(terms), err)
	})
	golden.RunFunc(t, "filters", "subject_names", func(c golden.Case) pyjson.Value {
		return golden.SetV(SubjectNames(pyjson.AsObject(c.Arg(0))))
	})
	golden.RunFunc(t, "filters", "keep", func(c golden.Case) pyjson.Value {
		return Keep(pyjson.AsObject(c.Arg(0)), golden.StrList(c.Arg(1)), golden.StrList(c.Arg(2)))
	})
	golden.RunFunc(t, "filters", "filter_payload", func(c golden.Case) pyjson.Value {
		return FilterPayload(pyjson.AsObject(c.Arg(0)), golden.StrList(c.Arg(1)), golden.StrList(c.Arg(2)))
	})
}
