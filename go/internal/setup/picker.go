package setup

import (
	"errors"
	"fmt"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
)

// Picker settings (school_picker.py).
const (
	MinQuery = 2    // shorter queries aren't sent
	Debounce = 0.25 // seconds without typing before searching
	MaxRows  = 10   // matches shown at once
)

// Key names of parse_keys.
const (
	KeyUp        = "up"
	KeyDown      = "down"
	KeyEnter     = "enter"
	KeyBackspace = "backspace"
	KeyCancel    = "cancel"
	KeyClear     = "clear"
)

var keys = map[string]string{
	"\r": KeyEnter, "\n": KeyEnter, "\x7f": KeyBackspace, "\x08": KeyBackspace, "\x03": KeyCancel,
	"\x1b": KeyCancel, "\x04": KeyCancel, "\x10": KeyUp, "\x0e": KeyDown, "\x15": KeyClear,
	"\x1b[A": KeyUp, "\x1b[B": KeyDown, "\x1bOA": KeyUp, "\x1bOB": KeyDown,
}

// ErrCancelled is KeyboardInterrupt (Esc / Ctrl-C in the picker, Ctrl-C at a prompt).
var ErrCancelled = errors.New("cancelled")

// SearchFunc is the school search: matches or an error (*SetupError for
// "too many"/server errors, anything else for network problems).
type SearchFunc func(term string) ([]*pyjson.Object, error)

// LooksLikeURL reports whether the picker input is a pasted URL.
func LooksLikeURL(text string) bool {
	t := pytext.Lower(pytext.Strip(text))
	return strings.Contains(t, "://") || strings.Contains(t, ".webuntis.com")
}

// Describe is "Name (address)" of a search result.
func Describe(s *pyjson.Object) string {
	out := pyjson.OrStr(pyjson.Or(s.Get("displayName"), pyjson.Or(s.Get("loginName"), "?")))
	if where := pyjson.OrStr(s.Get("address")); where != "" {
		out += " (" + where + ")"
	}
	return out
}

type cached struct {
	results []*pyjson.Object
	message string
}

// Picker is the state of the live school search (no terminal I/O).
type Picker struct {
	search   SearchFunc
	Query    string
	Results  []*pyjson.Object
	Selected int
	Message  string
	cache    map[string]cached
	searched *string
}

// NewPicker returns a picker with an initial query.
func NewPicker(search SearchFunc, query string) *Picker {
	return &Picker{search: search, Query: query, Results: []*pyjson.Object{}, cache: map[string]cached{}}
}

// Type appends the printable characters of text.
func (p *Picker) Type(text string) {
	for _, r := range text {
		if pyjson.IsPrintable(r) {
			p.Query += string(r)
		}
	}
}

// Backspace removes the last character.
func (p *Picker) Backspace() { p.Query = pytext.Slice(p.Query, 0, -1) }

// Clear empties the query.
func (p *Picker) Clear() { p.Query = "" }

// Move changes the selection (wrapping).
func (p *Picker) Move(delta int) {
	if n := len(p.Results); n > 0 {
		p.Selected = ((p.Selected+delta)%n + n) % n
	}
}

// Stale reports whether the list doesn't belong to the current query yet.
func (p *Picker) Stale() bool { return p.searched == nil || *p.searched != pytext.Strip(p.Query) }

// Refresh searches for the current query (cached per query).
func (p *Picker) Refresh() {
	term := pytext.Strip(p.Query)
	p.searched = &term
	p.Selected = 0
	if LooksLikeURL(term) {
		p.Results, p.Message = []*pyjson.Object{}, "Enter: use this URL"
		return
	}
	if pytext.Len(term) < MinQuery {
		p.Results = []*pyjson.Object{}
		p.Message = ""
		if term != "" {
			p.Message = "Keep typing…"
		}
		return
	}
	if _, ok := p.cache[term]; !ok {
		found, err := p.search(term)
		msg := ""
		var se *SetupError
		switch {
		case errors.As(err, &se):
			found = nil
			msg = se.Msg
			if strings.Contains(se.Msg, "too many") {
				msg = "Too many schools match, keep typing…"
			}
		case err != nil:
			found, msg = nil, "Search failed: "+err.Error()
		case len(found) == 0:
			msg = "No school matches " + pyjson.StrRepr(term)
		}
		if found == nil {
			found = []*pyjson.Object{}
		}
		p.cache[term] = cached{found, msg}
	}
	c := p.cache[term]
	p.Results, p.Message = c.results, c.message
}

