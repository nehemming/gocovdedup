#!/usr/bin/env bash
# Fails unless every file of a release is genuine: verify-release.sh DIRECTORY OWNER/REPOSITORY TAG COMMIT
#
# The directory has the files as GitHub serves them. Each must match SHA256SUMS, and the Sigstore
# bundle must prove that the release workflow made it from that tag and commit. Nothing here names a
# project, so other repositories can copy it.
set -euo pipefail

cd "$1"
repository=$2 tag=$3 commit=$4

shopt -s nullglob
bundles=(*.sigstore.json)
if [[ ${#bundles[@]} != 1 ]]; then
	echo "::error::the release has ${#bundles[@]} Sigstore bundles, not one"
	exit 1
fi

shasum -a 256 --check --strict SHA256SUMS

# A file that SHA256SUMS does not list was not made by the build.
listed=$(awk '{print $2}' SHA256SUMS | LC_ALL=C sort)
found=$(printf '%s\n' * | grep -vxF -e SHA256SUMS -e "${bundles[0]}" | LC_ALL=C sort)
if [[ "$listed" != "$found" ]]; then
	diff <(echo "$listed") <(echo "$found") || true
	echo "::error::the files of the release are not the ones in SHA256SUMS"
	exit 1
fi

for file in SHA256SUMS $listed; do
	gh attestation verify "$file" --bundle "${bundles[0]}" --repo "$repository" \
		--signer-workflow "$repository/.github/workflows/release.yml" \
		--source-ref "refs/tags/$tag" --source-digest "$commit" --deny-self-hosted-runners >/dev/null
	echo "$file: made by the release workflow from $tag"
done
