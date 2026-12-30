package main

import (
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime/debug"
	"strings"
	"testing"
)

const (
	profileA = "mode: set\nx.org/a.go:1.1,2.1 1 1\nx.org/a.go:3.1,4.1 1 0\n"
	profileB = "mode: set\nx.org/a.go:3.1,4.1 1 1\nx.org/b_gen.go:1.1,2.1 1 1\n"
	mergedAB = "mode: set\nx.org/a.go:1.1,2.1 1 1\nx.org/a.go:3.1,4.1 1 1\nx.org/b_gen.go:1.1,2.1 1 1\n"
	withoutB = "mode: set\nx.org/a.go:1.1,2.1 1 1\nx.org/a.go:3.1,4.1 1 1\n"
)

// inDirectory makes files in a new directory, and makes that the current one.
func inDirectory(t *testing.T, files map[string]string) {
	t.Helper()
	t.Chdir(t.TempDir())

	for name, content := range files {
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRun(t *testing.T) {
	files := map[string]string{
		"a.out": profileA, "b.out": profileB, "-x.out": profileB, "patterns": "*_gen.go\n",
		"empty.out": "", "bad.out": "mode: set\nbad\n", "bad-patterns": "[\n",
		"overlap.out": "mode: set\nx.org/a.go:1.1,5.1 1 1\nx.org/a.go:3.1,9.1 1 0\n",
	}

	for _, test := range []struct {
		name         string
		args         []string
		coverignore  string
		stdin        string
		status       int
		stdout       string
		stderr       string // a part of it
		stdoutPrefix bool
	}{
		{name: "files", args: []string{"a.out", "b.out"}, stdout: mergedAB},
		{name: "standard input", args: []string{"-"}, stdin: profileA + profileB, stdout: mergedAB},
		{name: "file and standard input", args: []string{"a.out", "-"}, stdin: profileB, stdout: mergedAB},
		{name: "after --", args: []string{"a.out", "--", "-x.out"}, stdout: mergedAB},
		{name: "default ignore file", args: []string{"a.out", "b.out"}, coverignore: "*_gen.go", stdout: withoutB},
		{name: "option after a profile", args: []string{"a.out", "-ignore", "patterns", "b.out"}, stdout: withoutB},
		{name: "-ignore instead of the default", args: []string{"--ignore=patterns", "a.out", "b.out"}, coverignore: "*", stdout: withoutB},
		{name: "everything ignored", args: []string{"a.out"}, coverignore: "*", stdout: "mode: set\n"},
		{name: "warning", args: []string{"overlap.out"}, stdout: files["overlap.out"], stderr: "warning: x.org/a.go: blocks overlap"},
		{name: "help", args: []string{"-help"}, stdout: usage},
		{name: "help with two dashes", args: []string{"--help"}, stdout: usage},
		{name: "short help", args: []string{"-h"}, stdout: usage},
		{name: "version", args: []string{"-version"}, stdout: "gocovdedup ", stdoutPrefix: true},
		{name: "version with two dashes", args: []string{"--version"}, stdout: "gocovdedup ", stdoutPrefix: true},

		{name: "no arguments", status: exitUsage, stderr: "no profiles given\nRun \"gocovdedup -help\""},
		{name: "unknown option", args: []string{"-x"}, status: exitUsage, stderr: "flag provided but not defined: -x"},
		{name: "no such profile", args: []string{"a.out", "none.out"}, status: exitFailed, stderr: "profile: open none.out: "},
		{name: "empty profile", args: []string{"empty.out"}, status: exitFailed, stderr: "empty.out: it is empty"},
		{name: "bad profile", args: []string{"a.out", "bad.out"}, status: exitFailed, stderr: `bad.out: line 2: not a line of a coverage profile: "bad"`},
		{name: "empty standard input", args: []string{"-"}, status: exitFailed, stderr: "standard input: it is empty"},
		{name: "no such ignore file", args: []string{"-ignore", "none", "a.out"}, status: exitFailed, stderr: "ignore file: open none: "},
		{name: "bad ignore file", args: []string{"-ignore", "bad-patterns", "a.out"}, status: exitFailed, stderr: `ignore file bad-patterns: line 1: not a valid pattern: "["`},
		{name: "output cannot be made", args: []string{"-o", filepath.Join("none", "c.txt"), "a.out"}, status: exitFailed, stderr: "output: open "},
	} {
		t.Run(test.name, func(t *testing.T) {
			inDirectory(t, files)

			if test.coverignore != "" {
				if err := os.WriteFile(defaultIgnoreFile, []byte(test.coverignore), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			var stdout, stderr strings.Builder
			if status := run(test.args, strings.NewReader(test.stdin), &stdout, &stderr); status != test.status {
				t.Errorf("status %d, want %d", status, test.status)
			}

			if got := stdout.String(); got != test.stdout && (!test.stdoutPrefix || !strings.HasPrefix(got, test.stdout)) {
				t.Errorf("stdout:\n%s\nwant:\n%s", got, test.stdout)
			}

			if got := stderr.String(); !strings.Contains(got, test.stderr) || (got == "") != (test.stderr == "") {
				t.Errorf("stderr:\n%s\nwant:\n%s", got, test.stderr)
			}
		})
	}
}

// The output can replace one of the profiles, but not if there is a problem with another.
func TestOutputFile(t *testing.T) {
	inDirectory(t, map[string]string{"a.out": profileA, "b.out": profileB})

	if status := run([]string{"-o", "a.out", "a.out", "none.out"}, nil, io.Discard, io.Discard); status != exitFailed {
		t.Errorf("status %d", status)
	}

	if got := readFile(t, "a.out"); got != profileA {
		t.Errorf("after a failure:\n%s", got)
	}

	var stdout, stderr strings.Builder
	if status := run([]string{"a.out", "b.out", "-o", "a.out"}, nil, &stdout, &stderr); status != exitOK {
		t.Errorf("status %d", status)
	}

	if got := readFile(t, "a.out"); got != mergedAB {
		t.Errorf("got:\n%s", got)
	}

	if stdout.Len()+stderr.Len() > 0 {
		t.Errorf("stdout %q, stderr %q", stdout.String(), stderr.String())
	}
}

func TestArguments(t *testing.T) {
	for _, test := range []struct {
		args []string
		want options
	}{
		{[]string{"-o", "--", "a", "-ignore", "p"}, options{output: "--", ignoreFile: "p", profiles: []string{"a"}}},
		{[]string{"-ignore", "--", "-o", "c", "a"}, options{output: "c", ignoreFile: "--", profiles: []string{"a"}}},
		{[]string{"-o", "-o", "--", "-a", "--"}, options{output: "-o", profiles: []string{"-a", "--"}}},
		{[]string{"--o=c", "a", "--", "-ignore"}, options{output: "c", profiles: []string{"a", "-ignore"}}},
		{[]string{"-", "-o", "-"}, options{output: "-", profiles: []string{"-"}}},
	} {
		if got, err := parseArgs(test.args); err != nil || !reflect.DeepEqual(got, test.want) {
			t.Errorf("%q: got %+v, %v", test.args, got, err)
		}
	}

	if _, err := parseArgs([]string{"a", "-o"}); err == nil {
		t.Error("-o without a file is accepted")
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

// A full disk must not look like success.
func TestFailedWrite(t *testing.T) {
	inDirectory(t, map[string]string{"a.out": profileA})

	for _, args := range [][]string{{"a.out"}, {"-help"}, {"-version"}} {
		var stderr strings.Builder
		if status := run(args, nil, brokenWriter{}, &stderr); status != exitFailed {
			t.Errorf("%q: status %d", args, status)
		}

		if want := "gocovdedup: write: " + io.ErrClosedPipe.Error() + "\n"; stderr.String() != want {
			t.Errorf("%q: stderr %q", args, stderr.String())
		}
	}
}

func TestVersion(t *testing.T) {
	info := &debug.BuildInfo{
		Main:     debug.Module{Version: "v1.2.3"},
		Settings: []debug.BuildSetting{{Key: "GOOS", Value: "x"}, {Key: "vcs.revision", Value: "abc"}},
	}

	if got := versionText(info, "123"); !strings.HasPrefix(got, "gocovdedup v1.2.3\ncommit     abc\nsha256     123\nbuilt      go") {
		t.Errorf("from Go:\n%s", got)
	}

	if got := versionText(nil, unknown); !strings.HasPrefix(got, "gocovdedup unknown\ncommit     unknown\n") {
		t.Errorf("unknown:\n%s", got)
	}

	t.Cleanup(func() { version, commit = "", "" })

	version, commit = "v2.0.0", "def"
	if got := versionText(info, unknown); !strings.HasPrefix(got, "gocovdedup v2.0.0\ncommit     def\n") {
		t.Errorf("from the linker:\n%s", got)
	}
}

func TestChecksum(t *testing.T) {
	inDirectory(t, map[string]string{"abc": "abc"})

	if got := checksum("abc"); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("got %s", got)
	}

	if got := checksum("none"); got != unknown {
		t.Errorf("got %s", got)
	}
}

// The help, the Go documentation and the README each describe every option.
func TestDocumentation(t *testing.T) {
	source, _, _ := strings.Cut(readFile(t, "main.go"), "\npackage main")
	readme := readFile(t, "README.md")

	if !strings.Contains(readme, "```text\n"+usage+"```\n") {
		t.Error("README.md does not have the text of -help")
	}

	for _, option := range regexp.MustCompile(`(?m)^  (-[a-z]+)`).FindAllStringSubmatch(usage, -1) {
		if !strings.Contains(source, "//\t"+option[1]) {
			t.Errorf("the documentation in main.go does not have %s", option[1])
		}

		if _, err := parseArgs([]string{option[1], "x", "y"}); err != nil && !errors.Is(err, flag.ErrHelp) {
			t.Errorf("%s: %v", option[1], err)
		}
	}
}

// Every link in the documents to a file of this repository leads somewhere.
func TestLinks(t *testing.T) {
	documents, err := filepath.Glob("*.md")
	if err != nil {
		t.Fatal(err)
	}

	for _, document := range documents {
		for _, link := range regexp.MustCompile(`\]\(([^)#:]+)(#[^)]*)?\)`).FindAllStringSubmatch(readFile(t, document), -1) {
			if _, err := os.Stat(link[1]); err != nil {
				t.Errorf("%s: %v", document, err)
			}
		}
	}
}
