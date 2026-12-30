package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"testing"
)

const (
	benchFiles  = 200
	benchBlocks = 50 // in each file
)

// benchProfile returns what "go test -coverpkg=./... ./..." writes for a number of packages: each
// one lists every block of the module.
func benchProfile(packages int) []byte {
	var text bytes.Buffer

	text.WriteString("mode: atomic\n")

	for pkg := range packages {
		for file := range benchFiles {
			for i := range benchBlocks {
				fmt.Fprintf(&text, "example.com/organization/project/internal/package%d/file.go:%d.13,%d.2 3 %d\n", file, 10*i+1, 10*i+9, pkg)
			}
		}
	}

	return text.Bytes()
}

func readBench(b *testing.B, text []byte, ignore func(string) bool) *profile {
	b.Helper()

	merged := newProfile(ignore)
	if err := merged.read(bytes.NewReader(text)); err != nil {
		b.Fatal(err)
	}

	return merged
}

func BenchmarkRead(b *testing.B) {
	for _, packages := range []int{1, 20} {
		b.Run(fmt.Sprintf("packages=%d", packages), func(b *testing.B) {
			text := benchProfile(packages)

			b.SetBytes(int64(len(text)))
			b.ReportAllocs()

			for b.Loop() {
				readBench(b, text, ignoreNothing)
			}
		})
	}
}

func BenchmarkResolve(b *testing.B) {
	merged := readBench(b, benchProfile(1), ignoreNothing)

	b.ReportAllocs()

	for b.Loop() {
		merged.resolve()
	}
}

func BenchmarkWrite(b *testing.B) {
	merged := readBench(b, benchProfile(1), ignoreNothing)

	b.ReportAllocs()

	for b.Loop() {
		merged.write(bufio.NewWriter(io.Discard))
	}
}

func BenchmarkIgnore(b *testing.B) {
	list, err := parseIgnoreList(bytes.NewReader([]byte("*_gen.go\nmocks/\nexample.com/*/internal/**\n!keep.go\n**/proto/**\n")))
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()

	for b.Loop() {
		list.match("example.com/organization/project/internal/package/file.go")
	}
}
