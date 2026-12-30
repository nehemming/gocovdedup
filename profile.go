package main

import (
	"bufio"
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"
)

// maxLineLength is far more than any line of a profile needs.
const maxLineLength = 1 << 20

var (
	errEmpty        = errors.New("it is empty, so it is not a coverage profile")
	errNoMode       = errors.New(`a coverage profile must start with "mode: set", "mode: count" or "mode: atomic"`)
	errFormat       = errors.New("not a line of a coverage profile")
	errInconsistent = errors.New("the same block has a different number of statements, so the profiles are of different versions of its file")
)

// mode says what the counts of a profile mean. A later one says less than those before it.
type mode int

const (
	modeAtomic mode = iota // how often each block ran, counted safely across goroutines
	modeCount              // how often each block ran
	modeSet                // whether each block ran
)

func (m mode) String() string {
	return [...]string{"atomic", "count", "set"}[m]
}

func parseMode(line []byte) (mode, bool) {
	switch string(line) {
	case "mode: atomic":
		return modeAtomic, true
	case "mode: count":
		return modeCount, true
	case "mode: set":
		return modeSet, true
	default:
		return 0, false
	}
}

// position is a place in a source file.
type position struct {
	line, column uint32
}

func (p position) compare(other position) int {
	return cmp.Or(cmp.Compare(p.line, other.line), cmp.Compare(p.column, other.column))
}

// span is the part of a source file that a block covers.
type span struct {
	start, end position
}

// compare sorts by start. Of those with the same start, the longest is first, so that a span always
// comes before the ones inside it.
func (s span) compare(other span) int {
	return cmp.Or(s.start.compare(other.start), other.end.compare(s.end))
}

// block is code that runs from start to end without a branch.
type block struct {
	span
	statements uint32
	count      uint64
}

// sourceFile has the blocks of one source file, each only once.
type sourceFile struct {
	name    string
	ignored bool
	blocks  []block
	index   map[span]int // where each block is in blocks
}

// profile is the result of merging every profile that it has read.
type profile struct {
	mode   mode
	files  map[string]*sourceFile
	ignore func(name string) bool
}

func newProfile(ignore func(name string) bool) *profile {
	return &profile{files: make(map[string]*sourceFile), ignore: ignore}
}

// read merges a profile, or several that were joined together.
func (p *profile) read(r io.Reader) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, maxLineLength)

	var file *sourceFile

	number := 0
	for scanner.Scan() {
		number++

		line := scanner.Bytes()
		if m, ok := parseMode(line); ok {
			p.mode = max(p.mode, m)

			continue
		}

		if number == 1 {
			return errNoMode
		}

		name, b, ok := parseBlock(line)
		if !ok {
			return fmt.Errorf("line %d: %w: %.200q", number, errFormat, line)
		}

		// The blocks of a file usually follow each other.
		if file == nil || file.name != string(name) {
			file = p.file(name)
		}

		if err := file.add(b); err != nil {
			return fmt.Errorf("line %d: %w", number, err)
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("line %d: %w", number+1, err)
	}

	if number == 0 {
		return errEmpty
	}

	return nil
}

// file returns the source file with a name.
func (p *profile) file(name []byte) *sourceFile {
	file, found := p.files[string(name)]
	if !found {
		file = &sourceFile{name: string(name), index: make(map[span]int)}
		file.ignored = p.ignore(file.name)
		p.files[file.name] = file
	}

	return file
}

func (f *sourceFile) add(b block) error {
	if f.ignored {
		return nil
	}

	at, found := f.index[b.span]
	if !found {
		f.index[b.span] = len(f.blocks)
		f.blocks = append(f.blocks, b)

		return nil
	}

	if f.blocks[at].statements != b.statements {
		return fmt.Errorf("%s: %w", f.name, errInconsistent)
	}

	f.blocks[at].count = addCounts(f.blocks[at].count, b.count)

	return nil
}

// addCounts returns the largest count that Go's own tools can read, if the sum is larger.
func addCounts(a, b uint64) uint64 {
	return min(a+b, math.MaxInt64) // each is at most MaxInt64, so the sum fits
}

// resolve sorts the blocks, and removes each one that smaller blocks describe better. It returns the
// names of the files with blocks that overlap in any other way.
func (p *profile) resolve() []string {
	var conflicts []string

	for _, name := range slices.Sorted(maps.Keys(p.files)) {
		if !p.files[name].resolve() {
			conflicts = append(conflicts, name)
		}
	}

	return conflicts
}

