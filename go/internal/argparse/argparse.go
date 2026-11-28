// Package argparse re-implements the parts of Python's argparse (as of
// CPython 3.13) that the untis CLI uses, with the same parsing rules,
// error messages and help/usage formatting:
//
//   - optional arguments only (no positionals), prefix "-"
//   - store (nargs None or "?"), store_true, store_const, extend,
//     BooleanOptionalAction, help and version actions
//   - type functions, choices, metavars, SUPPRESS defaults
//   - abbreviations of long options, "--opt=value", "-xVALUE" and
//     clusters of single-dash flags
//   - argument groups and mutually exclusive groups
package argparse

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

// Kind is the action class.
type Kind int

// Action kinds.
const (
	Store Kind = iota
	StoreTrue
	StoreConst
	BooleanOptional
	Extend
	HelpAction
	VersionAction
)

type suppress struct{}

// Suppress is argparse.SUPPRESS as a default: the dest is left out of the
// namespace unless the option is given.
var Suppress any = suppress{}

// ArgumentTypeError is raised by type functions with a message of its own.
type ArgumentTypeError struct{ Msg string }

func (e *ArgumentTypeError) Error() string { return e.Msg }

// TypeFunc converts an argument string. Errors other than
// *ArgumentTypeError become "invalid <TypeName> value: '<arg>'".
type TypeFunc func(string) (any, error)

// Action is one option.
type Action struct {
	Flags    []string // option strings (BooleanOptional: with the --no- forms)
	Dest     string
	Kind     Kind
	Optional bool // nargs="?"
	Const    any
	Default  any
	Type     TypeFunc
	TypeName string
	Choices  []string
	Metavar  string
	Help     string
	Version  string
}

func (a *Action) nargsZero() bool {
	switch a.Kind {
	case StoreTrue, StoreConst, BooleanOptional, HelpAction, VersionAction:
		return true
	}
	return false
}

// name is _get_action_name.
func (a *Action) name() string { return strings.Join(a.Flags, "/") }

// Group is an argument group (title + description) in the help.
type Group struct {
	Title, Description string
	actions            []*Action
}

// Mutex is a mutually exclusive group.
type Mutex struct{ actions []*Action }

// Parser is an argparse.ArgumentParser.
type Parser struct {
	Prog        string
	Description string
	Epilog      string
	// ArgumentDefault is argument_default (nil or Suppress).
	ArgumentDefault any
	actions         []*Action
	groups          []*Group
	mutexes         []*Mutex
	optionKeys      []string
	options         map[string]*Action
}

// New returns a parser with the "positional arguments" and "options"
// groups (and -h/--help when addHelp).
func New(prog, description, epilog string, argumentDefault any, addHelp bool) *Parser {
	p := &Parser{Prog: prog, Description: description, Epilog: epilog, ArgumentDefault: argumentDefault,
		options: map[string]*Action{}}
	p.groups = []*Group{{Title: "positional arguments"}, {Title: "options"}}
	if addHelp {
		p.Add(&Action{Flags: []string{"-h", "--help"}, Kind: HelpAction, Dest: "==SUPPRESS==",
			Default: Suppress, Help: "show this help message and exit"}, nil, nil)
	}
	return p
}

// AddGroup adds an argument group.
func (p *Parser) AddGroup(title, description string) *Group {
	g := &Group{Title: title, Description: description}
	p.groups = append(p.groups, g)
	return g
}

// AddMutex adds a mutually exclusive group.
func (p *Parser) AddMutex() *Mutex {
	m := &Mutex{}
	p.mutexes = append(p.mutexes, m)
	return m
}

// NoDefault marks Action.Default as "not given" (add_argument without default=).
var NoDefault any = struct{ noDefault bool }{true}

