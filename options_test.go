package main

import (
	"errors"
	"reflect"
	"testing"
)

func TestOptions(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		args []string
		want options
	}{
		{[]string{"-v"}, options{showVersion: true}},
		{[]string{"--version"}, options{showVersion: true}},
		{[]string{"-h"}, options{showHelp: true}},
		{[]string{"--help"}, options{showHelp: true}},
		{[]string{"-vh"}, options{showVersion: true, showHelp: true}},
		{[]string{"-o", "c", "a"}, options{output: "c", profiles: []string{"a"}}},
		{[]string{"-oc", "a"}, options{output: "c", profiles: []string{"a"}}},
		{[]string{"-o=c", "a"}, options{output: "=c", profiles: []string{"a"}}}, // as POSIX says
		{[]string{"-vo", "c", "a"}, options{showVersion: true, output: "c", profiles: []string{"a"}}},
		{[]string{"-voc", "a"}, options{showVersion: true, output: "c", profiles: []string{"a"}}},
		{[]string{"--output", "c", "--ignore", "p", "a"}, options{output: "c", ignoreFile: "p", profiles: []string{"a"}}},
		{[]string{"--output=c=d", "-ip", "a"}, options{output: "c=d", ignoreFile: "p", profiles: []string{"a"}}},
		{[]string{"a", "-o", "c", "b"}, options{output: "c", profiles: []string{"a", "b"}}},
		{[]string{"-o", "b", "-o", "c", "a"}, options{output: "c", profiles: []string{"a"}}},
		{[]string{"-o", "--", "a", "-i", "p"}, options{output: "--", ignoreFile: "p", profiles: []string{"a"}}},
		{[]string{"-i", "-o", "--", "-a", "--"}, options{ignoreFile: "-o", profiles: []string{"-a", "--"}}},
		{[]string{"a", "--", "--version"}, options{profiles: []string{"a", "--version"}}},
		{[]string{"-", "-o", "-"}, options{output: "-", profiles: []string{"-"}}},
	} {
		if got, err := parseArgs(test.args); err != nil || !reflect.DeepEqual(got, test.want) {
			t.Errorf("%q: got %+v, %v, want %+v", test.args, got, err, test.want)
		}
	}
}

func TestOptionErrors(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		args    []string
		want    error
		message string
	}{
		{nil, errNoProfiles, "no profiles given"},
		{[]string{"-o", "c"}, errNoProfiles, "no profiles given"},
		{[]string{"--"}, errNoProfiles, "no profiles given"},
		{[]string{"-x"}, errUnknownOption, "unknown option -x"},
		{[]string{"-vx"}, errUnknownOption, "unknown option -x"},
		{[]string{"-\u00e9"}, errUnknownOption, "unknown option -\u00e9"},
		{[]string{"--other=a"}, errUnknownOption, "unknown option --other"},
		{[]string{"--v"}, errUnknownOption, "unknown option --v"},
		{[]string{"--vers"}, errUnknownOption, "unknown option --vers"},
		{[]string{"-version"}, errOneDash, "-version needs two dashes: --version"},
		{[]string{"-help"}, errOneDash, "-help needs two dashes: --help"},
		{[]string{"-ignore", "p", "a"}, errOneDash, "-ignore needs two dashes: --ignore"},
		{[]string{"-output=c", "a"}, errOneDash, "-output needs two dashes: --output"},
		{[]string{"a", "-o"}, errNeedsFile, "-o needs a file"},
		{[]string{"a", "--ignore"}, errNeedsFile, "--ignore needs a file"},
		{[]string{"a", "--output="}, errNeedsFile, "--output needs a file"},
		{[]string{"--version=1"}, errNoValue, "--version does not have a value"},
	} {
		if _, err := parseArgs(test.args); !errors.Is(err, test.want) || err.Error() != test.message {
			t.Errorf("%q: got %v, want %s", test.args, err, test.message)
		}
	}
}
