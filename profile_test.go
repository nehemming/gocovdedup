package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

func ignoreNothing(string) bool { return false }

// mergeText merges profiles, and returns the result and the files with conflicts.
func mergeText(t *testing.T, inputs ...string) (output string, conflicts []string) {
	t.Helper()

	merged := newProfile(ignoreNothing)
	for _, input := range inputs {
		if err := merged.read(strings.NewReader(input)); err != nil {
			t.Fatalf("read %q: %v", input, err)
		}
	}

	conflicts = merged.resolve()

	var text strings.Builder
	if err := writeProfile(merged, &text); err != nil {
		t.Fatal(err)
	}

	return text.String(), conflicts
}

func TestMerge(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name   string
		inputs []string
		want   string
	}{
		{
			name:   "sorts files and blocks",
			inputs: []string{"mode: set\nb.go:3.1,4.1 1 1\nb.go:1.5,2.1 1 1\nb.go:1.2,1.4 1 1\na.go:10.1,11.1 1 0\na.go:9.1,9.2 1 0\n"},
			want:   "mode: set\na.go:9.1,9.2 1 0\na.go:10.1,11.1 1 0\nb.go:1.2,1.4 1 1\nb.go:1.5,2.1 1 1\nb.go:3.1,4.1 1 1\n",
		},
		{
			name:   "covered if any profile covers it",
			inputs: []string{"mode: set\na.go:1.1,2.1 1 0\na.go:3.1,4.1 1 1\n", "mode: set\na.go:1.1,2.1 1 1\na.go:3.1,4.1 1 0\n"},
			want:   "mode: set\na.go:1.1,2.1 1 1\na.go:3.1,4.1 1 1\n",
		},
		{
			name:   "set never counts",
			inputs: []string{"mode: set\na.go:1.1,2.1 1 1\n", "mode: set\na.go:1.1,2.1 1 1\n"},
			want:   "mode: set\na.go:1.1,2.1 1 1\n",
		},
		{
			name:   "adds counts",
			inputs: []string{"mode: count\na.go:1.1,2.1 1 3\n", "mode: count\na.go:1.1,2.1 1 4\n"},
			want:   "mode: count\na.go:1.1,2.1 1 7\n",
		},
		{
			name:   "the sum does not overflow",
			inputs: []string{"mode: atomic\na.go:1.1,2.1 1 9223372036854775807\n", "mode: atomic\na.go:1.1,2.1 1 9223372036854775807\n"},
			want:   "mode: atomic\na.go:1.1,2.1 1 9223372036854775807\n",
		},
		{
			name:   "blocks that touch stay apart",
			inputs: []string{"mode: set\na.go:1.1,2.10 1 1\na.go:2.10,4.3 1 0\n"},
			want:   "mode: set\na.go:1.1,2.10 1 1\na.go:2.10,4.3 1 0\n",
		},
		{
			name:   "profiles joined in one input",
			inputs: []string{"mode: set\na.go:1.1,2.1 1 0\nmode: set\na.go:1.1,2.1 1 1\n"},
			want:   "mode: set\na.go:1.1,2.1 1 1\n",
		},
		{
			name:   "blocks of files that alternate, in different orders",
			inputs: []string{"mode: count\na.go:1.1,2.1 1 1\nb.go:1.1,2.1 1 1\na.go:3.1,4.1 1 1\n", "mode: count\na.go:3.1,4.1 1 1\na.go:1.1,2.1 1 1\nb.go:1.1,2.1 1 1\n"},
			want:   "mode: count\na.go:1.1,2.1 1 2\na.go:3.1,4.1 1 2\nb.go:1.1,2.1 1 2\n",
		},
		{
			name:   "count and atomic",
			inputs: []string{"mode: atomic\na.go:1.1,2.1 1 3\n", "mode: count\na.go:1.1,2.1 1 4\n"},
			want:   "mode: count\na.go:1.1,2.1 1 7\n",
		},
		{
			name:   "count and set",
			inputs: []string{"mode: count\na.go:1.1,2.1 1 3\nb.go:1.1,2.1 1 5\n", "mode: set\na.go:1.1,2.1 1 1\n"},
			want:   "mode: set\na.go:1.1,2.1 1 1\nb.go:1.1,2.1 1 1\n",
		},
		{
			name:   "no blocks",
			inputs: []string{"mode: atomic\n"},
			want:   "mode: atomic\n",
		},
		{
			name:   "Windows line ends and path, and no line end at the end",
			inputs: []string{"mode: set\r\nC:\\my app\\a.go:1.1,2.1 1 1"},
			want:   "mode: set\nC:\\my app\\a.go:1.1,2.1 1 1\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, conflicts := mergeText(t, test.inputs...)
			if got != test.want || conflicts != nil {
				t.Errorf("got:\n%s\nconflicts %q, want:\n%s", got, conflicts, test.want)
			}

			// A result can be merged again, and stays the same.
			if again, _ := mergeText(t, got); again != got {
				t.Errorf("merged again:\n%s", again)
			}
		})
	}
}

