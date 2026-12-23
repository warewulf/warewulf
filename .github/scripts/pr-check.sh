#!/bin/bash
# Pull request checks, run by .github/workflows/pull-request.yml.
#
# Usage: pr-check.sh {dco|changelog|docs|tests|contributors} <base> <head>
#
# Environment:
#   PR_LABELS       comma-separated labels on the pull request
#   PR_AUTHOR       GitHub login of the pull request's author (contributors)
#   PR_AUTHOR_TYPE  "Bot" skips the contributors check
#
# Run locally against any range, e.g.:
#   PR_AUTHOR=octocat .github/scripts/pr-check.sh contributors origin/main HEAD

set -euo pipefail

usage="usage: $0 {dco|changelog|docs|tests|contributors} <base> <head>"
check=${1:?$usage}
base=${2:?$usage}
head=${3:?$usage}
labels=",${PR_LABELS:-}," # this makes it possible to look for ,label,
mergebase=$(git merge-base "$base" "$head")
changed=$(git diff --name-only "$mergebase" "$head")

summary() {
    if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
        echo "$*" >>"$GITHUB_STEP_SUMMARY"
    fi
}
error() { echo "::error::$*"; summary "- :x: $*"; }
warning() { echo "::warning::$*"; summary "- :warning: $*"; }
notice() { echo "::notice::$*"; summary "- $*"; }

skip_if_labeled() {
    local label
    for label in "$@"; do
        if [[ $labels == *",$label,"* ]]; then
            notice "$check: skipped (labeled \`$label\`)"
            exit 0
        fi
    done
}

check_dco() {
    local commit short subject name email signoffs line matched failed=0
    for commit in $(git rev-list --no-merges --reverse "$base..$head"); do
        short=$(git rev-parse --short "$commit")
        subject=$(git log -1 --format=%s "$commit")
        name=$(git log -1 --format=%an "$commit")
        email=$(git log -1 --format=%ae "$commit")
        signoffs=$(git log -1 --format=%B "$commit" |
            sed -n 's/^signed-off-by:[[:space:]]*//Ip')
        if [ -z "$signoffs" ]; then
            error "$short \"$subject\" has no Signed-off-by"
            failed=1
            continue
        fi
        matched=0
        while IFS= read -r line; do
            line=${line,,}
            if [[ $line == *"<${email,,}>"* || $line == "${name,,} <"* ]]; then
                matched=1
            fi
        done <<<"$signoffs"
        if [ "$matched" = 0 ]; then
            warning "$short \"$subject\" is signed off, but not by its author ($name <$email>)"
        fi
    done
    if [ "$failed" = 1 ]; then
        printf '\n%s\n%s\n\n    %s\n    %s\n\n%s\n' \
            "Every commit must be signed off to certify the Developer Certificate of" \
            "Origin (DCO.txt). To sign off every commit in this pull request, run:" \
            "git rebase --signoff $mergebase" \
            "git push --force-with-lease" \
            "Use \`git commit --signoff\` (or \`-s\`) for future commits." |
            tee -a "${GITHUB_STEP_SUMMARY:-/dev/null}"
        exit 1
    fi
    notice "dco: all commits are signed off"
}

check_changelog() {
    skip_if_labeled refactor testing build project typo nochangelog
    local sections fragments path failed=0
    sections=$("$(git rev-parse --show-toplevel)/scripts/changelog.sh" sections | paste -sd'|')
    if grep -qx CHANGELOG.md <<<"$changed"; then
        error "CHANGELOG.md is changed. Record the change as a fragment in changelog.d/ instead (see changelog.d/README.md). CHANGELOG.md changes only when a release is made, in a pull request labeled \`nochangelog\`."
        failed=1
    fi
    fragments=$(git diff --name-only --no-renames --diff-filter=AM "$mergebase" "$head" -- changelog.d/ |
        grep -vx changelog.d/README.md || true)
    if [ -z "$fragments" ]; then
        error "No changelog fragment is added. Add a file changelog.d/<section>-<name>.md (see changelog.d/README.md), or label the pull request \`nochangelog\` if it needs none."
        exit 1
    fi
    while IFS= read -r path; do
        if ! [[ $path =~ ^changelog\.d/($sections)-[^/]+\.md$ ]]; then
            error "$path is not named changelog.d/<section>-<name>.md, where <section> is one of: ${sections//|/, }"
            failed=1
        elif [ "$(git show "$head:$path" | sed -n 1p | cut -c1-2)" != "- " ]; then
            error "$path must start with a list item (\"- \")"
            failed=1
        fi
    done <<<"$fragments"
    if [ "$failed" = 1 ]; then
        exit 1
    fi
    notice "changelog: $(wc -l <<<"$fragments") fragment(s) added or updated in changelog.d/"
}

# code_changes <dir regex>: non-test files changed under the given directories
code_changes() {
    grep -E "^($1)/" <<<"$changed" | grep -vE '(_test\.go$|(^|/)testdata/)' || true
}

check_docs() {
    skip_if_labeled refactor testing build project typo nodocs
    if [ -z "$(code_changes 'cmd|internal|overlays|etc|dracut|lib|include')" ]; then
        notice "docs: no code changes"
        exit 0
    fi
    if ! grep -q '^userdocs/' <<<"$changed"; then
        error "userdocs/ is not updated. Document changed behavior in the user guide, or label the pull request \`nodocs\` if it needs none."
        exit 1
    fi
    notice "docs: userdocs/ is updated"
}

check_tests() {
    skip_if_labeled refactor build project typo notests
    if [ -z "$(code_changes 'cmd|internal|overlays')" ]; then
        notice "tests: no code changes"
        exit 0
    fi
    if ! grep -qE '(_test\.go$|(^|/)testdata/|^scripts/integration-test\.sh$)' <<<"$changed"; then
        error "No tests are added or updated. Cover the change with tests, or label the pull request \`notests\` if it needs none."
        exit 1
    fi
    notice "tests: tests are updated"
}

check_contributors() {
    if [ "${PR_AUTHOR_TYPE:-}" = Bot ]; then
        notice "contributors: skipped (bot)"
        exit 0
    fi
    local login=${PR_AUTHOR:?PR_AUTHOR is required} contributors email
    contributors=$(git show "$head:CONTRIBUTORS.md")
    if grep -qiE "(@|github\.com/)${login}([^A-Za-z0-9.-]|$)" <<<"$contributors"; then
        notice "contributors: @$login is listed in CONTRIBUTORS.md"
        exit 0
    fi
    while IFS= read -r email; do
        if [ -n "$email" ] && grep -qiF "<$email>" <<<"$contributors"; then
            notice "contributors: <$email> is listed in CONTRIBUTORS.md"
            exit 0
        fi
    done < <(git log --no-merges --format=%ae "$base..$head" | sort -u)
    error "@$login is not listed in CONTRIBUTORS.md. Add a line such as: - $(git log -1 --no-merges --format='%an <%ae>' "$base..$head") [@$login](https://github.com/$login)"
    exit 1
}

case "$check" in
dco | changelog | docs | tests | contributors) "check_$check" ;;
*)
    echo "$usage" >&2
    exit 2
    ;;
esac
