package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

var (
	errNoProfiles    = errors.New("no profiles given")
	errUnknownOption = errors.New("unknown option")
	errNeedsFile     = errors.New("needs a file")
	errNoValue       = errors.New("does not have a value")
	errOneDash       = errors.New("needs two dashes")
)

// options are what the command line asks for.
type options struct {
	ignoreFile  string
	output      string
	showHelp    bool
	showVersion bool
	profiles    []string
}

// option is one that the command line can have. It either names a file or is turned on.
type option struct {
	letter rune
	word   string
	file   *string
	on     *bool
}

type optionList []option

// parseArgs reads the command line, in the way of POSIX and GNU: one dash is for letters, which can
// be together, and two dashes are for a word. Package flag of Go does not tell those apart. Options
// can also come after profiles, up to "--".
func parseArgs(args []string) (options, error) {
	var opts options

	list := optionList{
		{letter: 'i', word: "ignore", file: &opts.ignoreFile},
		{letter: 'o', word: "output", file: &opts.output},
		{letter: 'v', word: "version", on: &opts.showVersion},
		{letter: 'h', word: "help", on: &opts.showHelp},
	}

	for len(args) > 0 {
		arg := args[0]
		args = args[1:]

		var err error

		switch {
		case arg == "--":
			opts.profiles = append(opts.profiles, args...)
			args = nil
		case arg == stdinName || !strings.HasPrefix(arg, "-"):
			opts.profiles = append(opts.profiles, arg)
		case strings.HasPrefix(arg, "--"):
			args, err = list.parseWord(arg, args)
		default:
			args, err = list.parseLetters(arg, args)
		}

		if err != nil {
			return options{}, err
		}
	}

	if len(opts.profiles) == 0 && !opts.showHelp && !opts.showVersion {
		return options{}, errNoProfiles
	}

	return opts, nil
}

// parseWord reads an option such as --version, --output=FILE or --output FILE. It returns the
// arguments that are left.
func (l optionList) parseWord(arg string, rest []string) ([]string, error) {
	name, value, hasValue := strings.Cut(arg, "=")

	found := l.findWord(name[len("--"):])
	if found == nil {
		return nil, fmt.Errorf("%w %s", errUnknownOption, name)
	}

	if found.on != nil {
		if hasValue {
			return nil, fmt.Errorf("%s %w", name, errNoValue)
		}

		*found.on = true

		return rest, nil
	}

	if !hasValue {
		return found.takeFile(name, rest)
	}

	_, err := found.takeFile(name, []string{value})

	return rest, err
}

// parseLetters reads options such as -v, -vh, -oFILE or -o FILE. It returns the arguments that are
// left.
func (l optionList) parseLetters(arg string, rest []string) ([]string, error) {
	// Without this, -ignore would be -i with a file named "gnore".
	if word, _, _ := strings.Cut(arg[1:], "="); len(word) > 1 && l.findWord(word) != nil {
		return nil, fmt.Errorf("-%s %w: --%s", word, errOneDash, word)
	}

	for at, letter := range arg[1:] {
		name := "-" + string(letter)

		index := slices.IndexFunc(l, func(o option) bool { return o.letter == letter })
		if index < 0 {
			return nil, fmt.Errorf("%w %s", errUnknownOption, name)
		}

		found := &l[index]
		if found.on != nil {
			*found.on = true

			continue
		}

		// What follows the letter is the file.
		if value := arg[1+at+1:]; value != "" {
			_, err := found.takeFile(name, []string{value})

			return rest, err
		}

		return found.takeFile(name, rest)
	}

	return rest, nil
}

func (l optionList) findWord(word string) *option {
	index := slices.IndexFunc(l, func(o option) bool { return o.word == word })
	if index < 0 {
		return nil
	}

	return &l[index]
}

// takeFile takes the first argument as the file of an option, whatever it is, and returns the others.
func (o *option) takeFile(name string, args []string) ([]string, error) {
	if len(args) == 0 || args[0] == "" {
		return nil, fmt.Errorf("%s %w", name, errNeedsFile)
	}

	*o.file = args[0]

	return args[1:], nil
}
