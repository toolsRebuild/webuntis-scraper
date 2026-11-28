// Command untis shows your WebUntis timetable, exams, homework, absences
// and messages in the terminal. It is the Go port of the Python `untis`.
package main

import (
	"os"
	"os/exec"
	"os/signal"
	"time"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/cli"
	"golang.org/x/term"
)

func main() {
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	env := cli.Env{
		Args:        os.Args[1:],
		Stdin:       os.Stdin,
		StdinIsTTY:  term.IsTerminal(int(os.Stdin.Fd())),
		Stdout:      os.Stdout,
		StdoutIsTTY: term.IsTerminal(int(os.Stdout.Fd())),
		Stderr:      os.Stderr,
		Getenv:      os.LookupEnv,
		Now:         time.Now,
		MinInterval: 300 * time.Millisecond,
		LookPath:    exec.LookPath,
		TerminalColumns: func() int {
			if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil {
				return w
			}
			return 0
		},
		Sleep: func(d time.Duration) bool {
			select {
			case <-time.After(d):
				return true
			case <-interrupt:
				return false
			}
		},
		Pick:      pick,
		AskSecret: askSecret,
	}
	go func() {
		<-interrupt
		// Ctrl-C outside --live: like Python's KeyboardInterrupt handler.
		if !isLive(env.Args) {
			os.Stderr.WriteString("\nAborted by user\n")
			os.Exit(cli.ExitAborted)
		}
		interrupt <- os.Interrupt
	}()
	os.Exit(cli.Main(env))
}

func isLive(args []string) bool {
	for _, a := range args {
		if a == "--live" || len(a) > 6 && a[:7] == "--live=" {
			return true
		}
	}
	return false
}
