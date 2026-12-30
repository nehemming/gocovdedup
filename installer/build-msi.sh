#!/bin/sh
# Makes the Windows installer: build-msi.sh PROGRAM ARCH VERSION SNAPSHOT
# GoReleaser runs this each time that it has built gocovdedup.exe.
set -eu

program=$1 arch=$2 version=$3 snapshot=$4
output=$(dirname "$(dirname "$program")")/gocovdedup-windows-amd64.msi

# wixl cannot make an installer for arm64, but Windows on arm64 runs this one.
[ "$arch" = amd64 ] || exit 0

if ! docker version >/dev/null 2>&1; then
	echo "no Windows installer, because this needs Docker" >&2
	# A release must have its installer. Any other build can do without.
	[ "$snapshot" = true ]
	exit
fi

# This is Alpine 3.23, whose wixl can change PATH. That of Ubuntu 24.04 is too old.
#
# "=-*" sets the variable for the computer, and takes the directory out again when gocovdedup is
# uninstalled. wixl 0.106 reads Permanent="no" the wrong way round, and leaves it there.
docker run --rm --volume "$(cd "$(dirname "$0")" && pwd):/installer:ro" --volume "$(dirname "$program"):/program:ro" \
	alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2 sh -ec '
	apk add --quiet msitools >&2
	wixl --arch x64 -D Version="$1" -D Program="/program/$2" -o /tmp/gocovdedup.msi /installer/gocovdedup.wxs >&2
	msibuild /tmp/gocovdedup.msi -q "$3" >&2
	cat /tmp/gocovdedup.msi' sh "$version" "$(basename "$program")" \
	"UPDATE \`Environment\` SET \`Name\` = '=-*PATH'" >"$output"