func TestOverlap(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name     string
		blocks   string
		want     string
		conflict bool
	}{
		{
			name:   "one smaller block with the same statements",
			blocks: "a.go:1.10,9.2 2 5\na.go:2.1,8.4 2 1\n",
			want:   "a.go:2.1,8.4 2 6\n",
		},
		{
			name:   "several smaller blocks",
			blocks: "a.go:1.1,9.1 3 5\na.go:2.1,3.1 1 1\na.go:5.1,6.1 2 0\n",
			want:   "a.go:2.1,3.1 1 6\na.go:5.1,6.1 2 5\n",
		},
		{
			name:   "divided twice",
			blocks: "a.go:1.1,9.1 3 1\na.go:1.1,6.1 2 10\na.go:2.1,3.1 1 100\na.go:4.1,5.1 1 200\na.go:7.1,8.1 1 300\n",
			want:   "a.go:2.1,3.1 1 111\na.go:4.1,5.1 1 211\na.go:7.1,8.1 1 301\n",
		},
		{
			name:   "no statements",
			blocks: "a.go:1.1,1.3 0 1\na.go:1.1,1.1 0 0\n",
			want:   "a.go:1.1,1.1 0 1\n",
		},
		{
			name:     "smaller block with fewer statements",
			blocks:   "a.go:1.1,9.1 3 5\na.go:2.1,3.1 1 1\n",
			want:     "a.go:1.1,9.1 3 5\na.go:2.1,3.1 1 1\n",
			conflict: true,
		},
		{
			name:     "neither is inside the other",
			blocks:   "a.go:1.1,5.1 1 1\na.go:3.1,9.1 1 0\n",
			want:     "a.go:1.1,5.1 1 1\na.go:3.1,9.1 1 0\n",
			conflict: true,
		},
		{
			name:     "smaller blocks that overlap each other",
			blocks:   "a.go:1.1,9.1 1 1\na.go:2.1,5.1 1 0\na.go:4.1,6.1 1 0\n",
			want:     "a.go:1.1,9.1 1 1\na.go:2.1,5.1 1 0\na.go:4.1,6.1 1 0\n",
			conflict: true,
		},
		{
			name:     "a conflict leaves blocks that could be divided",
			blocks:   "a.go:1.1,8.1 1 1\na.go:2.1,9.1 1 0\na.go:3.1,4.1 1 0\n",
			want:     "a.go:1.1,8.1 1 1\na.go:2.1,9.1 1 0\na.go:3.1,4.1 1 0\n",
			conflict: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, conflicts := mergeText(t, "mode: count\n"+test.blocks)
			if got != "mode: count\n"+test.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, test.want)
			}

			if want := test.conflict; want != slices.Equal(conflicts, []string{"a.go"}) {
				t.Errorf("conflicts %q, want one: %t", conflicts, want)
			}

			if again, _ := mergeText(t, got); again != got {
				t.Errorf("merged again:\n%s", again)
			}
		})
	}
}

// Go 1.27 divides code into smaller blocks than Go 1.25. With profiles of both, the result has to be
// what it is with Go 1.27 alone.
func TestVersionsOfGo(t *testing.T) {
	t.Parallel()

	oldGo, newGo, other := readFile(t, "testdata/go1.25.out"), readFile(t, "testdata/go1.27.out"), readFile(t, "testdata/go1.27-other-test.out")
	want, _ := mergeText(t, newGo, other)

	for _, inputs := range [][]string{{oldGo, other}, {other, oldGo}, {oldGo, newGo, other}} {
		got, conflicts := mergeText(t, inputs...)
		if got != want || conflicts != nil {
			t.Errorf("got:\n%s\nconflicts %q, want:\n%s", got, conflicts, want)
		}
	}

	// One profile has nothing to merge, so only the order can change.
	got, _ := mergeText(t, oldGo)
	if lines(got) != lines(oldGo) {
		t.Errorf("got:\n%s\nwant:\n%s", got, oldGo)
	}
}

// go tool cover merges blocks too, so for a real profile its report has to stay the same.
func TestGoToolCover(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("runs the go command")
	}

	for _, m := range []string{"set", "count", "atomic"} {
		t.Run(m, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			before, after := filepath.Join(dir, "before.out"), filepath.Join(dir, "after.out")
			goCommand(t, "test", "-count=1", "-covermode="+m, "-coverpkg=./...", "-coverprofile="+before, "./...")

			got, conflicts := mergeText(t, readFile(t, before))
			if conflicts != nil {
				t.Errorf("conflicts %q", conflicts)
			}

			if err := os.WriteFile(after, []byte(got), 0o600); err != nil {
				t.Fatal(err)
			}

			if strings.Count(readFile(t, before), "\n") <= strings.Count(got, "\n") {
				t.Errorf("nothing was merged:\n%s", got)
			}

			want := goCommand(t, "tool", "cover", "-func="+before)
			if report := goCommand(t, "tool", "cover", "-func="+after); report != want {
				t.Errorf("got:\n%s\nwant:\n%s", report, want)
			}
		})
	}
}

func goCommand(t *testing.T, args ...string) string {
	t.Helper()

	command := exec.CommandContext(t.Context(), "go", args...)
	command.Dir = "testdata/project"

	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("go %q: %v\n%s", args, err, output)
	}

	return string(output)
}