// Choice is what Enter means now: ("url", text), ("school", result) or ("", nil).
func (p *Picker) Choice() (string, pyjson.Value) {
	term := pytext.Strip(p.Query)
	if LooksLikeURL(term) {
		return "url", term
	}
	if len(p.Results) > 0 && !p.Stale() {
		return "school", p.Results[p.Selected]
	}
	return "", nil
}

// Cut shortens text to width with "…".
func Cut(text string, width int) string {
	if pytext.Len(text) <= width {
		return text
	}
	return pytext.Head(text, max(width-1, 0)) + "…"
}

// Render returns the lines to show: matches/hint first, the input last.
func (p *Picker) Render(width, rows int) []string {
	var lines []string
	if n := len(p.Results); n > 0 {
		first := min(max(p.Selected-rows+1, 0), max(n-rows, 0))
		for i := first; i < min(first+rows, n); i++ {
			mark := "  "
			if i == p.Selected {
				mark = "▸ "
			}
			lines = append(lines, Cut(mark+Describe(p.Results[i]), width))
		}
		more := n - rows
		footer := fmt.Sprintf("%d found · ↑/↓ choose · Enter select · Esc cancel", n)
		if more > 0 {
			footer = fmt.Sprintf("(+%d more) ", more) + footer
		}
		lines = append(lines, Cut(footer, width))
	}
	if p.Message != "" {
		lines = append(lines, Cut(p.Message, width))
	}
	return append(lines, Cut("School: "+p.Query, width))
}

// ParseKeys splits typed input into keys (escape sequences and control
// keys as names, other characters as themselves).
func ParseKeys(text string) []string {
	r := []rune(text)
	var out []string
	for i := 0; i < len(r); {
		matched := false
		for _, seq := range []string{"\x1b[A", "\x1b[B", "\x1bOA", "\x1bOB"} {
			if strings.HasPrefix(string(r[i:]), seq) {
				out = append(out, keys[seq])
				i += len([]rune(seq))
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		if strings.HasPrefix(string(r[i:]), "\x1b[") {
			j := i + 2
			for j < len(r) && !pytext.IsAlpha(r[j]) && r[j] != '~' {
				j++
			}
			i = j + 1
			continue
		}
		if k, ok := keys[string(r[i])]; ok {
			out = append(out, k)
		} else {
			out = append(out, string(r[i]))
		}
		i++
	}
	return out
}

// ReadFunc returns typed text, or ok=false after the timeout (nil: wait
// forever). An error ends the loop.
type ReadFunc func(timeout *float64) (text string, ok bool, err error)

// RunPicker is the interactive loop; it returns ("url", text) or
// ("school", result), or ErrCancelled for Esc / Ctrl-C.
func RunPicker(p *Picker, read ReadFunc, write func(string), width int, clock func() float64) (string, pyjson.Value, error) {
	drawn := 0
	draw := func() {
		lines := p.Render(width, MaxRows)
		up := ""
		if drawn > 1 {
			up = fmt.Sprintf("\x1b[%dA", drawn-1)
		}
		write("\r" + up + "\x1b[J" + strings.Join(lines, "\r\n"))
		drawn = len(lines)
	}
	if p.Query != "" {
		p.Refresh()
	}
	draw()
	var typedAt *float64
	for {
		var timeout *float64
		if typedAt != nil {
			t := max(Debounce-(clock()-*typedAt), 0)
			timeout = &t
		}
		text, ok, err := read(timeout)
		if err != nil {
			return "", nil, err
		}
		if !ok {
			if typedAt != nil && p.Stale() {
				p.Refresh()
				draw()
			}
			typedAt = nil
			continue
		}
		now := func() *float64 { t := clock(); return &t }
		for _, key := range ParseKeys(text) {
			switch key {
			case KeyCancel:
				write("\r\n")
				return "", nil, ErrCancelled
			case KeyEnter:
				if p.Stale() {
					p.Refresh()
				}
				if kind, v := p.Choice(); kind != "" {
					write("\r\n")
					return kind, v, nil
				}
			case KeyUp:
				p.Move(-1)
			case KeyDown:
				p.Move(1)
			case KeyBackspace:
				p.Backspace()
				typedAt = now()
			case KeyClear:
				p.Clear()
				typedAt = now()
			default:
				p.Type(key)
				typedAt = now()
			}
		}
		draw()
	}
}
