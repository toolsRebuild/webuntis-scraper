package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/setup"
	"golang.org/x/term"
)

// pick runs the live school search on the real terminal (raw mode,
// restored on exit), like school_picker.pick.
func pick(search setup.SearchFunc, query string) (string, pyjson.Value, error) {
	fd := int(os.Stdin.Fd())
	old, err := term.MakeRaw(fd)
	if err != nil {
		return "", nil, err
	}
	defer term.Restore(fd, old)
	input := make(chan string)
	go func() {
		buf := make([]byte, 1024)
		for {
			n, err := os.Stdin.Read(buf)
			if n > 0 {
				input <- strings.ToValidUTF8(string(buf[:n]), "")
			}
			if err != nil {
				close(input)
				return
			}
		}
	}()
	read := func(timeout *float64) (string, bool, error) {
		var after <-chan time.Time
		if timeout != nil {
			after = time.After(time.Duration(*timeout * float64(time.Second)))
		}
		select {
		case s, ok := <-input:
			if !ok {
				return "", false, errors.New("end of input")
			}
			return s, true, nil
		case <-after:
			return "", false, nil
		}
	}
	width := 80
	if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 0 {
		width = w
	}
	start := time.Now()
	clock := func() float64 { return time.Since(start).Seconds() }
	return setup.RunPicker(setup.NewPicker(search, query), read, func(s string) { fmt.Print(s) }, width, clock)
}

// askSecret is getpass.getpass: the prompt and the input go through the
// terminal without echo; without one it falls back to stdin.
func askSecret(prompt string) (string, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err == nil {
		defer tty.Close()
		fmt.Fprint(tty, prompt)
		pw, err := term.ReadPassword(int(tty.Fd()))
		fmt.Fprintln(tty)
		if err != nil {
			return "", err
		}
		return string(pw), nil
	}
	fmt.Fprintln(os.Stderr, "Warning: Password input may be echoed.")
	fmt.Fprint(os.Stderr, prompt)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if line == "" && err != nil {
		return "", err
	}
	return strings.TrimSuffix(line, "\n"), nil
}