func TestReadErrors(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, input string
		want        error
		message     string
	}{
		{name: "empty", input: "", want: errEmpty},
		{name: "no mode", input: "a.go:1.1,2.1 1 1\n", want: errNoMode},
		{name: "unknown mode", input: "mode: other\n", want: errNoMode},
		{name: "unknown mode later", input: "mode: set\nmode: other\n", want: errFormat, message: "line 2: "},
		{name: "blank line", input: "mode: set\n\n", want: errFormat},
		{name: "no name", input: "mode: set\n:1.1,2.1 1 1\n", want: errFormat},
		{name: "no numbers", input: "mode: set\na.go:\n", want: errFormat},
		{name: "a number is missing", input: "mode: set\na.go:1.1,2.1 1\n", want: errFormat},
		{name: "a number is empty", input: "mode: set\na.go:1.,2.1 1 1\n", want: errFormat},
		{name: "wrong separator", input: "mode: set\na.go:1.1-2.1 1 1\n", want: errFormat},
		{name: "text after it", input: "mode: set\na.go:1.1,2.1 1 1x\n", want: errFormat},
		{name: "negative", input: "mode: set\na.go:1.1,2.1 1 -1\n", want: errFormat},
		{name: "too large a line number", input: "mode: set\na.go:4294967296.1,4294967296.2 1 1\n", want: errFormat},
		{name: "too large a count", input: "mode: set\na.go:1.1,2.1 1 9223372036854775808\n", want: errFormat},
		{name: "ends before it starts", input: "mode: set\na.go:2.1,1.1 1 1\n", want: errFormat},
		{name: "cut off", input: "mode: set\na.go:1.1,2.1 1 1\na.go:3.1,4", want: errFormat, message: "line 3: "},
		{name: "different statements", input: "mode: set\na.go:1.1,2.1 1 1\na.go:1.1,2.1 2 1\n", want: errInconsistent, message: "line 3: a.go: "},
		{name: "too long a line", input: "mode: set\n" + strings.Repeat("a", maxLineLength+1), want: bufio.ErrTooLong, message: "line 2: "},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			err := newProfile(ignoreNothing).read(strings.NewReader(test.input))
			if !errors.Is(err, test.want) || !strings.HasPrefix(fmt.Sprint(err), test.message) {
				t.Errorf("got %v, want %q and %v", err, test.message, test.want)
			}
		})
	}

	if err := newProfile(ignoreNothing).read(iotest.ErrReader(io.ErrClosedPipe)); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("got %v", err)
	}
}

func TestLargestNumbers(t *testing.T) {
	t.Parallel()

	want := fmt.Sprintf("mode: count\na.go:%d.%d,%d.%d %d %d\n",
		math.MaxUint32, math.MaxUint32, math.MaxUint32, math.MaxUint32, math.MaxUint32, math.MaxInt64)
	if got, _ := mergeText(t, want); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// Whatever is read, the result is a profile that has every block that was covered, and that does not
// change when it is merged again.
func FuzzMerge(f *testing.F) {
	for _, seed := range []string{
		"mode: set\na.go:1.1,2.1 1 1\na.go:2.1,3.1 1 0\n",
		"mode: count\na.go:1.1,9.1 3 5\na.go:2.1,3.1 1 1\na.go:5.1,6.1 2 0\nmode: atomic\nb.go:1.1,2.1 1 1\n",
		"mode: count\na.go:1.1,5.1 1 1\na.go:3.1,9.1 1 0\n",
		"mode: count\na.go:1.1,8.1 1 1\na.go:2.1,9.1 1 0\na.go:3.1,4.1 1 0\n",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, input string) {
		first := newProfile(ignoreNothing)
		if first.read(strings.NewReader(input)) != nil {
			return
		}

		statements := func(p *profile, covered bool) (sum uint64) {
			for _, file := range p.files {
				for _, b := range file.blocks {
					if !covered || b.count > 0 {
						sum += uint64(b.statements)
					}
				}
			}

			return sum
		}

		allBefore, coveredBefore := statements(first, false), statements(first, true)

		first.resolve()

		// Dividing a block removes statements that were there twice, and never adds one.
		all, covered := statements(first, false), statements(first, true)
		if all > allBefore || covered > coveredBefore || coveredBefore > 0 && covered == 0 {
			t.Fatalf("%d of %d statements became %d of %d", coveredBefore, allBefore, covered, all)
		}

		var once strings.Builder
		if err := writeProfile(first, &once); err != nil {
			t.Fatal(err)
		}

		if twice, _ := mergeText(t, once.String()); twice != once.String() {
			t.Fatalf("got:\n%s\nthe second time:\n%s", once.String(), twice)
		}
	})
}

func readFile(t *testing.T, name string) string {
	t.Helper()

	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}

	return string(content)
}

// lines returns the lines of a text in alphabetical order.
func lines(text string) string {
	sorted := strings.Split(text, "\n")
	slices.Sort(sorted)

	return strings.Join(sorted, "\n")
}
