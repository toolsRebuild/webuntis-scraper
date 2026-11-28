// Package filters is filters.py: --only / --except filter the views by
// subject (short or long name, case-insensitive).
package filters

import (
	"slices"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/config"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
)

// ParseSubjects turns "MATH, eng" into ["math", "eng"]; empty is an error.
func ParseSubjects(text string) ([]string, error) {
	var terms []string
	for _, t := range strings.Split(text, ",") {
		if s := pytext.Strip(t); s != "" {
			terms = append(terms, pytext.Lower(s))
		}
	}
	if len(terms) == 0 {
		return nil, &config.ValueError{Msg: "expected one or more subjects, e.g. MATH or MATH,ENG"}
	}
	return terms, nil
}

// SubjectNames returns the lower-case short and long names of an
// entry's subjects (a set, in first-seen order).
func SubjectNames(item *pyjson.Object) []string {
	var names []string
	for _, sv := range item.GetList("subjects") {
		s := pyjson.AsObject(sv)
		for _, key := range []string{"short", "long"} {
			if v := s.Get(key); pyjson.Truthy(v) {
				n := pytext.Lower(pytext.Strip(pyjson.Str(v)))
				if !slices.Contains(names, n) {
					names = append(names, n)
				}
			}
		}
	}
	return names
}

func intersects(a, b []string) bool {
	for _, x := range a {
		if slices.Contains(b, x) {
			return true
		}
	}
	return false
}

// Keep reports whether item passes --only (any of the subjects) and
// --except (none of them).
func Keep(item *pyjson.Object, only, exclude []string) bool {
	names := SubjectNames(item)
	if len(only) > 0 && !intersects(names, only) {
		return false
	}
	return !(len(exclude) > 0 && intersects(names, exclude))
}

func keepList(items []pyjson.Value, only, exclude []string) []pyjson.Value {
	out := []pyjson.Value{}
	for _, x := range items {
		if Keep(pyjson.AsObject(x), only, exclude) {
			out = append(out, x)
		}
	}
	return out
}

// FilterPayload returns a copy of the payload with only the matching
// timetable entries, exams and homework; without filters the payload
// itself.
func FilterPayload(payload *pyjson.Object, only, exclude []string) *pyjson.Object {
	if len(only) == 0 && len(exclude) == 0 {
		return payload
	}
	out := pyjson.DeepCopy(payload).(*pyjson.Object)
	if tt := out.GetObj("timetable"); tt != nil && !tt.Has("error") {
		for _, dv := range tt.GetList("days") {
			day := pyjson.AsObject(dv)
			day.Set("entries", keepList(day.GetList("entries"), only, exclude))
		}
		if tt.Has("lessons") {
			tt.Set("lessons", keepList(tt.GetList("lessons"), only, exclude))
		}
	}
	if exams := out.GetObj("exams"); exams != nil && exams.Has("exams") {
		exams.Set("exams", keepList(exams.GetList("exams"), only, exclude))
	}
	if hw := out.GetObj("homework"); hw != nil && hw.Has("items") {
		hw.Set("items", keepList(hw.GetList("items"), only, exclude))
	}
	return out
}
