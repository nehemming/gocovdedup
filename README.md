# gocovdedup

[![Build](https://github.com/nehemming/gocovdedup/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/nehemming/gocovdedup/actions/workflows/ci.yml) [![Go Reference](https://pkg.go.dev/badge/github.com/nehemming/gocovdedup.svg)](https://pkg.go.dev/github.com/nehemming/gocovdedup) [![codecov](https://codecov.io/gh/nehemming/gocovdedup/branch/main/graph/badge.svg)](https://codecov.io/gh/nehemming/gocovdedup) [![License](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

**Merge Go coverage profiles into one, with each block of code in it only once.**

- **Correct:** the total is the same as that of Go's own tools.
- **Simple:** one small program for macOS, Linux and Windows, with no dependencies.
- **Selective:** leave out generated code, mocks and anything else with a `.coverignore` file.

## Why you might want this

`go test -coverpkg=./... ./...` measures how much of your module *all* the tests cover, and not only how much each package covers of itself. To do that, it writes every block of code once for each package that it tests. In a module with 50 packages, the profile is up to 50 times as long as it needs to be. Many of its lines end in `0`, for not covered, even for code that another package's tests do cover:

```text
example.com/app/store.go:12.30,14.2 1 0
example.com/app/store.go:12.30,14.2 1 1
```

`go tool cover` puts those together, but a tool that reads the lines one by one can show the wrong coverage.

You have the same problem if you have several profiles, such as one from the unit tests and one from the integration tests, and need one figure for both.

gocovdedup turns all of that into one ordinary profile:

```text
example.com/app/store.go:12.30,14.2 1 1
```

## Install

**macOS**, with [Homebrew](https://brew.sh):

```bash
brew install --cask nehemming/tap/gocovdedup
```

**Ubuntu and Debian:** download the `.deb` file for your computer from the [releases page](https://github.com/nehemming/gocovdedup/releases). Most computers need `gocovdedup-linux-amd64.deb`. Then install it:

```text
sudo apt install ./gocovdedup-linux-amd64.deb
```

**Windows:** download `gocovdedup-windows-amd64.msi` from the [releases page](https://github.com/nehemming/gocovdedup/releases), and open it. Then open a new terminal. Windows warns you, because the installer does not have a publisher's signature. You can [check it](#check-a-download) first.

**With Go** 1.26 or later, on any system:

```bash
go install github.com/nehemming/gocovdedup@latest
```

Or add it to your module, so that everybody who works on it, and its CI, has the same version. Then run it with `go tool gocovdedup`:

```bash
go get -tool github.com/nehemming/gocovdedup@latest
```

The releases page also has the program by itself for each system, if you would rather put it in place yourself.

## Use

Measure the coverage of the whole module:

```bash
go test -coverpkg=./... -coverprofile=all.out ./...
```

Then merge the result:

```bash
gocovdedup -o coverage.txt all.out
```

That is an ordinary profile, so Go's tools can read it:

```bash
go tool cover -func=coverage.txt
```

You can merge several profiles:

```bash
gocovdedup -o coverage.txt unit.out integration.out
```

Or read them from standard input. They can simply be joined together:

```bash
cat *.out | gocovdedup - > coverage.txt
```

To include what a finished program ran, build it with `go build -cover`, and run it with `GOCOVERDIR` set to a directory. Then turn what it wrote there into a profile, and merge that too:

```bash
go tool covdata textfmt -i=DIRECTORY -o=program.out
```

On Windows, use `-o` and not `>`. Some versions of PowerShell change the encoding of what they write to a file, and Go's tools cannot read that.

### Options

```text
gocovdedup merges Go coverage profiles into one, in which each block of code appears once.

Usage:

  gocovdedup [--ignore FILE] [--output FILE] PROFILE...

Each PROFILE is a file that "go test -coverprofile" wrote, or - for standard input.

Options:

  -i, --ignore FILE  leave out the source files that match the patterns in FILE
                     (default .coverignore, if there is one)
  -o, --output FILE  write the result to FILE instead of standard output
  -v, --version      show the version, commit and checksum of this program
  -h, --help         show this help

Examples:

  gocovdedup -o coverage.txt unit.out integration.out
  cat *.out | gocovdedup - > coverage.txt

More: https://github.com/nehemming/gocovdedup
```

Options follow the usual convention. One dash is for letters, which can be together, and two dashes are for a word. A file can follow directly, as in `-oFILE` and `--output=FILE`. After `--`, everything is a profile, even if it starts with a dash.

Every profile is read before anything is written. If there is a problem with one, there is no result, and `-o` leaves the file as it was. That also makes it safe to use one of the profiles as the output.

The exit status is `0` if the result was written, `1` if something failed, and `2` if the arguments are wrong.

## Ignore files

Put a file named `.coverignore` in the directory where you run gocovdedup, or name another file with `--ignore`. Each line is a pattern, much like in `.gitignore`:

```text
# Generated code, in any directory
*_gen.go
*.pb.go

# Everything in any directory named mocks
mocks/

# Everything in one directory
example.com/app/internal/testing/

# But do count this one
!clock_gen.go
```

A pattern is matched with the name of a source file **as the profile has it**. That starts with the import path of the package, such as `example.com/app/store.go`, and not with a directory on your disk.

| Pattern | Matches |
| --- | --- |
| `name.go` | A file with that name, in any directory |
| `mocks/` | Everything in any directory named `mocks`, and below it |
| `example.com/app/*.go` | Files in that directory, but not in those below it. With a `/` before its end, a pattern has to match from the start |
| `**/internal/*.go` | Files in any directory named `internal`. `**` stands for any number of directories |
| `example.com/app/**` | Everything below that directory |
| `*`, `?`, `[a-z]`, `[!a-z]` | Any characters, one character, one of a set, or one that is not in the set. None of them matches a `/` |
| `!pattern` | Keeps a file that an earlier pattern matches |
| `# text` | Nothing. It is a comment. Write `\#` or `\!` for a name that starts with that character |

The last pattern that matches a file decides. There are two differences from `.gitignore`:

- Only a pattern that ends with `/` matches a directory. `mocks` is only for a *file* with that name.
- `!` can bring back a file from a directory that is ignored.

## How it merges

| What the profiles have | What the result has |
| --- | --- |
| The same block more than once | That block once. Its counts are added. In the mode `set`, it is covered if any profile covers it |
| Blocks that only touch | Both of them, because one can run without the other |
| Different modes | The mode that says least: `set` before `count`, and `count` before `atomic`. So you can merge a profile from `go test -race`, which is `atomic`, with an ordinary one |
| The same code, divided into larger blocks by one version of Go and smaller ones by another | The smaller blocks, each with the count of the larger one added. This needs the number of statements to be the same |
| Blocks that overlap in any other way | All of them, and a warning, because the profiles are probably not of the same source code |
| The same block with a different number of statements | Nothing. It stops with an error, because the profiles are not of the same source code |

Files and blocks are sorted, so the same profiles always give the same result.

## Check a download

GitHub builds each release from its version tag, and signs every file with [Sigstore](https://www.sigstore.dev), a free public service, to record which commit and workflow made it. The macOS programs are also signed with a certificate from Apple, and checked by Apple.

To make sure that a download is genuine, use the [GitHub CLI](https://cli.github.com), with the version that you downloaded:

```bash
gh attestation verify gocovdedup-linux-amd64.deb --repo nehemming/gocovdedup --signer-workflow nehemming/gocovdedup/.github/workflows/release.yml --source-ref refs/tags/v1.2.3
```

`gocovdedup --version` shows the version, the commit and the SHA-256 checksum of a program that you already have. Compare the checksum with `SHA256SUMS` in the release, which lists the programs themselves, and not only the installers. This finds a damaged copy, but only the check above proves where a program came from.

Or use [Cosign](https://docs.sigstore.dev/cosign/system_config/installation/), which needs no GitHub account. Download `gocovdedup.sigstore.json` from the release as well:

```bash
cosign verify-blob-attestation --bundle gocovdedup.sigstore.json --type slsaprovenance1 --certificate-oidc-issuer https://token.actions.githubusercontent.com --certificate-identity https://github.com/nehemming/gocovdedup/.github/workflows/release.yml@refs/tags/v1.2.3 gocovdedup-linux-amd64.deb
```

## More

- [Changes in each version](CHANGELOG.md)
- [How to contribute, and how a release is made](CONTRIBUTING.md)
- [How to report a security problem](SECURITY.md)

## License

[MIT](LICENSE)
