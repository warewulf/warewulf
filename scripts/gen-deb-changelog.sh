#!/bin/sh
# Add an entry for this build to the top of debian/changelog.
#
# debian/changelog is the packaging history, kept like %changelog in
# warewulf.spec.in: when you change the packaging, add an entry at the top,
# versioned with the output of `make version` followed by -1 (so each build
# from a later commit sorts above it) and dated with `date -R`, e.g.
#
#   warewulf (4.7.0+484.gdc404b1e-1) unstable; urgency=medium
#
# dpkg takes the package version and date from the newest entry, so every
# build puts its own entry above that history. The Debian revision names the
# distribution the package is built on (e.g. 4.8.0-1~ubuntu24.04,
# 4.8.0-1~debian13), so builds for different releases do not share file
# names. The entry is dated from the commit rather than the build time, which
# makes the build reproducible: dpkg-buildpackage derives SOURCE_DATE_EPOCH
# from this date.

if [ $# != 3 ]; then
    echo "Usage: gen-deb-changelog.sh versionstring commit-date debian/changelog" >&2
    echo "  commit-date is RFC 2822, e.g. from: git log -1 --format=%cD" >&2
    exit 2
fi

VERSION=$1
DATE=$2
CHANGELOG=$3

# In a subshell: /etc/os-release defines its own VERSION.
DIST=$(. /etc/os-release && echo "${ID}${VERSION_ID}")
CODENAME=$(. /etc/os-release && echo "${VERSION_CODENAME}")

HEADER="warewulf (${VERSION}-1~${DIST}) ${CODENAME}; urgency=medium"

# Run twice on one tree, add the entry only once.
if [ "$(head -n 1 "${CHANGELOG}")" = "${HEADER}" ]; then
    exit 0
fi

{
    cat <<EOF
${HEADER}

  * Build of warewulf ${VERSION}.

 -- Jonathon Anderson <janderson@ciq.com>  ${DATE}

EOF
    cat "${CHANGELOG}"
} >"${CHANGELOG}.new" && mv "${CHANGELOG}.new" "${CHANGELOG}"