// Add registers an action in a group (nil: "options") and a mutex group.
// A Default of NoDefault takes the parser's argument_default, or the
// action's own default (False for store_true, None otherwise).
func (p *Parser) Add(a *Action, g *Group, m *Mutex) *Action {
	if a.Kind == BooleanOptional {
		var flags []string
		for _, f := range a.Flags {
			flags = append(flags, f)
			if strings.HasPrefix(f, "--") {
				flags = append(flags, "--no-"+f[2:])
			}
		}
		a.Flags = flags
	}
	if a.Dest == "" {
		a.Dest = destOf(a.Flags)
	}
	if a.Default == NoDefault {
		switch {
		case p.ArgumentDefault != nil:
			a.Default = p.ArgumentDefault
		case a.Kind == StoreTrue:
			a.Default = false
		default:
			a.Default = nil
		}
	}
	if a.Kind == StoreTrue {
		a.Const = true
	}
	p.actions = append(p.actions, a)
	if g == nil {
		g = p.groups[1]
	}
	g.actions = append(g.actions, a)
	if m != nil {
		m.actions = append(m.actions, a)
	}
	for _, f := range a.Flags {
		if _, ok := p.options[f]; !ok {
			p.optionKeys = append(p.optionKeys, f)
		}
		p.options[f] = a
	}
	return a
}

func destOf(flags []string) string {
	for _, f := range flags {
		if strings.HasPrefix(f, "--") {
			return strings.ReplaceAll(f[2:], "-", "_")
		}
	}
	return strings.ReplaceAll(strings.TrimLeft(flags[0], "-"), "-", "_")
}

// Actions returns the actions in definition order.
func (p *Parser) Actions() []*Action { return slices.Clone(p.actions) }

// Namespace is the parse result: dest -> value, in insertion order.
type Namespace struct {
	keys []string
	vals map[string]any
}

// NewNamespace returns an empty namespace.
func NewNamespace() *Namespace { return &Namespace{vals: map[string]any{}} }

// Set assigns a dest.
func (n *Namespace) Set(dest string, v any) {
	if _, ok := n.vals[dest]; !ok {
		n.keys = append(n.keys, dest)
	}
	n.vals[dest] = v
}

// Get returns the value of dest (nil if missing).
func (n *Namespace) Get(dest string) any { return n.vals[dest] }

// Has reports whether dest is present.
func (n *Namespace) Has(dest string) bool { _, ok := n.vals[dest]; return ok }

// Keys returns the dests in insertion order.
func (n *Namespace) Keys() []string { return slices.Clone(n.keys) }

// Error is a usage error (parser.error(message)).
type Error struct{ Msg string }

func (e *Error) Error() string { return e.Msg }

// Exit is a help or version request: print Stdout and exit 0.
type Exit struct{ Stdout string }

func (e *Exit) Error() string { return "exit" }

type argError struct {
	action *Action
	msg    string
}

func (e *argError) Error() string {
	if e.action == nil {
		return e.msg
	}
	return "argument " + e.action.name() + ": " + e.msg
}

type optTuple struct {
	action      *Action
	option      string
	sep         *string
	explicitArg *string
}

var negativeNumber = regexp.MustCompile(`^-\p{Nd}+$|^-\p{Nd}*\.\p{Nd}+$`)

func strp(s string) *string { return &s }

func (p *Parser) parseOptional(arg string) []optTuple {
	if arg == "" || arg[0] != '-' {
		return nil
	}
	if a, ok := p.options[arg]; ok {
		return []optTuple{{a, arg, nil, nil}}
	}
	if len([]rune(arg)) == 1 {
		return nil
	}
	if opt, explicit, found := strings.Cut(arg, "="); found {
		if a, ok := p.options[opt]; ok {
			return []optTuple{{a, opt, strp("="), strp(explicit)}}
		}
	}
	if t := p.optionTuples(arg); len(t) > 0 {
		return t
	}
	if negativeNumber.MatchString(arg) {
		return nil
	}
	if strings.Contains(arg, " ") {
		return nil
	}
	return []optTuple{{nil, arg, nil, nil}}
}

