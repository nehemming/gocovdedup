package main

import (
	"bytes"
	"errors"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func parsePatterns(t *testing.T, patterns string) *ignoreList {
	t.Helper()

	list, err := parseIgnoreList(strings.NewReader(patterns))
	if err != nil {
		t.Fatalf("%q: %v", patterns, err)
	}

	return list
}

func TestIgnore(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		patterns string
		ignored  []string
		kept     []string
	}{
		{patterns: "", kept: []string{"a.go", "x.org/a/b.go"}},
		{patterns: "# *.go\n\n  \n", kept: []string{"a.go"}},
		{patterns: "*_gen.go", ignored: []string{"a_gen.go", "x.org/a/b_gen.go"}, kept: []string{"gen.go", "x.org/_gen.go/a.go"}},
		{patterns: "main.go", ignored: []string{"main.go", "x.org/main.go"}, kept: []string{"x.org/domain.go", "x.org/main_go"}},
		{patterns: "/main.go", ignored: []string{"main.go", "/main.go"}, kept: []string{"x.org/main.go"}},
		{patterns: "mocks", kept: []string{"x.org/mocks/a.go"}},
		{patterns: "mocks/", ignored: []string{"mocks/a.go", "x.org/mocks/a.go", "x.org/mocks/b/c.go"}, kept: []string{"x.org/mymocks/a.go", "x.org/mocks"}},
		{patterns: "x.org/mocks/", ignored: []string{"x.org/mocks/a.go"}, kept: []string{"y/x.org/mocks/a.go"}},
		{patterns: "x.org/a/*", ignored: []string{"x.org/a/b.go"}, kept: []string{"x.org/a/b/c.go", "x.org/a.go"}},
		{patterns: "x.org/a/**", ignored: []string{"x.org/a/b.go", "x.org/a/b/c.go"}, kept: []string{"x.org/a.go", "x.org/ab/c.go"}},
		{patterns: "**/proto/**", ignored: []string{"proto/a.go", "x.org/proto/a.go", "x.org/proto/b/c.go"}, kept: []string{"x.org/proto.go", "x.org/myproto/a.go"}},
		{patterns: "x/**/z.go", ignored: []string{"x/z.go", "x/y/z.go", "x/y/y/z.go"}, kept: []string{"x/yz.go", "xz.go"}},
		{patterns: "a**b.go", ignored: []string{"ab.go", "accb.go", "x/ab.go"}, kept: []string{"a/b.go"}},
		{patterns: "?.go", ignored: []string{"a.go", "é.go"}, kept: []string{"ab.go", ".go"}},
		{patterns: "é*.go", ignored: []string{"x/été.go"}, kept: []string{"x/e.go"}},
		{patterns: "[a-c]1.go", ignored: []string{"b1.go"}, kept: []string{"d1.go", "-1.go"}},
		{patterns: "[!a-c]1.go", ignored: []string{"d1.go"}, kept: []string{"b1.go", "/1.go"}},
		{patterns: "x[^a]1.go", ignored: []string{"xb1.go"}, kept: []string{"xa1.go", "x/1.go"}},
		{patterns: "x[.-0]1.go", ignored: []string{"x.1.go", "x01.go"}, kept: []string{"x/1.go"}},
		{patterns: "x[--/]1.go", ignored: []string{"x-1.go", "x.1.go"}, kept: []string{"x/1.go"}},
		{patterns: "x[/-1]1.go", ignored: []string{"x01.go", "x11.go"}, kept: []string{"x/1.go", "x.1.go"}},
		{patterns: "x[!.-0]1.go", ignored: []string{"xa1.go"}, kept: []string{"x/1.go", "x.1.go"}},
		{patterns: "x[/]1.go", kept: []string{"x/1.go", "x1.go"}},
		{patterns: "[a-]1.go", ignored: []string{"a1.go", "-1.go"}, kept: []string{"b1.go"}},
		{patterns: `[a\-c]1.go`, ignored: []string{"-1.go", "c1.go"}, kept: []string{"b1.go"}},
		{patterns: "[]a]1.go", ignored: []string{"]1.go", "a1.go"}, kept: []string{"b1.go"}},
		{patterns: "[!-a]1.go", ignored: []string{"b1.go", "=1.go"}, kept: []string{"-1.go", "a1.go"}},
		{patterns: `[\d\]]1.go`, ignored: []string{"d1.go", "]1.go"}, kept: []string{"51.go"}},
		{patterns: `\#a.go` + "\n" + `\!b.go` + "\n" + `c\*.go`, ignored: []string{"#a.go", "!b.go", "c*.go"}, kept: []string{"b.go", "cc.go"}},
		{patterns: "a.go  \nb.go\\ \nc.go\\\\ ", ignored: []string{"a.go", "b.go ", `/c.go\`}, kept: []string{"b.go"}},
		{patterns: "\ufeffa.go\r\nb.go\r\n", ignored: []string{"a.go", "b.go"}},
		{patterns: "*.go\n!keep.go\n", ignored: []string{"x/a.go"}, kept: []string{"x/keep.go"}},
		{patterns: "!keep.go\n*.go\n", ignored: []string{"x/keep.go"}},
		{patterns: "gen/\n!gen/keep.go\n", ignored: []string{"gen/a.go"}, kept: []string{"gen/keep.go"}},
		{patterns: "app/gen/", ignored: []string{`app\gen\a.go`}},
	} {
		t.Run(test.patterns, func(t *testing.T) {
			t.Parallel()

			list := parsePatterns(t, test.patterns)
			for _, name := range test.ignored {
				if strings.HasSuffix(name, `\`) {
					continue // a name cannot have a backslash, because it means /
				}

				if !list.match(name) {
					t.Errorf("%q is kept", name)
				}
			}

			for _, name := range test.kept {
				if list.match(name) {
					t.Errorf("%q is ignored", name)
				}
			}
		})
	}
}

func TestIgnoreErrors(t *testing.T) {
	t.Parallel()

	for _, pattern := range []string{"/", "!", "//", "[", "a[b", "[z-a]", `a\`, `[a\`} {
		_, err := parseIgnoreList(strings.NewReader("*.go\n" + pattern + "\n"))
		if !errors.Is(err, errPattern) || !strings.HasPrefix(err.Error(), "line 2: ") {
			t.Errorf("%q: got %v", pattern, err)
		}
	}

	if _, err := parseIgnoreList(iotest.ErrReader(io.ErrClosedPipe)); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("got %v", err)
	}
}

// Git ignores a file if a pattern matches the file, or a directory that it is in. Here, only a pattern
// with a slash at the end matches a directory, so the same pattern with a slash gives the rest.
func TestIgnoreLikeGit(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("runs git")
	}

	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("needs git")
	}

	names := []string{
		"a", "b", "ab", "ba", "aab", "a/a", "a/b", "b/a", "ab/a", "a/ab", "a/a/a", "a/b/a", "b/a/b", "a/a/b", "b/b/a", "ab/b/ba", "a/b/ab/a", "b/a/b/a",
	}
	parts := []string{"a", "b", "/", "*", "**", "**/", "/**", "/**/", "?", "[ab]", "[!a]", "[a-b]"}
	random := rand.New(rand.NewPCG(1, 2)) // the same patterns each time

	for range 4 {
		var patterns []string

		for len(patterns) < 25 {
			var pattern strings.Builder
			for range 1 + random.IntN(5) {
				pattern.WriteString(parts[random.IntN(len(parts))])
			}

			// Git does not say what two slashes, or three stars, together mean.
			text := pattern.String()
			if strings.Trim(text, "/") != "" && !strings.Contains(text, "//") && !strings.Contains(text, "***") {
				patterns = append(patterns, text)
			}
		}

		t.Run("", func(t *testing.T) {
			t.Parallel()
			compareWithGit(t, git, patterns, names)
		})
	}
}

func compareWithGit(t *testing.T, git string, patterns, names []string) {
	t.Helper()

	dir := t.TempDir()
	if output, err := exec.CommandContext(t.Context(), git, "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, output)
	}

	for _, pattern := range patterns {
		if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(pattern+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		command := exec.CommandContext(t.Context(), git, "-C", dir, "check-ignore", "--no-index", "--stdin")
		command.Stdin = strings.NewReader(strings.Join(names, "\n") + "\n")
		output, err := command.Output()

		var exit *exec.ExitError
		if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) { // 1 is for no match
			t.Fatalf("git check-ignore: %v", err)
		}

		list := parsePatterns(t, pattern+"\n"+strings.TrimSuffix(pattern, "/")+"/\n")
		for _, name := range names {
			want := bytes.Contains(append([]byte("\n"), output...), []byte("\n"+name+"\n"))
			if got := list.match(name); got != want {
				t.Errorf("pattern %q, file %q: ignored %t, but git says %t", pattern, name, got, want)
			}
		}
	}
}

func FuzzIgnore(f *testing.F) {
	for _, seed := range []string{"*.go", "a/**/b", "[!a-z]/", `\[x`, "!**/x"} {
		f.Add(seed, "a/b/c.go")
	}

	f.Fuzz(func(_ *testing.T, patterns, name string) {
		if list, err := parseIgnoreList(strings.NewReader(patterns)); err == nil {
			list.match(name)
		}
	})
}
