#!/bin/sh
# Downloads what builds a release into a new directory: tools.sh DIRECTORY
# That is rcodesign, which signs programs for macOS on any computer.
set -eu

rcodesign=0.29.0

case $(uname -s)-$(uname -m) in
Linux-x86_64)
	sign_host=x86_64-unknown-linux-musl sign_sum=dbe85cedd8ee4217b64e9a0e4c2aef92ab8bcaaa41f20bde99781ff02e600002 ;;
Linux-aarch64)
	sign_host=aarch64-unknown-linux-musl sign_sum=4af92c87ddf52f5f2d1258a3b4e56c7dcb8f1b2468df744976c5f139e031961f ;;
Darwin-arm64)
	sign_host=macos-universal sign_sum=d98372d5524226ccf9dc0eda03d4e4f5826182dabb2fc3f2bd303ed9113a748d ;;
*)
	echo "a release can be built only on Linux, or on a Mac with Apple silicon" >&2
	exit 1 ;;
esac

# The directory gets its name last, so that one with that name is always complete.
mkdir -p "$(dirname "$1")"
work=$(mktemp -d "$1.XXXXXX")

# get URL CHECKSUM NAME
get() {
	curl --silent --show-error --fail --location --output "$work/$3.archive" "$1"
	echo "$2  $work/$3.archive" | shasum -a 256 -c - >/dev/null
	mkdir "$work/$3"
	tar -xf "$work/$3.archive" -C "$work/$3" --strip-components=1
}

get "https://github.com/indygreg/apple-platform-rs/releases/download/apple-codesign/$rcodesign/apple-codesign-$rcodesign-$sign_host.tar.gz" "$sign_sum" rcodesign

mv "$work" "$1"
