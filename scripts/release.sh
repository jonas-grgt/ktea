#!/usr/bin/env bash
# Tags the current main with the version you type and pushes the tag, which
# starts the release workflow. Only the number is asked for: the "v" is added.
set -euo pipefail

# --show-toplevel prints the root folder of the repo, so the script works from any subfolder
cd "$(git rev-parse --show-toplevel)"

fail() { echo "error: $*" >&2; exit 1; }

[ "$(git branch --show-current)" = "main" ] || fail "releases are cut from main"
[ -z "$(git status --porcelain)" ] || fail "the working tree has uncommitted changes"

git fetch --quiet origin main --tags
[ "$(git rev-parse HEAD)" = "$(git rev-parse origin/main)" ] || fail "main differs from origin/main, pull or push first"

echo "Last releases:"
git tag --list 'v[0-9]*' --sort=-version:refname | head -3 | sed 's/^/  /'
echo

read -r -p "New version number (e.g. 1.2.2): " version
version="${version#v}"

[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail "'$version' is not of the form MAJOR.MINOR.PATCH"
tag="v$version"
git rev-parse --quiet --verify "refs/tags/$tag" >/dev/null && fail "$tag already exists"

echo
echo "Will tag $(git rev-parse --short HEAD) ($(git log -1 --format=%s)) as $tag and push it."
read -r -p "Continue? [y/N] " answer
[[ "$answer" =~ ^[yY]$ ]] || fail "aborted"

git tag -a "$tag" -m "$tag"
git push origin "$tag"

echo
echo "Pushed $tag, the release workflow is running:"
echo "  https://github.com/jonas-grgt/ktea/actions"
