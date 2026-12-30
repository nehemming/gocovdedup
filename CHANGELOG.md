# Changelog

Each change is recorded under the version it is released in, when the change is made.

## Unreleased

**The coverage it reports can go down**, because earlier versions reported too much. See the first fix.

Fixed:

- Blocks that only touch are no longer joined. With Go 1.26 or earlier, that made code count as covered when only the code before it had run.
- Profiles can be joined together on standard input, such as with `cat *.out | gocovdedup -`. Before, that failed.
- Counts of the modes `count` and `atomic` are added. Before, the result had only the largest.
- Profiles with different modes give a valid result. Before, the counts did not match the mode.
- Profiles of the same code from different versions of Go are merged correctly.
- In `.coverignore`, `!` keeps a file. Before, it ignored the file. A pattern that ends with `/` matches a directory, and one that is not valid is an error. Before, both did nothing.
- If the result cannot be written, the exit status is `1`. Before, it was `0`.
- A result without any blocks still has its mode, so that other tools can read it.

Added:

- `-o` or `--output`, which can also replace one of the profiles.
- `-i` or `--ignore`, and `-h` or `--help`.
- `-v` or `--version`, which shows the version, commit and checksum of the program.
- A warning if profiles are of different source code.
- Installers: a Homebrew cask, a package for Ubuntu and Debian, and an MSI for Windows.
- Each release is signed with Sigstore, and its macOS programs with a certificate from Apple.

Changed:

- An empty profile is an error, because it usually means that the tests did not finish.
- The exit status for wrong arguments is `2`. It was `99`.
- There are no dependencies any more, and it needs less memory: about 10 MB instead of 134 MB for a profile of 95 MB.
- It needs Go 1.26 or later to build.

## v0.0.2

- Leave out files with `.coverignore`.

## v0.0.1

- First version.
