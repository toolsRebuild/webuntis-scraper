// Package live is live.py: the small pieces around the --live loop.
package live

import (
	"fmt"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/cache"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/config"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

// DefaultInterval and MinInterval (seconds) of --live.
const (
	DefaultInterval = "5m"
	MinInterval     = 60
)

// Clear moves the cursor home and clears the screen.
const Clear = "\x1b[H\x1b[2J"

// ParseInterval parses "5m" / "90s" / "2" (minutes) into seconds (>= MinInterval).
func ParseInterval(text string) (int, error) {
	s, err := cache.ParseDuration(&text)
	if err != nil {
		return 0, err
	}
	if s < MinInterval {
		return 0, &config.ValueError{Msg: fmt.Sprintf("interval must be at least %ds, got %s", MinInterval, pyjson.StrRepr(text))}
	}
	return s, nil
}

// ColorMode decides --color auto once for the real output.
func ColorMode(mode string, isatty bool, hasNoColor bool) string {
	if mode != "auto" {
		return mode
	}
	if isatty && !hasNoColor {
		return "always"
	}
	return "never"
}

// FormatInterval is 300 -> "5m", 90 -> "1m30s", 3600 -> "1h".
func FormatInterval(seconds int) string {
	h, rest := seconds/3600, seconds%3600
	m, s := rest/60, rest%60
	var b strings.Builder
	for _, p := range []struct {
		v int
		u string
	}{{h, "h"}, {m, "m"}, {s, "s"}} {
		if p.v != 0 {
			fmt.Fprintf(&b, "%d%s", p.v, p.u)
		}
	}
	if b.Len() == 0 {
		return "0s"
	}
	return b.String()
}

// Footer is the status line under the output (updated may be nil, error "" for none).
func Footer(updated *pydate.DateTime, interval int, now pydate.DateTime, errMsg *string) string {
	next := now.AddSeconds(float64(interval)).Strftime("%H:%M")
	when := "not updated yet"
	if updated != nil {
		when = "updated " + updated.Strftime("%H:%M:%S")
	}
	line := when + " · every " + FormatInterval(interval) + ", next " + next + " · Ctrl-C to quit"
	if errMsg != nil && *errMsg != "" {
		line = "refresh failed: " + *errMsg + "\n" + line
	}
	return line
}

// Frame is one redraw: optional clear-screen, the output, a blank line, the footer.
func Frame(body, status string, clear bool) string {
	body = strings.TrimRight(body, "\n")
	text := status + "\n"
	if body != "" {
		text = body + "\n\n" + status + "\n"
	}
	if clear {
		return Clear + text
	}
	return text
}
