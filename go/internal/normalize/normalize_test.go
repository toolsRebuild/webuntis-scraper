package normalize

import (
	"testing"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

func TestGolden(t *testing.T) {
	one := func(fn func(*pyjson.Object) *pyjson.Object) func(golden.Case) pyjson.Value {
		return func(c golden.Case) pyjson.Value { return fn(pyjson.AsObject(c.Arg(0))) }
	}
	golden.RunFunc(t, "normalize", "normalize_timetable_lesson", one(TimetableLesson))
	golden.RunFunc(t, "normalize", "normalize_exam", one(Exam))
	golden.RunFunc(t, "normalize", "normalize_homework", one(Homework))
	golden.RunFunc(t, "normalize", "normalize_absence", one(Absence))
	golden.RunFunc(t, "normalize", "normalize_message", one(Message))
	golden.RunFunc(t, "normalize", "normalize_timetable_grid", func(c golden.Case) pyjson.Value {
		own, ok := golden.Set(c.Arg(1))
		return TimetableGrid(pyjson.AsObject(c.Arg(0)), own, ok)
	})
	golden.RunFunc(t, "normalize", "_untis_date", func(c golden.Case) pyjson.Value { return UntisDate(c.Arg(0)) })
	golden.RunFunc(t, "normalize", "_untis_time", func(c golden.Case) pyjson.Value { return UntisTime(c.Arg(0)) })
	golden.RunFunc(t, "normalize", "_epoch_ms", func(c golden.Case) pyjson.Value { return EpochMS(c.Arg(0)) })
}
