package setup

import (
	"errors"
	"io"
	"testing"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/client"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/config"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

func objs(v pyjson.Value) []*pyjson.Object {
	var out []*pyjson.Object
	for _, x := range pyjson.AsList(v) {
		out = append(out, pyjson.AsObject(x))
	}
	return out
}

// search answers like the capture's _Search: a list, or {"$raise": kind}.
func search(answers *pyjson.Object, terms *[]string) SearchFunc {
	return func(term string) ([]*pyjson.Object, error) {
		if terms != nil {
			*terms = append(*terms, term)
		}
		a := answers.Get(term)
		if o, ok := a.(*pyjson.Object); ok && o.Has("$raise") {
			msg := o.GetStr("message")
			switch o.GetStr("$raise") {
			case "setup":
				return nil, &SetupError{msg}
			case "http":
				return nil, &client.TransportError{Kind: "ConnectError", Msg: msg}
			}
			return nil, &config.ValueError{Msg: msg}
		}
		return objs(a), nil
	}
}

func resultV(kind string, v pyjson.Value) pyjson.Value {
	if kind == "" {
		return nil
	}
	return []pyjson.Value{kind, v}
}

func pickerState(p *Picker) pyjson.Value {
	res := []pyjson.Value{}
	for _, r := range p.Results {
		res = append(res, r)
	}
	return pyjson.Obj("query", p.Query, "selected", int64(p.Selected), "message", p.Message, "results", res)
}

func TestGolden(t *testing.T) {
	golden.RunFunc(t, "setup_wizard", "parse_webuntis_url", func(c golden.Case) pyjson.Value {
		server, school, err := ParseWebUntisURL(pyjson.AsString(c.Arg(0)))
		return golden.Result([]pyjson.Value{server, school}, err)
	})
	golden.RunFunc(t, "setup_wizard", "schools_on_server", func(c golden.Case) pyjson.Value {
		out := []pyjson.Value{}
		for _, s := range SchoolsOnServer(objs(c.Arg(0)), pyjson.AsString(c.Arg(1))) {
			out = append(out, s)
		}
		return out
	})
	golden.RunFunc(t, "setup_wizard", "describe_school", func(c golden.Case) pyjson.Value {
		return DescribeSchool(pyjson.AsObject(c.Arg(0)))
	})
	golden.RunFunc(t, "setup_wizard", "school_target", func(c golden.Case) pyjson.Value {
		server, school, err := SchoolTarget(pyjson.AsObject(c.Arg(0)))
		return golden.Result([]pyjson.Value{server, school}, err)
	})
	golden.RunFunc(t, "setup_wizard", "run", func(c golden.Case) pyjson.Value {
		asks := pyjson.AsList(c.Arg(1))
		var asked, outs []pyjson.Value
		next := func(prompt string) (string, error) {
			asked = append(asked, prompt)
			if len(asks) == 0 {
				return "", io.EOF
			}
			a := pyjson.AsString(asks[0])
			asks = asks[1:]
			return a, nil
		}
		stdin := pyjson.AsString(c.Arg(2))
		verify := pyjson.AsObject(c.Arg(4))
		code := Run(golden.StrList(c.Arg(0)), IO{
			Ask:       next,
			AskSecret: func(p string) (string, error) { return next("(secret) " + p) },
			ReadStdinLine: func() string {
				line := stdin
				if i := indexNL(stdin); i >= 0 {
					line = stdin[:i+1]
				}
				return line
			},
			Out:    func(l string) { outs = append(outs, l) },
			Search: search(pyjson.AsObject(c.Arg(3)), nil),
			Verify: func(string, pyjson.Value, string, string, string) (string, error) {
				switch verify.GetStr("raise") {
				case "login":
					return "", &client.LoginError{Msg: verify.GetStr("message")}
				case "webuntis":
					return "", &client.WebUntisError{Msg: verify.GetStr("message")}
				}
				return pyjson.OrStr(pyjson.Or(verify.Get("who"), "?")), nil
			},
			XDGConfigDir: "/nonexistent/config/untis",
		})
		if outs == nil {
			outs = []pyjson.Value{}
		}
		if asked == nil {
			asked = []pyjson.Value{}
		}
		return pyjson.Obj("code", int64(code), "out", outs, "asked", asked)
	})
	golden.RunFunc(t, "school_picker", "looks_like_url", func(c golden.Case) pyjson.Value {
		return LooksLikeURL(pyjson.AsString(c.Arg(0)))
	})
	golden.RunFunc(t, "school_picker", "describe", func(c golden.Case) pyjson.Value {
		return Describe(pyjson.AsObject(c.Arg(0)))
	})
	golden.RunFunc(t, "school_picker", "_cut", func(c golden.Case) pyjson.Value {
		return Cut(pyjson.AsString(c.Arg(0)), golden.Int(c.Arg(1)))
	})
	golden.RunFunc(t, "school_picker", "parse_keys", func(c golden.Case) pyjson.Value {
		return golden.Strs(ParseKeys(pyjson.AsString(c.Arg(0))))
	})
	golden.RunFunc(t, "school_picker", "Picker", func(c golden.Case) pyjson.Value {
		var terms []string
		p := NewPicker(search(pyjson.AsObject(c.Arg(0)), &terms), pyjson.AsString(c.Arg(1)))
		out := []pyjson.Value{}
		for _, opv := range pyjson.AsList(c.Arg(2)) {
			op := pyjson.AsList(opv)
			var r pyjson.Value
			switch pyjson.AsString(op[0]) {
			case "stale":
				r = p.Stale()
			case "choice":
				r = resultV(p.Choice())
			case "render":
				w, rows := 80, MaxRows
				if len(op) > 1 {
					w = golden.Int(op[1])
				}
				if len(op) > 2 {
					rows = golden.Int(op[2])
				}
				r = golden.Strs(p.Render(w, rows))
			case "state":
				r = pickerState(p)
			case "type":
				p.Type(pyjson.AsString(op[1]))
			case "backspace":
				p.Backspace()
			case "clear":
				p.Clear()
			case "move":
				p.Move(golden.Int(op[1]))
			case "refresh":
				p.Refresh()
			}
			out = append(out, r)
		}
		return pyjson.Obj("results", out, "searched", golden.Strs(terms))
	})
	golden.RunFunc(t, "school_picker", "run", func(c golden.Case) pyjson.Value {
		reads := pyjson.AsList(c.Arg(2))
		timeouts := []pyjson.Value{}
		var written string
		read := func(timeout *float64) (string, bool, error) {
			if timeout == nil {
				timeouts = append(timeouts, nil)
			} else {
				timeouts = append(timeouts, *timeout)
			}
			if len(reads) == 0 {
				return "", false, errors.New("script exhausted")
			}
			r := reads[0]
			reads = reads[1:]
			if r == nil {
				return "", false, nil
			}
			return pyjson.AsString(r), true, nil
		}
		kind, v, err := RunPicker(NewPicker(search(pyjson.AsObject(c.Arg(0)), nil), pyjson.AsString(c.Arg(1))),
			read, func(s string) { written += s }, golden.Int(c.Arg(3)), func() float64 { return 0 })
		var result pyjson.Value = resultV(kind, v)
		if errors.Is(err, ErrCancelled) {
			result = pyjson.Obj("$raised", "KeyboardInterrupt")
		}
		return pyjson.Obj("result", result, "timeouts", timeouts, "written", written)
	})
}

func indexNL(s string) int {
	for i, r := range s {
		if r == '\n' {
			return i
		}
	}
	return -1
}
