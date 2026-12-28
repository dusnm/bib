#!/usr/bin/env bash
# aur-push.sh pushes the history of packaging/arch to the AUR's master, as
# signed commits with PKGBUILD and .SRCINFO at the root.
#
# git subtree push would do this too, but with signing its split is not
# reproducible: every run makes new signatures, so new hashes, and the AUR
# refuses the push as not a fast-forward. Instead, the commits already on the
# AUR are kept, checked against ours, and only the newer ones are added.
#
# Usage: packaging/aur-push.sh [remote]   (default: aur)
set -euo pipefail

remote=${1:-aur}
prefix=packaging/arch

cd "$(git rev-parse --show-toplevel)"

# Our commits that changed the package, oldest first.
mapfile -t ours < <(git rev-list --reverse --first-parent HEAD -- "$prefix")
if [ ${#ours[@]} -eq 0 ]; then
	echo "aur-push: no commits touch $prefix" >&2
	exit 1
fi

# The AUR's commits, oldest first; none for a new package.
theirs=()
parent=()
if git ls-remote --exit-code "$remote" refs/heads/master >/dev/null; then
	git fetch --quiet "$remote" master
	tip=$(git rev-parse FETCH_HEAD)
	mapfile -t theirs < <(git rev-list --reverse "$tip")
	parent=(-p "$tip")
fi

if [ ${#theirs[@]} -gt ${#ours[@]} ]; then
	echo "aur-push: the AUR has more commits than $prefix; was it changed elsewhere?" >&2
	exit 1
fi

for i in "${!theirs[@]}"; do
	if [ "$(git rev-parse "${ours[$i]}:$prefix")" != "$(git rev-parse "${theirs[$i]}^{tree}")" ]; then
		echo "aur-push: AUR commit ${theirs[$i]:0:7} does not match ${ours[$i]:0:7}; the histories have diverged" >&2
		exit 1
	fi
done

if [ ${#theirs[@]} -eq ${#ours[@]} ]; then
	echo "aur-push: the AUR is up to date"
	exit 0
fi

for c in "${ours[@]:${#theirs[@]}}"; do
	new=$(
		GIT_AUTHOR_NAME=$(git log -1 --format=%an "$c") \
		GIT_AUTHOR_EMAIL=$(git log -1 --format=%ae "$c") \
		GIT_AUTHOR_DATE=$(git log -1 --format=%aD "$c") \
		git log -1 --format=%B "$c" | git commit-tree -S "$c:$prefix" "${parent[@]}"
	)
	echo "aur-push: $(git log -1 --format='%h %s' "$new")"
	parent=(-p "$new")
done

git push "$remote" "$new:refs/heads/master"
