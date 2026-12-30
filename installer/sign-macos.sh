#!/bin/sh
# Signs a program for macOS: sign-macos.sh PROGRAM IS_SNAPSHOT
#
# A release is signed with our certificate from Apple, and then checked by Apple, because macOS blocks
# a downloaded program without that. A snapshot gets a signature without an identity, which needs no
# Apple account.
set -eu

program=$1 snapshot=$2

if [ "$snapshot" = false ]; then
	: "${APPLE_CERTIFICATE_P12:?is needed to sign a release}"
	: "${APPLE_CERTIFICATE_PASSWORD:?is needed to sign a release}"
	: "${APPLE_API_ISSUER_ID:?is needed for Apple to check a release}"
	: "${APPLE_API_KEY_ID:?is needed for Apple to check a release}"
	: "${APPLE_API_KEY:?is needed for Apple to check a release}"

	# rcodesign reads these from files. Only this user can read them, and they do not stay.
	umask 077
	work=$(mktemp -d)
	trap 'rm -rf "$work"' EXIT
	trap 'exit 1' HUP INT TERM
	printf '%s' "$APPLE_CERTIFICATE_P12" | base64 -d >"$work/certificate.p12"
	printf '%s' "$APPLE_CERTIFICATE_PASSWORD" >"$work/password"
	printf '%s\n' "$APPLE_API_KEY" >"$work/key.p8"
	"$TOOLS/rcodesign/rcodesign" encode-app-store-connect-api-key --output-path "$work/key.json" \
		"$APPLE_API_ISSUER_ID" "$APPLE_API_KEY_ID" "$work/key.p8"

	# This turns on the hardened runtime, and refuses any certificate but a Developer ID from Apple.
	"$TOOLS/rcodesign/rcodesign" sign --for-notarization --binary-identifier gocovdedup \
		--p12-file "$work/certificate.p12" --p12-password-file "$work/password" "$program"

	# Apple takes a zip file, and remembers the program in it. The program itself does not change.
	zip -q -j "$work/gocovdedup.zip" "$program"
	"$TOOLS/rcodesign/rcodesign" notary-submit --api-key-file "$work/key.json" \
		--wait --max-wait-seconds 1800 "$work/gocovdedup.zip"
else
	"$TOOLS/rcodesign/rcodesign" sign --code-signature-flags runtime --binary-identifier gocovdedup "$program"
fi
