#!/usr/bin/env bash
# Cut a release: compute next SemVer from conventional commits, regenerate
# CHANGELOG.md, commit, and tag. Does NOT push — review, then run:
#   git push --follow-tags
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"

if ! command -v git-cliff >/dev/null 2>&1; then
  echo "git-cliff is not installed. See https://git-cliff.org/docs/installation" >&2
  exit 1
fi

if [[ -n "$(git status --porcelain)" ]]; then
  echo "Working tree is not clean. Commit or stash first." >&2
  exit 1
fi

branch=$(git rev-parse --abbrev-ref HEAD)
if [[ "$branch" != "master" ]]; then
  echo "Refusing to release from branch '$branch' (expected 'master')." >&2
  exit 1
fi

next=$(git cliff --bumped-version)
if [[ -z "$next" || "$next" == "null" ]]; then
  echo "git-cliff could not determine the next version (no conventional commits since last tag?)." >&2
  exit 1
fi

current=$(git describe --tags --abbrev=0 2>/dev/null || echo "<none>")
echo "Current tag:  $current"
echo "Next version: $next"
read -r -p "Proceed? [y/N] " reply
[[ "$reply" =~ ^[Yy]$ ]] || { echo "Aborted."; exit 1; }

git cliff --tag "$next" --output CHANGELOG.md

git add CHANGELOG.md
git commit -m "chore(release): $next"
git tag -a "$next" -m "$next"

cat <<EOM

Tag $next created locally.
Push with:
  git push --follow-tags

That push triggers .github/workflows/release.yml which creates the GitHub
Release (with notes from git-cliff) and attaches the deployable archives.
EOM
