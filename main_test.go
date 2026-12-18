package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestLevel(t *testing.T) {
	cases := map[string]string{
		"2026-12-18T10:00:00Z ERROR db timeout":   "ERROR",
		"[warn] disk 91% full":                    "WARN",
		"Dec 18 10:00:01 host app: CRITICAL boom": "FATAL",
		"level=err msg=bad":                       "ERROR",
		"WARNING: deprecated flag":                "WARN",
		"nothing to see here":                     "",
		"terror is not an error level word":       "ERROR", // matches the word "error"
		"errorless line":                          "",      // no word boundary match
	}
	for in, want := range cases {
		if got := Level(in); got != want {
			t.Errorf("Level(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeGroupsSimilarErrors(t *testing.T) {
	a := Normalize("2026-12-18T10:00:00Z ERROR request 4411 timed out after 31s")
	b := Normalize("2026-12-18T10:05:12Z ERROR request 9020 timed out after 45s")
	if a != b {
		t.Fatalf("expected same group:\n %q\n %q", a, b)
	}
	if strings.Contains(a, "2026") {
		t.Errorf("timestamp not stripped: %q", a)
	}
}

func TestScanSample(t *testing.T) {
	f, err := os.Open("testdata/sample.log")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rep, err := Scan(f, 3)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Lines != 12 {
		t.Errorf("lines = %d, want 12", rep.Lines)
	}
	want := map[string]int{"FATAL": 1, "ERROR": 5, "WARN": 2, "INFO": 3, "DEBUG": 1}
	for k, v := range want {
		if rep.Counts[k] != v {
			t.Errorf("count[%s] = %d, want %d", k, rep.Counts[k], v)
		}
	}
	if len(rep.TopErrors) == 0 || rep.TopErrors[0].Count != 3 {
		t.Fatalf("top group should have 3 hits, got %+v", rep.TopErrors)
	}
}

func TestFailOverExitCode(t *testing.T) {
	var out, errb bytes.Buffer
	in := strings.NewReader("ERROR a\nERROR b\nINFO c\n")
	if code := run([]string{"-fail-over", "1"}, in, &out, &errb); code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	in = strings.NewReader("ERROR a\nINFO c\n")
	if code := run([]string{"-fail-over", "1"}, in, &out, &errb); code != 0 {
		t.Errorf("exit = %d, want 0", code)
	}
}

func TestJSONOutput(t *testing.T) {
	var out, errb bytes.Buffer
	in := strings.NewReader("WARN x\nERROR y\n")
	if code := run([]string{"-json"}, in, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	var rep Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("bad json: %v\n%s", err, out.String())
	}
	if rep.Counts["ERROR"] != 1 || rep.Counts["WARN"] != 1 {
		t.Errorf("unexpected counts %+v", rep.Counts)
	}
}