func (p *Parser) optionTuples(arg string) []optTuple {
	var out []optTuple
	r := []rune(arg)
	prefix, explicit, found := strings.Cut(arg, "=")
	var sep, exp *string
	if found {
		sep, exp = strp("="), strp(explicit)
	}
	if len(r) > 1 && r[1] == '-' {
		for _, o := range p.optionKeys {
			if strings.HasPrefix(o, prefix) {
				out = append(out, optTuple{p.options[o], o, sep, exp})
			}
		}
		return out
	}
	short, shortExplicit := string(r[:2]), string(r[2:])
	for _, o := range p.optionKeys {
		if o == short {
			out = append(out, optTuple{p.options[o], o, strp(""), strp(shortExplicit)})
		} else if strings.HasPrefix(o, prefix) {
			out = append(out, optTuple{p.options[o], o, sep, exp})
		}
	}
	return out
}

// Parse is parse_args: a usage problem is an *Error, -h/-V an *Exit.
func (p *Parser) Parse(args []string) (*Namespace, error) {
	ns, extras, err := p.ParseKnown(args)
	if err != nil {
		return nil, err
	}
	if len(extras) > 0 {
		return nil, &Error{"unrecognized arguments: " + strings.Join(extras, " ")}
	}
	return ns, nil
}

// ParseKnown is parse_known_args.
func (p *Parser) ParseKnown(args []string) (*Namespace, []string, error) {
	ns := NewNamespace()
	for _, a := range p.actions {
		if a.Dest != "==SUPPRESS==" && !ns.Has(a.Dest) && a.Default != Suppress {
			ns.Set(a.Dest, a.Default)
		}
	}
	extras, err := p.parseKnown(args, ns)
	if err != nil {
		if e, ok := err.(*argError); ok {
			return nil, nil, &Error{e.Error()}
		}
		return nil, nil, err
	}
	return ns, extras, nil
}

func (p *Parser) parseKnown(args []string, ns *Namespace) ([]string, error) {
	conflicts := map[*Action][]*Action{}
	for _, m := range p.mutexes {
		for i, a := range m.actions {
			conflicts[a] = append(conflicts[a], m.actions[:i]...)
			conflicts[a] = append(conflicts[a], m.actions[i+1:]...)
		}
	}
	indices := map[int][]optTuple{}
	var pattern []byte
	for i := 0; i < len(args); i++ {
		if args[i] == "--" {
			pattern = append(pattern, '-')
			for range args[i+1:] {
				pattern = append(pattern, 'A')
			}
			break
		}
		if t := p.parseOptional(args[i]); t != nil {
			indices[i] = t
			pattern = append(pattern, 'O')
		} else {
			pattern = append(pattern, 'A')
		}
	}
	seenNonDefault := map[*Action]bool{}
	var extras []string

	takeAction := func(a *Action, argStrings []string, option string) error {
		value, err := p.getValues(a, argStrings)
		if err != nil {
			return err
		}
		seenNonDefault[a] = true
		for _, c := range conflicts[a] {
			if seenNonDefault[c] {
				return &argError{a, "not allowed with argument " + c.name()}
			}
		}
		switch a.Kind {
		case Store:
			ns.Set(a.Dest, value)
		case StoreTrue, StoreConst:
			ns.Set(a.Dest, a.Const)
		case BooleanOptional:
			ns.Set(a.Dest, !strings.HasPrefix(option, "--no-"))
		case Extend:
			var items []string
			if old, ok := ns.Get(a.Dest).([]string); ok {
				items = slices.Clone(old)
			}
			if vs, ok := value.([]string); ok {
				items = append(items, vs...)
			}
			if items == nil {
				items = []string{}
			}
			ns.Set(a.Dest, items)
		case HelpAction:
			return &Exit{p.FormatHelp()}
		case VersionAction:
			return &Exit{p.formatText(a.Version)}
		}
		return nil
	}

	matchArgument := func(a *Action, pat string) (int, error) {
		switch {
		case a.nargsZero():
			return 0, nil
		case a.Optional:
			if strings.HasPrefix(pat, "A") {
				return 1, nil
			}
			return 0, nil
		}
		if strings.HasPrefix(pat, "A") {
			return 1, nil
		}
		return 0, &argError{a, "expected one argument"}
	}

	consumeOptional := func(start int) (int, error) {
		tuples := indices[start]
		if len(tuples) > 1 {
			var names []string
			for _, t := range tuples {
				names = append(names, t.option)
			}
			return 0, &argError{nil, "ambiguous option: " + args[start] + " could match " + strings.Join(names, ", ")}
		}
		t := tuples[0]
		a, option, sep, explicit := t.action, t.option, t.sep, t.explicitArg
		type taken struct {
			a      *Action
			args   []string
			option string
		}
		var actionTuples []taken
		stop := 0
		for {
			if a == nil {
				extras = append(extras, args[start])
				return start + 1, nil
			}
			if explicit != nil {
				count, err := matchArgument(a, "A")
				if err != nil {
					return 0, err
				}
				or := []rune(option)
				switch {
				case count == 0 && or[1] != '-' && *explicit != "":
					if (sep != nil && *sep != "") || strings.HasPrefix(*explicit, "-") {
						return 0, &argError{a, "ignored explicit argument " + pyjson.StrRepr(*explicit)}
					}
					actionTuples = append(actionTuples, taken{a, nil, option})
					er := []rune(*explicit)
					option = "-" + string(er[0])
					if next, ok := p.options[option]; ok {
						a = next
						rest := string(er[1:])
						switch {
						case rest == "":
							sep, explicit = nil, nil
						case rest[0] == '=':
							sep, explicit = strp("="), strp(rest[1:])
						default:
							sep, explicit = strp(""), strp(rest)
						}
						continue
					}
					extras = append(extras, "-"+*explicit)
					stop = start + 1
				case count == 1:
					stop = start + 1
					actionTuples = append(actionTuples, taken{a, []string{*explicit}, option})
				default:
					return 0, &argError{a, "ignored explicit argument " + pyjson.StrRepr(*explicit)}
				}
				break
			}
			count, err := matchArgument(a, string(pattern[start+1:]))
			if err != nil {
				return 0, err
			}
			stop = start + 1 + count
			actionTuples = append(actionTuples, taken{a, args[start+1 : stop], option})
			break
		}
		for _, at := range actionTuples {
			if err := takeAction(at.a, at.args, at.option); err != nil {
				return 0, err
			}
		}
		return stop, nil
	}

	maxIndex := -1
	for i := range indices {
		maxIndex = max(maxIndex, i)
	}
	start := 0
	for start <= maxIndex {
		next := start
		for next <= maxIndex {
			if _, ok := indices[next]; ok {
				break
			}
			next++
		}
		if _, ok := indices[start]; !ok {
			extras = append(extras, args[start:next]...)
			start = next
		}
		var err error
		if start, err = consumeOptional(start); err != nil {
			return nil, err
		}
	}
	extras = append(extras, args[start:]...)
	return extras, nil
}

