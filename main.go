// logcount reads log files (or stdin), counts lines per severity and groups
// similar error messages so you can see what is actually going wrong.
//
//	logcount /var/log/app.log
//	journalctl -u nginx | logcount -top 5
//	logcount -json -fail-over 10 build.log   # exit 1 if more than 10 errors
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
)

// Levels in severity order. Aliases map to these names.
var levels = []string{"FATAL", "ERROR", "WARN", "INFO", "DEBUG"}

var levelRe = regexp.MustCompile(`(?i)\b(FATAL|CRIT(?:ICAL)?|ERR(?:OR)?|WARN(?:ING)?|INFO|DEBUG)\b`)

var aliases = map[string]string{
	"CRIT": "FATAL", "CRITICAL": "FATAL",
	"ERR": "ERROR", "WARNING": "WARN",
}

// Patterns stripped from messages so "timeout after 31s" and "timeout after
// 45s" group together.
var noise = []*regexp.Regexp{
	regexp.MustCompile(`^\S*\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}\S*\s*`), // ISO timestamp
	regexp.MustCompile(`^[A-Z][a-z]{2} +\d+ \d{2}:\d{2}:\d{2}\s+\S+\s+`),   // syslog prefix + host
	regexp.MustCompile(`0x[0-9a-fA-F]+`),
	regexp.MustCompile(`\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`),
	regexp.MustCompile(`\b\d+(\.\d+)*`), // numbers, incl. "31s", "10.0.0.7"
}

// Report is the result of scanning one or more inputs.
type Report struct {
	Lines     int            `json:"lines"`
	Counts    map[string]int `json:"counts"`
	TopErrors []Group        `json:"top_errors"`
}

// Group is one normalised error message and how often it appeared.
type Group struct {
	Message string `json:"message"`
	Count   int    `json:"count"`
	Example string `json:"example"`
}

// Level returns the canonical severity found in line, or "" if none.
func Level(line string) string {
	m := levelRe.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	l := strings.ToUpper(m[1])
	if a, ok := aliases[l]; ok {
		return a
	}
	return l
}

// Normalize strips timestamps, ids and numbers so similar errors match.
func Normalize(line string) string {
	s := strings.TrimSpace(line)
	for _, re := range noise {
		if re == noise[0] || re == noise[1] {
			s = re.ReplaceAllString(s, "")
		} else {
			s = re.ReplaceAllString(s, "<N>")
		}
	}
	return strings.Join(strings.Fields(s), " ")
}

// Scan reads r line by line and returns counts and grouped errors.
func Scan(r io.Reader, top int) (Report, error) {
	rep := Report{Counts: map[string]int{}}
	for _, l := range levels {
		rep.Counts[l] = 0
	}
	groups := map[string]*Group{}

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024) // allow long lines
	for sc.Scan() {
		line := sc.Text()
		rep.Lines++
		lvl := Level(line)
		if lvl == "" {
			continue
		}
		rep.Counts[lvl]++
		if lvl == "ERROR" || lvl == "FATAL" {
			key := Normalize(line)
			if g, ok := groups[key]; ok {
				g.Count++
			} else {
				groups[key] = &Group{Message: key, Count: 1, Example: strings.TrimSpace(line)}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return rep, err
	}

	for _, g := range groups {
		rep.TopErrors = append(rep.TopErrors, *g)
	}
	sort.Slice(rep.TopErrors, func(i, j int) bool {
		if rep.TopErrors[i].Count != rep.TopErrors[j].Count {
			return rep.TopErrors[i].Count > rep.TopErrors[j].Count
		}
		return rep.TopErrors[i].Message < rep.TopErrors[j].Message
	})
	if top >= 0 && len(rep.TopErrors) > top {
		rep.TopErrors = rep.TopErrors[:top]
	}
	return rep, nil
}

func printText(w io.Writer, rep Report) {
	fmt.Fprintf(w, "lines scanned: %d\n", rep.Lines)
	for _, l := range levels {
		fmt.Fprintf(w, "  %-5s %d\n", l, rep.Counts[l])
	}
	if len(rep.TopErrors) == 0 {
		return
	}
	fmt.Fprintln(w, "\ntop errors:")
	for _, g := range rep.TopErrors {
		fmt.Fprintf(w, "  %4dx  %s\n", g.Count, g.Message)
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("logcount", flag.ContinueOnError)
	fs.SetOutput(stderr)
	top := fs.Int("top", 10, "show this many error groups")
	asJSON := fs.Bool("json", false, "print JSON instead of text")
	failOver := fs.Int("fail-over", -1, "exit 1 if ERROR+FATAL count is above this (-1 = never)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	var readers []io.Reader
	if fs.NArg() == 0 {
		readers = append(readers, stdin)
	}
	for _, name := range fs.Args() {
		f, err := os.Open(name)
		if err != nil {
			fmt.Fprintln(stderr, "logcount:", err)
			return 2
		}
		defer f.Close()
		readers = append(readers, f)
	}

	rep, err := Scan(io.MultiReader(readers...), *top)
	if err != nil {
		fmt.Fprintln(stderr, "logcount:", err)
		return 2
	}

	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
	} else {
		printText(stdout, rep)
	}

	if *failOver >= 0 && rep.Counts["ERROR"]+rep.Counts["FATAL"] > *failOver {
		fmt.Fprintf(stderr, "logcount: %d errors, over limit %d\n",
			rep.Counts["ERROR"]+rep.Counts["FATAL"], *failOver)
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
