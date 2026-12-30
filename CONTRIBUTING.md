# Contributing

Bug reports and pull requests are welcome. For anything larger than a small fix, open an issue first so the approach can be agreed.

## Making a change

1. Create a branch.
2. Make the change, with tests. Bug fixes need a test that fails without the fix.
3. Run `make check`. `make test` is enough while you work, and `make` lists the other targets.
4. Open a pull request.

## Layout

| File | Purpose |
| --- | --- |
| `main.go` | The command line, and the documentation that [pkg.go.dev](https://pkg.go.dev/github.com/nehemming/gocovdedup) shows |
| `options.go` | Reads the options, in the way of POSIX and GNU: `-v` or `--version`, and never `-version` |
| `profile.go` | Reads, merges and writes profiles |
| `ignore.go` | Reads and matches the patterns in `.coverignore` |
| `testdata` | Real profiles, and a small module whose tests the tests run |
| `installer` | What a release needs to sign the macOS programs and make the Windows installer |

## Tests

Two tests compare gocovdedup with the tools that it has to agree with:

- `TestGoToolCover` measures the module in `testdata/project`, and checks that `go tool cover` reports the same coverage before and after merging.
- `TestIgnoreLikeGit` makes random patterns, and checks that `git check-ignore` gives the same answers.

`make cover` runs the tests and the finished program, and merges the coverage of both with gocovdedup itself. It fails below 100%.

`make bench` runs the benchmarks. If a change could make gocovdedup slower, compare them before and after it. A profile of a large module has millions of lines, and most are of blocks that were there before, so `BenchmarkRead` with 20 packages matters most.

## Rules

- **Never report more coverage than there is.** If two profiles do not agree on what the code is, keep what both say and warn, or stop.
- **No dependencies.** `make deps-check` fails if there is one. People add this tool to their own modules, and its dependencies would become theirs.
- An option has to be in the help, in the documentation in `main.go` and in `README.md`. A test checks that.
- A change in behavior needs a line in `CHANGELOG.md`.
- Commit messages and pull request titles follow [Conventional Commits](https://www.conventionalcommits.org).
- The golangci-lint version is set in both `Makefile` and `.github/workflows/ci.yml`, and the oldest version of Go in both `go.mod` and `ci.yml`. Change them together.

## What GitHub does

| When | What happens |
| --- | --- |
| A pull request is opened or changed | Every check runs. Nothing is published |
| A change reaches `main` | The same. This does not make a release |
| A version tag, such as `v1.2.3`, is pushed | The checks run again, and then the version is built and published |
| Every Monday | The checks run, to find new vulnerabilities in Go |
| Every week | CodeQL scans `main` again, and Dependabot looks for updates |

The tests run on Linux and Windows, each on AMD64 and Arm, with the oldest supported version of Go and the latest. GitHub also builds a snapshot, and installs, uses and removes its packages for Windows, Ubuntu and Debian on both kinds of processor. No workflow uses a Mac, because GitHub has too few, so before a release, run `make check` on a Mac.

## Releasing

1. In `CHANGELOG.md`, change the heading `Unreleased` to the version. Merge that.
2. Wait until every check of that commit on `main` has passed, CodeQL included. GitHub refuses the tag until then. Tag the commit with the version, and push the tag:

   ```bash
   git switch main && git pull
   ```

   ```bash
   git tag -s v1.2.3 -m v1.2.3
   ```

   ```bash
   git push origin v1.2.3
   ```

The release workflow does the rest, and stops at the first problem:

1. It runs every check. It also makes sure that CodeQL has scanned this exact commit without a problem, and that nothing CodeQL found is still open.
2. It makes sure that the tag is a version, and that its commit is on `main`.
3. On Linux, it builds every program and installer with [GoReleaser](https://goreleaser.com), signs the macOS programs and has Apple check them, calculates the SHA-256 checksum of each file, and uploads them as a draft with `SHA256SUMS`.
4. It signs every file, and `SHA256SUMS`, with [Sigstore](https://www.sigstore.dev), and adds the signature to the draft as `gocovdedup.sigstore.json`. This needs no key or secret: GitHub vouches for the workflow, the tag and the commit. The signature is recorded in a public log.
5. It downloads the draft again, and `.github/verify-release.sh` checks every file in it. If they all pass, it publishes the draft.
6. It copies the new cask to [homebrew-tap](https://github.com/nehemming/homebrew-tap), unless this is a pre-release.

A version such as `v1.2.3-rc.1` is published as a pre-release. If the workflow fails before step 5, nothing is published: delete the draft if there is one, and run the workflow again. If the fix needs a new commit, use a new version. Never move a tag.

`make snapshot` builds all of a release in `dist`, on Linux or on a Mac with Apple silicon, without publishing. It needs Docker for the Windows installer. `make test-deb` then tests the Debian package.

| File in `installer` | What it is for |
| --- | --- |
| `tools.sh` | Downloads `rcodesign`, which signs programs for macOS on any computer, and checks it against a checksum. To update it, change its version and its checksums |
| `sign-macos.sh` | Signs the macOS programs. For a release, it uses our certificate from Apple, and waits until Apple has checked each program for malware, which Apple calls notarizing. If Apple refuses one, the release stops, and the log says why |
| `build-msi.sh`, `gocovdedup.wxs` | Make the Windows installer, with Docker |

### Setting up the repository

Do this once, in the repository's settings on GitHub, before the first release:

- **A ruleset for the `main` branch:** require a pull request with all conversations resolved, a linear history, signed commits, and the status check `All checks passed` from GitHub Actions. Block force pushes and deletion. Let nobody bypass it, administrators included.
- **A ruleset for tags that match `v*`:** restrict creation, updates and deletion, and let only repository admins bypass it. Whoever can push such a tag can publish a release.
- **A second ruleset for tags that match `v*`:** require the status checks `All checks passed`, `Analyze (go)` and `Analyze (actions)` from GitHub Actions, and signed commits. Let nobody bypass it, administrators included. GitHub then refuses the tag of a commit that is not clean, before any release starts.
- **Actions:** allow only those of GitHub, `golangci/golangci-lint-action` and `codecov/codecov-action`, and require a full commit SHA for each. Give workflows read access by default, and do not let them approve pull requests. Require approval to run the workflows of all outside contributors.
- **Releases:** turn on immutable releases, so that nobody can change a published program.
- **Homebrew:** make an environment named `homebrew-tap`, and let only tags that match `v*` use it. The workflow needs a key that can write to the repository `homebrew-tap` and nothing else. Add the public half there as a deploy key with write access, and store the private half in the environment as the secret `HOMEBREW_TAP_KEY`.
- **Apple:** store these secrets in the environment `homebrew-tap` as well, and not in the repository, where a workflow on any branch could read them:
  - `APPLE_CERTIFICATE_P12`: a certificate of the type **Developer ID Application**, exported with its private key as a `.p12` file, and encoded with `base64`. Apple refuses programs signed with any other type.
  - `APPLE_CERTIFICATE_PASSWORD`: the password of that file.
  - `APPLE_API_KEY`: the text of the `.p8` file of a team key from App Store Connect, with the role Developer. An individual key does not work.
  - `APPLE_API_KEY_ID` and `APPLE_API_ISSUER_ID`: the IDs that App Store Connect shows for that key.
- **Code coverage:** add the repository on [codecov.io](https://codecov.io), and store its token as the Actions secret `CODECOV_TOKEN`. Without it, `make cover` fails on `main`.
- **Pull requests:** allow only squash merging, with the title and description of the pull request as the commit message.
- **Security:** turn on private vulnerability reporting, which `SECURITY.md` links to, secret scanning, push protection, code scanning with CodeQL's extended queries, and Dependabot's alerts and security updates.

## Security problems

Do not open a public issue. See [SECURITY.md](SECURITY.md).
