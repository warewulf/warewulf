#!/bin/bash
# Check and report the licenses of Warewulf's Go dependencies.
#
# Usage: scripts/licenses.sh check|report|save <dir>
#
#   check   Fail if a dependency's license is not in LICENSES_ALLOWED, and
#           warn about allowed licenses that no dependency uses (the RPM's
#           License: tag is built from LICENSES_ALLOWED).
#   report  Write LICENSE_DEPENDENCIES.md to stdout, from
#           LICENSE_DEPENDENCIES.md.tmpl.
#   save    Replace <dir> with each dependency's license and notice files
#           (and the source of those whose license requires it), one
#           directory per dependency.
#
# Licenses that go-licenses cannot identify are recorded in
# license-overrides.csv, next to this script, with their texts in
# license-texts/<package>/.
#
# Environment (set by make):
#   GOLANG_LICENSES   go-licenses binary (default: go-licenses)
#   LICENSES_ALLOWED  comma-separated SPDX license identifiers
#   WW_GO_BUILD_TAGS  the build tags the binaries are built with

set -euo pipefail

dir=$(dirname "$0")

# Load packages as the build does, from the module cache rather than vendor/.
GOFLAGS="-mod=mod -tags=$(echo "${WW_GO_BUILD_TAGS:-}" | tr ' ' ',')"
export GOFLAGS

# Run go-licenses, logging errors but not its warnings about non-Go files.
go_licenses() {
    "${GOLANG_LICENSES:-go-licenses}" "$@" \
        --logtostderr=false --log_file=/dev/null --stderrthreshold=ERROR
}

# "<package>,<license URL>,<license>" for each override
overrides() {
    sed -e '/^#/d' -e '/^[[:space:]]*$/d' "${dir}/license-overrides.csv"
}

# go-licenses skips Warewulf itself and the overridden packages.
ignores=(--ignore github.com/warewulf/warewulf)
while IFS=, read -r package _ _; do
    ignores+=(--ignore "${package}")
done < <(overrides)

annotate() {
    if [ "${GITHUB_ACTIONS:-}" = true ]; then
        echo "::$1::$2"
    else
        echo "$1: $2" >&2
    fi
}

check() {
    local status=0 package license used
    if ! go_licenses check ./... --allowed_licenses="${LICENSES_ALLOWED}" "${ignores[@]}"; then
        status=1
    fi
    while IFS=, read -r package _ license; do
        if [[ ",${LICENSES_ALLOWED}," != *",${license},"* ]]; then
            annotate error "${package} is overridden as ${license}, which is not in LICENSES_ALLOWED"
            status=1
        fi
        if [ -z "$(ls -A "${dir}/license-texts/${package}" 2>/dev/null)" ]; then
            annotate error "${package} is overridden, but ${dir}/license-texts/${package}/ has no license text"
            status=1
        fi
    done < <(overrides)
    if [ "${status}" != 0 ]; then
        echo "Replace these dependencies, add an override to ${dir}/license-overrides.csv" >&2
        echo "if go-licenses misidentified a license, or have a maintainer approve the" >&2
        echo "license by adding it to LICENSES_ALLOWED in Variables.mk." >&2
        return "${status}"
    fi

    used=$(
        go_licenses report ./... "${ignores[@]}" | cut -d, -f3
        overrides | cut -d, -f3
    )
    for license in ${LICENSES_ALLOWED//,/ }; do
        if ! grep -qxF "${license}" <<<"${used}"; then
            annotate warning "${license} is in LICENSES_ALLOWED but no dependency uses it; remove it from Variables.mk"
        fi
    done
    echo "All dependencies use allowed licenses."
}

report() {
    local package url license
    go_licenses report ./... "${ignores[@]}" --template "${dir}/LICENSE_DEPENDENCIES.md.tmpl"
    while IFS=, read -r package url license; do
        printf '\n## %s\n\n<%s>\n\n- %s\n' "${package}" "${url}" "${license}"
    done < <(overrides)
}

save() {
    local dest=${1:?Usage: $0 save <dir>} package
    go_licenses save ./... "${ignores[@]}" --save_path="${dest}" --force
    while IFS=, read -r package _ _; do
        mkdir -p "${dest}/${package}"
        cp "${dir}/license-texts/${package}"/* "${dest}/${package}/"
    done < <(overrides)
}

case "${1:-}" in
check) check ;;
report) report ;;
save) save "${2:-}" ;;
*)
    echo "Usage: $0 check|report|save <dir>" >&2
    exit 2
    ;;
esac
