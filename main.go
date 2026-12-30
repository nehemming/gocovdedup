// Command gocovdedup merges Go coverage profiles into one, in which each block of code appears once.
//
// Usage:
//
//	gocovdedup [-ignore FILE] [-o FILE] PROFILE...
//
// Each PROFILE is a file that "go test -coverprofile" wrote, or - for standard input. Several
// profiles can be joined together in one file, so this works too:
//
//	cat *.out | gocovdedup - > coverage.txt
//
// The options are:
//
//	-ignore FILE
//		Leave out the source files that match the patterns in FILE. Without this option,
//		.coverignore in the current directory is used, if there is one.
//	-o FILE
//		Write the result to FILE instead of standard output. FILE can be one of the profiles,
//		because it is written last.
//	-version
//		Show the version, the commit it was built from, and the SHA-256 checksum of this program.
//	-h, -help
//		Show the help.
//
// Two dashes work too, such as --version.
//
// # Merging
//
// Two blocks are the same if they have the same file, start and end. Their counts are added, or, in
// the mode "set", a block is covered if any profile covers it. Blocks that only touch are never
// joined, because one can run without the other.
//
// Profiles with different modes can be merged. The result then has the mode that says least: "set"
// before "count", and "count" before "atomic".
//
// Different versions of Go can divide the same code into larger or smaller blocks. If the smaller
// ones have all the statements of the larger one, only they are kept, and its count is added to each.
// Any other overlap means that the profiles are not of the same source code. The blocks are then all
// kept, with a warning.
//
// # Ignoring files
//
// A pattern is matched with the name of a source file as profiles have it, which starts with the
// import path of its package. The patterns are like those of .gitignore:
//
//	*_gen.go              files with such a name, in any directory
//	mocks/                everything in any directory named mocks
//	example.com/app/*.go  files in that directory, but not in those below it
//	**/internal/*.go      files in any directory named internal
//	!keep_gen.go          do not ignore this one, although an earlier pattern matches it
//	# text                a comment
//
// The last pattern that matches a file decides. There are two differences from .gitignore: only a
// pattern that ends with / matches a directory, and ! can bring back a file from an ignored one.
//
// # Exit status
//
// The status is 0 if the result was written, 1 if something failed, and 2 if the arguments are wrong.
package main

import (
	"bufio"
	"cmp"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
)

const (
	defaultIgnoreFile = ".coverignore"
	stdinName         = "-"
	unknown           = "unknown" // what -version shows for anything that it cannot find out

	exitOK     = 0
	exitFailed = 1
	exitUsage  = 2
)

const usage = `gocovdedup merges Go coverage profiles into one, in which each block of code appears once.

Usage:

  gocovdedup [-ignore FILE] [-o FILE] PROFILE...

Each PROFILE is a file that "go test -coverprofile" wrote, or - for standard input.

Options:

  -ignore FILE  leave out the source files that match the patterns in FILE
                (default .coverignore, if there is one)
  -o FILE       write the result to FILE instead of standard output
  -version      show the version, commit and checksum of this program
  -h, -help     show this help

Two dashes work too, such as --version.

Examples:

  gocovdedup -o coverage.txt unit.out integration.out
  cat *.out | gocovdedup - > coverage.txt

More: https://github.com/nehemming/gocovdedup
`

// The linker sets these. See .goreleaser.yaml.
var (
	version string
	commit  string
)

var errNoProfiles = errors.New("no profiles given")

// options are what the command line asks for.
type options struct {
	ignoreFile  string
	output      string
	showVersion bool
	profiles    []string
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run is the whole program. It returns the exit status.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args)

	switch {
	case errors.Is(err, flag.ErrHelp):
		err = printText(stdout, usage)
	case err != nil:
		_ = printText(stderr, fmt.Sprintf("gocovdedup: %v\nRun \"gocovdedup -help\" for how to use it.\n", err))

		return exitUsage
	case opts.showVersion:
		info, _ := debug.ReadBuildInfo()
		program, _ := os.Executable() // without a name, there is no checksum
		err = printText(stdout, versionText(info, checksum(program)))
	default:
		err = merge(opts, stdin, stdout, stderr)
	}

	if err != nil {
		_ = printText(stderr, fmt.Sprintf("gocovdedup: %v\n", err))

		return exitFailed
	}

	return exitOK
}

func printText(w io.Writer, text string) error {
	if _, err := io.WriteString(w, text); err != nil {
		return fmt.Errorf("write: %w", err)
	}

	return nil
}