func (p *Parser) getValues(a *Action, argStrings []string) (any, error) {
	if a.nargsZero() {
		return nil, nil
	}
	if len(argStrings) == 0 && a.Optional {
		v := a.Const
		if s, ok := v.(string); ok {
			cv, err := p.getValue(a, s)
			if err != nil {
				return nil, err
			}
			if err := checkValue(a, cv); err != nil {
				return nil, err
			}
			return cv, nil
		}
		return v, nil
	}
	v, err := p.getValue(a, argStrings[0])
	if err != nil {
		return nil, err
	}
	if err := checkValue(a, v); err != nil {
		return nil, err
	}
	return v, nil
}

func (p *Parser) getValue(a *Action, s string) (any, error) {
	if a.Type == nil {
		return s, nil
	}
	v, err := a.Type(s)
	if err != nil {
		if te, ok := err.(*ArgumentTypeError); ok {
			return nil, &argError{a, te.Msg}
		}
		return nil, &argError{a, fmt.Sprintf("invalid %s value: %s", a.TypeName, pyjson.StrRepr(s))}
	}
	return v, nil
}

func checkValue(a *Action, v any) error {
	if a.Choices == nil {
		return nil
	}
	s := fmt.Sprint(v)
	if slices.Contains(a.Choices, s) {
		return nil
	}
	quoted := make([]string, len(a.Choices))
	for i, c := range a.Choices {
		quoted[i] = pyjson.StrRepr(c)
	}
	return &argError{a, "invalid choice: " + pyjson.StrRepr(s) + " (choose from " + strings.Join(quoted, ", ") + ")"}
}
