// Package pydate provides Python's datetime.date and naive
// datetime.datetime semantics: ISO parsing as date.fromisoformat /
// datetime.fromisoformat (Python 3.11+), weekday() with Monday = 0,
// isocalendar(), the strftime directives the CLI uses, and the
// constructor's range errors.
package pydate

import (
	"errors"

	"fmt"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"strings"
	"time"
)

// Date is a calendar date (datetime.date).
type Date struct{ t time.Time }

// DateTime is a naive date and time (datetime.datetime without tzinfo).
type DateTime struct{ t time.Time }

// New is date(year, month, day) with Python's range errors.
func New(year, month, day int) (Date, error) {
	if year < 1 || year > 9999 {
		return Date{}, fmt.Errorf("year %d is out of range", year)
	}
	if month < 1 || month > 12 {
		return Date{}, errors.New("month must be in 1..12")
	}
	if day < 1 || day > daysIn(year, month) {
		return Date{}, errors.New("day is out of range for month")
	}
	return Date{time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)}, nil
}

// MustDate is New for values known to be valid.
func MustDate(year, month, day int) Date {
	d, err := New(year, month, day)
	if err != nil {
		panic(err)
	}
	return d
}

func daysIn(year, month int) int {
	return time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func isLeap(y int) bool { return y%4 == 0 && (y%100 != 0 || y%400 == 0) }

// Year, Month and Day return the components.
func (d Date) Year() int  { return d.t.Year() }
func (d Date) Month() int { return int(d.t.Month()) }
func (d Date) Day() int   { return d.t.Day() }

// IsZero reports whether d is the zero Date (no date).
func (d Date) IsZero() bool { return d.t.IsZero() }

// Weekday is date.weekday(): Monday = 0 … Sunday = 6.
func (d Date) Weekday() int { return (int(d.t.Weekday()) + 6) % 7 }

// AddDays is d + timedelta(days=n).
func (d Date) AddDays(n int) Date { return Date{d.t.AddDate(0, 0, n)} }

// Sub is (d - o).days.
func (d Date) Sub(o Date) int { return int(d.t.Sub(o.t).Hours() / 24) }

// Before, After and Equal compare dates.
func (d Date) Before(o Date) bool { return d.t.Before(o.t) }
func (d Date) After(o Date) bool  { return d.t.After(o.t) }
func (d Date) Equal(o Date) bool  { return d.t.Equal(o.t) }

// Compare returns -1, 0 or 1.
func (d Date) Compare(o Date) int { return d.t.Compare(o.t) }

// ISO is date.isoformat().
func (d Date) ISO() string { return fmt.Sprintf("%04d-%02d-%02d", d.Year(), d.Month(), d.Day()) }

// ISOCalendar returns (ISO year, ISO week).
func (d Date) ISOCalendar() (int, int) { return d.t.ISOWeek() }

// Strftime formats with %Y %m %d %H %M %S %%.
func (d Date) Strftime(f string) string { return strftime(d.t, f) }

// MinDate returns the earlier date.
func MinDate(a, b Date) Date {
	if b.Before(a) {
		return b
	}
	return a
}

// MaxDate returns the later date.
func MaxDate(a, b Date) Date {
	if b.After(a) {
		return b
	}
	return a
}

func invalid(s string) error {
	//lint:ignore ST1005 the text of Python's exception
	return fmt.Errorf("Invalid isoformat string: %s", pyjson.StrRepr(s))
}

// FromISO is date.fromisoformat(s).
func FromISO(s string) (Date, error) {
	if n := len(s); n != 7 && n != 8 && n != 10 {
		return Date{}, invalid(s)
	}
	y, m, d, ok := parseISODate(s)
	if !ok {
		return Date{}, invalid(s)
	}
	return New(y, m, d)
}

func digits(s string, i, n int) (int, bool) {
	if i+n > len(s) {
		return 0, false
	}
	v := 0
	for k := i; k < i+n; k++ {
		c := s[k]
		if c < '0' || c > '9' {
			return 0, false
		}
		v = v*10 + int(c-'0')
	}
	return v, true
}

// parseISODate mirrors CPython's parse_isoformat_date (ASCII digits only;
// trailing characters after the parsed fields are not checked).
func parseISODate(s string) (year, month, day int, ok bool) {
	year, ok = digits(s, 0, 4)
	if !ok {
		return
	}
	p := 4
	sep := p < len(s) && s[p] == '-'
	if sep {
		p++
	}
	if p < len(s) && s[p] == 'W' {
		p++
		week, ok2 := digits(s, p, 2)
		if !ok2 {
			return 0, 0, 0, false
		}
		p += 2
		wday := 1
		if p < len(s) {
			if sep {
				if s[p] != '-' {
					return 0, 0, 0, false
				}
				p++
			}
			wday, ok2 = digits(s, p, 1)
			if !ok2 {
				return 0, 0, 0, false
			}
		}
		y, m, d, ok3 := isoToYMD(year, week, wday)
		return y, m, d, ok3
	}
	month, ok = digits(s, p, 2)
	if !ok {
		return
	}
	p += 2
	if sep {
		if p >= len(s) || s[p] != '-' {
			return 0, 0, 0, false
		}
		p++
	}
	day, ok = digits(s, p, 2)
	return
}

func isoToYMD(year, week, wday int) (int, int, int, bool) {
	if week <= 0 || week >= 53 {
		long := false
		if year >= 1 {
			jan1 := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC).Weekday()
			long = jan1 == time.Thursday || (jan1 == time.Wednesday && isLeap(year))
		}
		if !(week == 53 && long) {
			return 0, 0, 0, false
		}
	}
	if wday <= 0 || wday >= 8 {
		return 0, 0, 0, false
	}
	// Monday of ISO week 1: the week with the year's first Thursday.
	jan4 := time.Date(year, 1, 4, 0, 0, 0, 0, time.UTC)
	monday := jan4.AddDate(0, 0, -((int(jan4.Weekday()) + 6) % 7))
	t := monday.AddDate(0, 0, (week-1)*7+wday-1)
	return t.Year(), int(t.Month()), t.Day(), true
}

