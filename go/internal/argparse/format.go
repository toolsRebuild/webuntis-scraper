package argparse

import (
	"regexp"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
)

// Width is the formatter width source: COLUMNS from the environment, else
// the terminal, else 80 (shutil.get_terminal_size). Set by the CLI.
var Width = func() int { return 80 }

var asciiWS = regexp.MustCompile(`[ \t\n\r\f\v]+`)

type formatter struct {
	prog            string
	width           int
	maxHelpPosition int
	indent          int
	actionMaxLength int
}

func newFormatter(prog string) *formatter {
	w := Width() - 2
	return &formatter{prog: prog, width: w, maxHelpPosition: min(24, max(w-20, 4))}
}

func metavar(a *Action) string {
	switch {
	case a.Metavar != "":
		return a.Metavar
	case a.Choices != nil:
		return "{" + strings.Join(a.Choices, ",") + "}"
	}
	return strings.ToUpper(a.Dest)
}

func formatArgs(a *Action) string {
	if a.Optional {
		return "[" + metavar(a) + "]"
	}
	return metavar(a)
}

func invocation(a *Action) string {
	if a.nargsZero() {
		return strings.Join(a.Flags, ", ")
	}
	return strings.Join(a.Flags, ", ") + " " + formatArgs(a)
}

func (p *Parser) usageParts() []string {
	inGroup := map[*Action]bool{}
	type ins struct {
		start, end int
	}
	var inserts []ins
	for _, m := range p.mutexes {
		start := -1
		for i, a := range p.actions {
			if a == m.actions[0] {
				start = i
				break
			}
		}
		if start < 0 {
			continue
		}
		end := start + len(m.actions)
		if end <= len(p.actions) && equalActions(p.actions[start:end], m.actions) {
			for _, a := range m.actions {
				inGroup[a] = true
			}
			inserts = append(inserts, ins{start, end})
		}
	}
	parts := make([]*string, len(p.actions))
	for i, a := range p.actions {
		var part string
		switch {
		case a.Kind == BooleanOptional:
			part = strings.Join(a.Flags, " | ")
		case a.nargsZero():
			part = a.Flags[0]
		default:
			part = a.Flags[0] + " " + formatArgs(a)
		}
		if !inGroup[a] {
			part = "[" + part + "]"
		}
		parts[i] = &part
	}
	// groups, from the last to the first
	for k := len(inserts) - 1; k >= 0; k-- {
		start, end := inserts[k].start, inserts[k].end
		var gp []string
		for _, s := range parts[start:end] {
			if s != nil {
				gp = append(gp, *s)
			}
		}
		gp[0] = "[" + gp[0]
		gp[len(gp)-1] += "]"
		for i, s := range gp[:len(gp)-1] {
			v := s + " |"
			parts[start+i] = &v
		}
		last := gp[len(gp)-1]
		parts[start+len(gp)-1] = &last
		for i := start + len(gp); i < end; i++ {
			parts[i] = nil
		}
	}
	var out []string
	for _, s := range parts {
		if s != nil {
			out = append(out, *s)
		}
	}
	return out
}

func equalActions(a, b []*Action) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (f *formatter) formatUsage(p *Parser) string {
	prefix := "usage: "
	prog := f.prog
	parts := p.usageParts()
	usage := strings.Join(append([]string{prog}, parts...), " ")
	textWidth := f.width - f.indent
	if pytext.Len(prefix)+pytext.Len(usage) > textWidth {
		getLines := func(parts []string, indent string, withPrefix bool) []string {
			var lines []string
			var line []string
			lineLen := pytext.Len(indent) - 1
			if withPrefix {
				lineLen = pytext.Len(prefix) - 1
			}
			for _, part := range parts {
				if lineLen+1+pytext.Len(part) > textWidth && len(line) > 0 {
					lines = append(lines, indent+strings.Join(line, " "))
					line = nil
					lineLen = pytext.Len(indent) - 1
				}
				line = append(line, part)
				lineLen += pytext.Len(part) + 1
			}
			if len(line) > 0 {
				lines = append(lines, indent+strings.Join(line, " "))
			}
			if withPrefix && len(lines) > 0 {
				lines[0] = pytext.Slice(lines[0], pytext.Len(indent), pytext.Len(lines[0]))
			}
			return lines
		}
		var lines []string
		if float64(pytext.Len(prefix)+pytext.Len(prog)) <= 0.75*float64(textWidth) {
			indent := strings.Repeat(" ", pytext.Len(prefix)+pytext.Len(prog)+1)
			if len(parts) > 0 {
				lines = getLines(append([]string{prog}, parts...), indent, true)
			} else {
				lines = []string{prog}
			}
		} else {
			indent := strings.Repeat(" ", pytext.Len(prefix))
			lines = getLines(parts, indent, false)
			if len(lines) > 1 {
				lines = getLines(parts, indent, false)
			}
			lines = append([]string{prog}, lines...)
		}
		usage = strings.Join(lines, "\n")
	}
	return prefix + usage + "\n\n"
}

