#!/usr/bin/env bash
# Fails unless CodeQL has scanned a commit without a problem: require-code-scan.sh OWNER/REPOSITORY COMMIT
#
# GitHub starts the scans itself when a commit reaches main, so they are not part of any workflow here.
# This waits for them for up to WAIT seconds. No scan, or no answer from GitHub, counts as a failure.
set -euo pipefail

repository=$1 commit=$2
deadline=$((SECONDS + ${WAIT:-900}))

while true; do
	scans=$(gh api --paginate "repos/$repository/commits/$commit/check-runs?per_page=100" --jq \
		'.check_runs[] | select(.app.slug == "github-actions" and (.name | startswith("Analyze ("))) | "\(.name): \(.conclusion // "running")"')

	if grep -vE ': (success|running)$' <<<"${scans:-none: running}"; then
		echo "::error::CodeQL did not finish its scan of $commit"
		exit 1
	fi

	# These are the languages in this repository that matter. Others may be scanned too.
	if grep -qx 'Analyze (go): success' <<<"$scans" && grep -qx 'Analyze (actions): success' <<<"$scans" &&
		! grep -q ': running$' <<<"$scans"; then
		break
	fi

	if ((SECONDS >= deadline)); then
		echo "::error::CodeQL has not scanned $commit"
		exit 1
	fi

	sleep 15
done

alerts=$(gh api --paginate "repos/$repository/code-scanning/alerts?state=open&ref=refs/heads/main&per_page=100" --jq '.[] | "\(.rule.id): \(.html_url)"')

if [[ -n "$alerts" ]]; then
	echo "$alerts"
	echo "::error::CodeQL found problems that are still open"
	exit 1
fi

echo "CodeQL scanned $commit and found no problems"