// NewDateTime is datetime(y, m, d, H, M, S).
func NewDateTime(y, m, d, hh, mm, ss int) DateTime {
	return DateTime{time.Date(y, time.Month(m), d, hh, mm, ss, 0, time.UTC)}
}

// FromTime takes the wall clock of t as a naive datetime.
func FromTime(t time.Time) DateTime {
	return DateTime{time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(),
		t.Nanosecond()/1000*1000, time.UTC)}
}

// FromTimestamp is datetime.fromtimestamp(ts) in the local time zone.
func FromTimestamp(ts float64) DateTime {
	sec := int64(ts)
	if float64(sec) > ts {
		sec--
	}
	us := int64((ts - float64(sec)) * 1e6)
	return FromTime(time.Unix(sec, us*1000).In(time.Local))
}

// Date is datetime.date().
func (t DateTime) Date() Date {
	return Date{time.Date(t.t.Year(), t.t.Month(), t.t.Day(), 0, 0, 0, 0, time.UTC)}
}

// IsZero reports whether t is the zero DateTime (no time).
func (t DateTime) IsZero() bool { return t.t.IsZero() }

// AddSeconds is t + timedelta(seconds=n).
func (t DateTime) AddSeconds(n float64) DateTime {
	return DateTime{t.t.Add(time.Duration(n * float64(time.Second)))}
}

// Sub is (t - o).total_seconds().
func (t DateTime) Sub(o DateTime) float64 { return t.t.Sub(o.t).Seconds() }

// Strftime formats with %Y %m %d %H %M %S %%.
func (t DateTime) Strftime(f string) string { return strftime(t.t, f) }

// ISO is datetime.isoformat() (microseconds only when non-zero).
func (t DateTime) ISO() string {
	s := t.ISOSeconds()
	if us := t.t.Nanosecond() / 1000; us != 0 {
		s += fmt.Sprintf(".%06d", us)
	}
	return s
}

// ISOSeconds is datetime.isoformat(timespec="seconds").
func (t DateTime) ISOSeconds() string { return strftime(t.t, "%Y-%m-%dT%H:%M:%S") }

// DateTimeFromISO is datetime.fromisoformat(s) for naive values: a date
// (see FromISO) optionally followed by one separator character and
// HH[:MM[:SS[.ffffff]]] (or the basic forms without colons).
func DateTimeFromISO(s string) (DateTime, error) {
	datePart, timePart := s, ""
	if len(s) > 10 {
		// The separator may be any character at position 10 (or after a
		// 7/8 character date when that parses).
		for _, n := range []int{10, 8, 7} {
			if len(s) > n {
				if _, err := FromISO(s[:n]); err == nil {
					datePart, timePart = s[:n], s[n+1:]
					break
				}
			}
		}
	}
	d, err := FromISO(datePart)
	if err != nil {
		return DateTime{}, invalid(s)
	}
	hh, mm, ss, us := 0, 0, 0, 0
	if timePart != "" || len(datePart) < len(s) {
		var ok bool
		hh, mm, ss, us, ok = parseISOTime(timePart)
		if !ok {
			return DateTime{}, invalid(s)
		}
	}
	return DateTime{time.Date(d.Year(), time.Month(d.Month()), d.Day(), hh, mm, ss, us*1000,
		time.UTC)}, nil
}

func parseISOTime(s string) (hh, mm, ss, us int, ok bool) {
	p := 0
	read := func() (int, bool) {
		v, ok := digits(s, p, 2)
		if ok {
			p += 2
		}
		return v, ok
	}
	if hh, ok = read(); !ok {
		return
	}
	colon := p < len(s) && s[p] == ':'
	for i, dst := range []*int{&mm, &ss} {
		if p >= len(s) {
			break
		}
		if colon {
			if s[p] != ':' {
				return 0, 0, 0, 0, false
			}
			p++
		}
		if *dst, ok = read(); !ok {
			return 0, 0, 0, 0, false
		}
		_ = i
	}
	if p < len(s) && (s[p] == '.' || s[p] == ',') {
		p++
		start := p
		for p < len(s) && s[p] >= '0' && s[p] <= '9' {
			p++
		}
		frac := s[start:p]
		if frac == "" {
			return 0, 0, 0, 0, false
		}
		frac = (frac + "000000")[:6]
		us, _ = digits(frac, 0, 6)
	}
	if p != len(s) || hh > 23 || mm > 59 || ss > 59 {
		return 0, 0, 0, 0, false
	}
	return hh, mm, ss, us, true
}

func strftime(t time.Time, f string) string {
	var b strings.Builder
	for i := 0; i < len(f); i++ {
		if f[i] != '%' || i+1 == len(f) {
			b.WriteByte(f[i])
			continue
		}
		i++
		switch f[i] {
		case 'Y':
			fmt.Fprintf(&b, "%04d", t.Year())
		case 'm':
			fmt.Fprintf(&b, "%02d", int(t.Month()))
		case 'd':
			fmt.Fprintf(&b, "%02d", t.Day())
		case 'H':
			fmt.Fprintf(&b, "%02d", t.Hour())
		case 'M':
			fmt.Fprintf(&b, "%02d", t.Minute())
		case 'S':
			fmt.Fprintf(&b, "%02d", t.Second())
		case '%':
			b.WriteByte('%')
		default:
			b.WriteByte('%')
			b.WriteByte(f[i])
		}
	}
	return b.String()
}