// parseArgs reads the command line. Options can also come after profiles, up to "--".
func parseArgs(args []string) (options, error) {
	var opts options

	flags := flag.NewFlagSet("gocovdedup", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // run shows the error and the help
	flags.StringVar(&opts.ignoreFile, "ignore", "", "")
	flags.StringVar(&opts.output, "o", "", "")
	flags.BoolVar(&opts.showVersion, "version", false, "")

	for len(args) > 0 {
		arg := args[0]
		if arg == "--" {
			opts.profiles = append(opts.profiles, args[1:]...)

			break
		}

		if arg == stdinName || !strings.HasPrefix(arg, "-") {
			opts.profiles = append(opts.profiles, arg)
			args = args[1:]

			continue
		}

		// One option at a time, with its value, which can be anything, even "--".
		length := min(optionLength(flags, arg), len(args))
		if err := flags.Parse(args[:length]); err != nil {
			return options{}, err //nolint:wrapcheck // the message is complete, and run looks for ErrHelp
		}

		args = args[length:]
	}

	if len(opts.profiles) == 0 && !opts.showVersion {
		return options{}, errNoProfiles
	}

	return opts, nil
}

// optionLength returns 2 if the value of an option is the next argument, and otherwise 1.
func optionLength(flags *flag.FlagSet, arg string) int {
	option := flags.Lookup(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"))
	if option == nil { // such as -o=FILE, -help, or one that does not exist
		return 1
	}

	if value, ok := option.Value.(interface{ IsBoolFlag() bool }); ok && value.IsBoolFlag() {
		return 1
	}

	return 2
}

// merge reads every profile before it writes anything, so a problem never leaves half a result.
func merge(opts options, stdin io.Reader, stdout, stderr io.Writer) error {
	ignored, err := loadIgnoreFile(opts.ignoreFile)
	if err != nil {
		return err
	}

	merged := newProfile(ignored.match)

	for _, name := range opts.profiles {
		if err := readProfile(merged, name, stdin); err != nil {
			return err
		}
	}

	for _, conflict := range merged.resolve() {
		_ = printText(stderr, fmt.Sprintf(
			"gocovdedup: warning: %s: blocks overlap, so the profiles may be of different versions of this file\n", conflict))
	}

	if opts.output == "" {
		return writeProfile(merged, stdout)
	}

	return writeFile(merged, opts.output)
}

// loadIgnoreFile reads the patterns in the named file. With no name, it uses the default file, which
// does not have to exist.
func loadIgnoreFile(name string) (*ignoreList, error) {
	file, err := os.Open(cmp.Or(name, defaultIgnoreFile))
	if name == "" && errors.Is(err, fs.ErrNotExist) {
		return &ignoreList{}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("ignore file: %w", err)
	}
	defer file.Close() //nolint:errcheck // it was only read

	ignored, err := parseIgnoreList(file)
	if err != nil {
		return nil, fmt.Errorf("ignore file %s: %w", file.Name(), err)
	}

	return ignored, nil
}

func readProfile(merged *profile, name string, stdin io.Reader) error {
	if name == stdinName {
		if err := merged.read(stdin); err != nil {
			return fmt.Errorf("standard input: %w", err)
		}

		return nil
	}

	file, err := os.Open(name) //nolint:gosec // the user chose this file
	if err != nil {
		return fmt.Errorf("profile: %w", err)
	}
	defer file.Close() //nolint:errcheck // it was only read

	if err := merged.read(file); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	return nil
}

func writeProfile(merged *profile, w io.Writer) error {
	buffered := bufio.NewWriter(w)
	merged.write(buffered)

	if err := buffered.Flush(); err != nil {
		return fmt.Errorf("write: %w", err)
	}

	return nil
}

func writeFile(merged *profile, name string) error {
	file, err := os.Create(name) //nolint:gosec // the user chose this file
	if err != nil {
		return fmt.Errorf("output: %w", err)
	}

	// Some file systems report a failed write only when the file is closed.
	return errors.Join(writeProfile(merged, file), file.Close())
}

// versionText describes this build. The linker sets the version and commit of a release. For any
// other build, such as with go install, it is what Go recorded.
func versionText(info *debug.BuildInfo, sum string) string {
	builtVersion, builtCommit := version, commit

	if info != nil {
		builtVersion = cmp.Or(builtVersion, info.Main.Version)

		for _, setting := range info.Settings {
			if setting.Key == "vcs.revision" {
				builtCommit = cmp.Or(builtCommit, setting.Value)
			}
		}
	}

	return fmt.Sprintf("gocovdedup %s\ncommit     %s\nsha256     %s\nbuilt      %s %s/%s\n",
		cmp.Or(builtVersion, unknown), cmp.Or(builtCommit, unknown), sum, runtime.Version(), runtime.GOOS, runtime.GOARCH)
}

// checksum returns the SHA-256 checksum of a file, to compare with SHA256SUMS of a release. The rest
// of the version is useful without it, so it is no error if the file cannot be read.
func checksum(name string) string {
	content, err := os.ReadFile(name) //nolint:gosec // this is the program itself
	if err != nil {
		return unknown
	}

	return fmt.Sprintf("%x", sha256.Sum256(content))
}
