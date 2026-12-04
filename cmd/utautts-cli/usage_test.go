package main

import (
	"bytes"
	"flag"
	"regexp"
	"strings"
	"testing"
)

func TestCLIHelpGoesToStdout(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := executeCLI([]string{"--help"}, strings.NewReader(""), &stdout, &stderr); code != exitOK {
		t.Fatalf("help exit=%d, stderr=%q", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("help wrote to stderr: %q", stderr.String())
	}
	text := stdout.String()
	for _, want := range []string{
		"usage:\n", "examples:\n", "--voicebank <string>", "--help",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("help is missing %q:\n%s", want, text)
		}
	}
	seen := make(map[string]bool)
	for _, match := range regexp.MustCompile(`(?m)^  (--[a-z-]+)`).FindAllStringSubmatch(text, -1) {
		if seen[match[1]] {
			t.Fatalf("help lists %s twice", match[1])
		}
		seen[match[1]] = true
	}
}

func TestJSONRequested(t *testing.T) {
	flags := flag.NewFlagSet("utautts-cli", flag.ContinueOnError)
	flags.Bool("json", false, "")
	flags.Bool("apply-pitch", true, "")
	flags.String("text", "", "")
	flags.String("voicebank", "", "")
	for _, test := range []struct {
		args []string
		want bool
	}{
		{nil, false},
		{[]string{"--json"}, true},
		{[]string{"-json"}, true},
		{[]string{"--json=false"}, false},
		{[]string{"--json=false", "--json"}, true},
		{[]string{"--json", "--json=false"}, false},
		{[]string{"--text", "json"}, false},
		{[]string{"--text=json"}, false},
		{[]string{"--voicebank", "voice", "--json"}, true},
		{[]string{"--apply-pitch", "--json"}, true},
		{[]string{"--", "--json"}, false},
	} {
		if got := jsonRequested(flags, test.args); got != test.want {
			t.Fatalf("jsonRequested(%v) = %v, want %v", test.args, got, test.want)
		}
	}
}