func (f *formatter) formatText(text string) string {
	if text == "" {
		return ""
	}
	width := max(f.width-f.indent, 11)
	indent := strings.Repeat(" ", f.indent)
	text = strings.TrimSpace(asciiWS.ReplaceAllString(text, " "))
	return pytext.Wrapper{Width: width, InitialIndent: indent, SubsequentIndent: indent}.Fill(text) + "\n\n"
}

func (f *formatter) formatAction(a *Action) string {
	helpPosition := min(f.actionMaxLength+2, f.maxHelpPosition)
	helpWidth := max(f.width-helpPosition, 11)
	actionWidth := helpPosition - f.indent - 2
	header := invocation(a)
	ind := strings.Repeat(" ", f.indent)
	var b strings.Builder
	indentFirst := 0
	switch {
	case a.Help == "":
		b.WriteString(ind + header + "\n")
	case pytext.Len(header) <= actionWidth:
		b.WriteString(ind + pytext.Ljust(header, actionWidth) + "  ")
	default:
		b.WriteString(ind + header + "\n")
		indentFirst = helpPosition
	}
	if strings.TrimSpace(a.Help) != "" {
		text := strings.TrimSpace(asciiWS.ReplaceAllString(a.Help, " "))
		lines := pytext.Wrap(text, helpWidth)
		if len(lines) > 0 {
			b.WriteString(strings.Repeat(" ", indentFirst) + lines[0] + "\n")
			for _, l := range lines[1:] {
				b.WriteString(strings.Repeat(" ", helpPosition) + l + "\n")
			}
		}
	} else if !strings.HasSuffix(b.String(), "\n") {
		b.WriteString("\n")
	}
	return b.String()
}

// FormatUsage is format_usage().
func (p *Parser) FormatUsage() string {
	f := newFormatter(p.Prog)
	return finish(f.formatUsage(p))
}

func finish(help string) string {
	if help == "" {
		return ""
	}
	for strings.Contains(help, "\n\n\n") {
		help = strings.ReplaceAll(help, "\n\n\n", "\n\n")
	}
	return strings.Trim(help, "\n") + "\n"
}

func (p *Parser) formatText(text string) string {
	f := newFormatter(p.Prog)
	return finish(f.formatText(text))
}

// FormatHelp is format_help().
func (p *Parser) FormatHelp() string {
	f := newFormatter(p.Prog)
	// add_argument: the longest invocation over all sections (indent 2)
	for _, g := range p.groups {
		for _, a := range g.actions {
			f.actionMaxLength = max(f.actionMaxLength, pytext.Len(invocation(a))+2)
		}
	}
	var b strings.Builder
	b.WriteString(f.formatUsage(p))
	b.WriteString(f.formatText(p.Description))
	for _, g := range p.groups {
		f.indent += 2
		var items strings.Builder
		items.WriteString(f.formatText(g.Description))
		for _, a := range g.actions {
			items.WriteString(f.formatAction(a))
		}
		f.indent -= 2
		if items.Len() == 0 {
			continue
		}
		b.WriteString("\n" + strings.Repeat(" ", f.indent) + g.Title + ":\n" + items.String() + "\n")
	}
	b.WriteString(f.formatText(p.Epilog))
	return finish(b.String())
}

// UsageError renders parser.error(message): the usage and the message,
// as printed to stderr.
func (p *Parser) UsageError(message string) string {
	return p.FormatUsage() + p.Prog + ": error: " + message + "\n"
}
