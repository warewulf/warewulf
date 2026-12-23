#!/bin/bash
# Build CHANGELOG.md sections from the fragments in changelog.d/.
#
# Usage:
#   scripts/changelog.sh preview
#       Print the unreleased changes, as they would appear in CHANGELOG.md.
#   scripts/changelog.sh release VERSION [DATE]
#       Add a "## VERSION, DATE" section (DATE defaults to today) to
#       CHANGELOG.md, above the latest release, and git rm the fragments.
#       Nothing is committed: review the result, then commit it.
#   scripts/changelog.sh sections
#       Print the known sections, one per line.
#
# See changelog.d/README.md for the fragment format and RELEASE.md for the
# release procedure.

set -euo pipefail

# Fragment filename prefix and CHANGELOG.md heading, in changelog order.
SECTIONS=(
    "added Added"
    "changed Changed"
    "removed Removed"
    "fixed Fixed"
    "security Security"
    "dependencies Dependencies"
)

usage="usage: $0 {preview|release VERSION [DATE]|sections}"
top=$(git rev-parse --show-toplevel)
dir=$top/changelog.d
changelog=$top/CHANGELOG.md

die() {
    echo "$(basename "$0"): $*" >&2
    exit 1
}

section_names() {
    local s
    for s in "${SECTIONS[@]}"; do
        echo "${s%% *}"
    done
}

# fragments SECTION: the section's fragments, sorted by filename
fragments() {
    local f
    for f in "$dir/$1"-*.md; do
        [ -f "$f" ] && echo "$f"
    done | sort -V
}

# validate: every file in changelog.d/ is README.md or a fragment of a known
# section that starts with a list item
validate() {
    local names path name failed=0
    names=$(section_names | paste -sd'|')
    while IFS= read -r path; do
        name=${path#"$dir"/}
        if [ "$name" = README.md ]; then
            continue
        elif [ -d "$path" ] || ! [[ $name =~ ^($names)-.+\.md$ ]]; then
            echo "changelog.d/$name is not named changelog.d/<section>-<name>.md, where <section> is one of: ${names//|/, }" >&2
            failed=1
        elif [ "$(sed -n 1p "$path" | cut -c1-2)" != "- " ]; then
            echo "changelog.d/$name must start with a list item (\"- \")" >&2
            failed=1
        fi
    done < <(find "$dir" -mindepth 1 -maxdepth 1 | sort)
    [ "$failed" = 0 ] || exit 1
}

# build: the section headings and entries, without a version heading
build() {
    local s name files f first=1
    for s in "${SECTIONS[@]}"; do
        name=${s%% *}
        mapfile -t files < <(fragments "$name")
        [ "${#files[@]}" -gt 0 ] || continue
        [ "$first" = 1 ] || echo
        first=0
        printf '### %s\n\n' "${s#* }"
        for f in "${files[@]}"; do
            # Drop trailing blank lines, so entries are not separated.
            awk 'NF { for (; n > 0; n--) print ""; print; next } { n++ }' "$f"
        done
    done
}

preview() {
    local body
    validate
    body=$(build)
    if [ -z "$body" ]; then
        echo "No fragments in changelog.d/." >&2
        return
    fi
    printf '## Unreleased\n\n%s\n' "$body"
}

release() {
    local version=${1:?$usage} date=${2:-$(date +%Y-%m-%d)} body tmp
    [[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+[0-9a-z.]*$ ]] ||
        die "VERSION must look like v4.8.0 or v4.8.0rc1, not $version"
    [[ $date =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ]] ||
        die "DATE must look like 2026-12-22, not $date"
    if grep -q "^## ${version//./\\.}," "$changelog"; then
        die "CHANGELOG.md already has a $version section"
    fi
    if [ -n "$(git -C "$top" status --porcelain -- changelog.d CHANGELOG.md)" ]; then
        die "changelog.d/ or CHANGELOG.md has uncommitted changes; commit or stash them first"
    fi
    validate
    body=$(build)
    [ -n "$body" ] || die "no fragments in changelog.d/"

    # Insert the section before the first release heading. ENVIRON, unlike
    # awk -v, leaves backslashes in the entries alone.
    tmp=$(mktemp)
    HEADING="## $version, $date" BODY="$body" awk '
        !done && /^## / { print ENVIRON["HEADING"] "\n\n" ENVIRON["BODY"] "\n"; done = 1 }
        { print }
        END { if (!done) print "\n" ENVIRON["HEADING"] "\n\n" ENVIRON["BODY"] }
    ' "$changelog" >"$tmp"
    cat "$tmp" >"$changelog"
    rm -f "$tmp"

    local s files=()
    for s in $(section_names); do
        mapfile -t -O "${#files[@]}" files < <(fragments "$s")
    done
    git -C "$top" rm -q -- "${files[@]}"
    git -C "$top" add CHANGELOG.md
    echo "Added the $version section to CHANGELOG.md and removed ${#files[@]} fragments." >&2
    echo "Review and edit it (git diff --cached), then commit." >&2
}

case "${1:-}" in
preview) preview ;;
release)
    shift
    release "$@"
    ;;
sections) section_names ;;
*)
    echo "$usage" >&2
    exit 2
    ;;
esac