func (f *sourceFile) resolve() bool {
	slices.SortFunc(f.blocks, func(a, b block) int { return a.compare(b.span) })
	f.index = nil // the blocks have moved, and nothing is added after this

	// With a conflict, it is not known which blocks are right, so this looks for one before it
	// changes any.
	divided := make(map[int][]int)

	for i, b := range f.blocks {
		inside, overlapping := divide(b, f.blocks[i+1:])
		if len(inside) > 0 {
			divided[i] = inside
		} else if overlapping {
			return false
		}
	}

	if len(divided) == 0 {
		return true
	}

	kept := f.blocks[:0]

	for i, b := range f.blocks {
		inside, found := divided[i]
		if !found {
			kept = append(kept, b)

			continue
		}

		// These come later in the loop, so a block can be divided again.
		for _, at := range inside {
			smaller := &f.blocks[i+1+at]
			smaller.count = addCounts(smaller.count, b.count)
		}
	}

	f.blocks = kept

	return true
}

// divide finds the blocks that b consists of, among those that follow it. It finds none if they do
// not have exactly the statements of b, and says whether any of them overlaps b.
func divide(b block, following []block) (inside []int, overlapping bool) {
	var statements uint64

	end := b.start

	for i, other := range following {
		if other.start.compare(b.end) >= 0 {
			break
		}

		overlapping = true

		// One that starts before the end of the last one has to be a part of that one.
		part := other.start.compare(end) < 0
		if other.end.compare(b.end) > 0 || part && other.end.compare(end) > 0 {
			return nil, true
		}

		if !part {
			inside = append(inside, i)
			statements += uint64(other.statements)
			end = other.end
		}
	}

	if statements != uint64(b.statements) {
		return nil, overlapping
	}

	return inside, overlapping
}

// write writes the profile in the format of "go test -coverprofile". The writer keeps any error.
func (p *profile) write(w *bufio.Writer) {
	w.WriteString("mode: " + p.mode.String() + "\n")

	for _, name := range slices.Sorted(maps.Keys(p.files)) {
		for _, b := range p.files[name].blocks {
			if p.mode == modeSet {
				b.count = min(b.count, 1)
			}

			w.WriteString(name)
			w.Write(b.append(w.AvailableBuffer()))
		}
	}
}

// append adds the text of a block, which follows the name of its file.
func (b block) append(text []byte) []byte {
	for _, field := range [...]struct {
		before byte
		value  uint64
	}{
		{':', uint64(b.start.line)},
		{'.', uint64(b.start.column)},
		{',', uint64(b.end.line)},
		{'.', uint64(b.end.column)},
		{' ', uint64(b.statements)},
		{' ', b.count},
	} {
		text = append(text, field.before)
		text = strconv.AppendUint(text, field.value, 10)
	}

	return append(text, '\n')
}

// parseBlock reads a line such as "example.com/app/main.go:5.24,7.2 2 1". The numbers are the start,
// the end, the statements and the count. The name is a part of line.
func parseBlock(line []byte) (name []byte, b block, ok bool) {
	// The name can have a colon too, such as in C:\app\main.go.
	colon := bytes.LastIndexByte(line, ':')
	if colon < 1 {
		return nil, block{}, false
	}

	numbers := numberReader{text: line[colon+1:], ok: true}
	b.start.line = numbers.uint32('.')
	b.start.column = numbers.uint32(',')
	b.end.line = numbers.uint32('.')
	b.end.column = numbers.uint32(' ')
	b.statements = numbers.uint32(' ')
	b.count = numbers.last()

	return line[:colon], b, numbers.ok && b.start.compare(b.end) <= 0
}

// numberReader takes numbers from the start of a text. ok becomes false if one is missing, too large
// or has the wrong character after it.
type numberReader struct {
	text []byte
	ok   bool
}

func (r *numberReader) uint32(after byte) uint32 {
	value := r.next(math.MaxUint32)
	if len(r.text) == 0 || r.text[0] != after {
		r.ok = false

		return 0
	}

	r.text = r.text[1:]

	return uint32(value) //nolint:gosec // next checked the size
}

func (r *numberReader) last() uint64 {
	value := r.next(math.MaxInt64)
	r.ok = r.ok && len(r.text) == 0

	return value
}

func (r *numberReader) next(limit uint64) uint64 {
	var value uint64

	digits := 0
	for digits < len(r.text) && '0' <= r.text[digits] && r.text[digits] <= '9' {
		digit := uint64(r.text[digits] - '0')
		if value > (limit-digit)/10 {
			r.ok = false

			return 0
		}

		value = value*10 + digit
		digits++
	}

	r.ok = r.ok && digits > 0
	r.text = r.text[digits:]

	return value
}
