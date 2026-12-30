package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

var errPattern = errors.New("not a valid pattern")

// ignoreList says which source files to leave out. The zero value leaves out none.
type ignoreList struct {
	patterns []ignorePattern
}

type ignorePattern struct {
	expression *regexp.Regexp
	keep       bool // the pattern started with !
}

// parseIgnoreList reads one pattern from each line.
func parseIgnoreList(r io.Reader) (*ignoreList, error) {
	var list ignoreList

	scanner := bufio.NewScanner(r)
	for number := 1; scanner.Scan(); number++ {
		// Some editors on Windows put a byte order mark at the start of a file.
		text := trimSpaces(strings.TrimPrefix(scanner.Text(), "\ufeff"))
		if text == "" || text[0] == '#' {
			continue
		}

		glob, keep := strings.CutPrefix(text, "!")

		expression, err := compileGlob(glob)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w: %q", number, err, text)
		}

		list.patterns = append(list.patterns, ignorePattern{expression: expression, keep: keep})
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}

	return &list, nil
}

// trimSpaces removes spaces from the end, but not one that is part of the pattern because it has a
// backslash before it.
func trimSpaces(text string) string {
	trimmed := strings.TrimRight(text, " \t")

	backslashes := len(trimmed) - len(strings.TrimRight(trimmed, `\`))
	if backslashes%2 == 1 && trimmed != text {
		return text[:len(trimmed)+1]
	}

	return trimmed
}

// match reports whether to leave out a file. The last pattern that matches decides.
func (l *ignoreList) match(name string) bool {
	// Go always writes import paths with /, but a file outside a module can have a path of Windows.
	name = strings.TrimPrefix(strings.ReplaceAll(name, `\`, "/"), "/")

	for i := len(l.patterns) - 1; i >= 0; i-- {
		if l.patterns[i].expression.MatchString(name) {
			return !l.patterns[i].keep
		}
	}

	return false
}

// compileGlob turns a pattern into a regular expression for the whole name of a file.
func compileGlob(glob string) (*regexp.Regexp, error) {
	var expression strings.Builder

	expression.WriteString(`(?s)\A`)

	// Without a slash before its end, a pattern is for a name in any directory.
	if !strings.Contains(strings.TrimSuffix(glob, "/"), "/") {
		expression.WriteString(`(?:.*/)?`)
	}

	rest, directory := strings.CutSuffix(strings.TrimPrefix(glob, "/"), "/")
	if strings.Trim(rest, "/") == "" {
		return nil, errPattern
	}

	for start := true; rest != ""; {
		part, length, err := translate(rest, start)
		if err != nil {
			return nil, err
		}

		expression.WriteString(part)

		start = rest[length-1] == '/'
		rest = rest[length:]
	}

	if directory {
		expression.WriteString(`/.+`)
	}

	expression.WriteString(`\z`)

	// Everything from the pattern was checked and escaped above, so this is always valid.
	return regexp.MustCompile(expression.String()), nil
}

// translate turns the first part of a pattern into a regular expression, and returns how long that
// part was. start is whether it follows a slash, or is the first.
func translate(glob string, start bool) (expression string, length int, err error) {
	switch {
	case start && strings.HasPrefix(glob, "**/"):
		return `(?:.*/)?`, len("**/"), nil
	case start && glob == "**":
		return `.+`, len("**"), nil
	case glob[0] == '*':
		return `[^/]*`, 1, nil
	case glob[0] == '?':
		return `[^/]`, 1, nil
	case glob[0] == '[':
		return translateClass(glob)
	case glob == `\`:
		return "", 0, errPattern
	default:
		character, length := nextCharacter(glob)

		return regexp.QuoteMeta(string(character)), length, nil
	}
}

// translateClass translates a set of characters, such as [a-z] or [!0-9]. No set matches a slash.
func translateClass(glob string) (expression string, length int, err error) {
	at, class := 1, `[`
	if strings.HasPrefix(glob, "[!") || strings.HasPrefix(glob, "[^") {
		at, class = 2, `[^/`
	}

	empty := class == `[`

	for first := at; at < len(glob); {
		if glob[at] == ']' && at > first { // one that comes first is part of the set
			if empty {
				return `[^\x00-\x{10FFFF}]`, at + 1, nil // matches nothing
			}

			return class + `]`, at + 1, nil
		}

		low, size := nextCharacter(glob[at:])
		at += size
		high := low

		// A - is a range, unless it comes first or last.
		if rest := glob[at:]; len(rest) > 1 && rest[0] == '-' && rest[1] != ']' {
			high, size = nextCharacter(rest[1:])
			at += 1 + size
		}

		if low > high {
			return "", 0, errPattern
		}

		if part := characterRange(low, high); part != "" {
			class, empty = class+part, false
		}
	}

	return "", 0, errPattern
}

// characterRange returns the inside of a set in a regular expression, without the slash if that is
// in the range. It uses numbers, because those have no special meaning.
func characterRange(low, high rune) string {
	switch {
	case low > high:
		return ""
	case low <= '/' && '/' <= high:
		return characterRange(low, '/'-1) + characterRange('/'+1, high)
	default:
		return fmt.Sprintf(`\x{%x}-\x{%x}`, low, high)
	}
}

// nextCharacter returns the first character of a pattern, without the backslash that it may have
// before it, and the length of both.
func nextCharacter(glob string) (character rune, length int) {
	backslash := 0
	if len(glob) > 1 && glob[0] == '\\' {
		backslash = 1
	}

	character, size := utf8.DecodeRuneInString(glob[backslash:])

	return character, backslash + size
}
