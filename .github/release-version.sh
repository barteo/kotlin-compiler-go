#!/usr/bin/env bash
# release-version.sh works out kc's version for a ref of the release
# workflow (.github/workflows/release.yml), and prints it as key=value
# lines for $GITHUB_OUTPUT:
#
#	.github/release-version.sh tag TAG
#	.github/release-version.sh branch SHA
#
#	version     kc's version: TAG, or dev-<SHA's first 12 characters>
#	kotlin      the Kotlin release kc follows (KOTLIN_VERSION in pr-checks.yml)
#	prerelease  true if the GitHub release is a prerelease
#
# A tag is <kotlin>-<n>[-<suffix>]: <kotlin> is KOTLIN_VERSION, x.y.z with
# an optional -Beta<k> or -RC<k>; <n> is kc's n-th release for it; any
# <suffix> ([0-9A-Za-z.]+) marks a prerelease of kc. A Beta or RC Kotlin
# makes a prerelease too. So 2.4.21-4 and 2.5.0-1 are releases, and
# 2.5.0-RC2-1, 2.5.0-Beta1-3 and 2.5.0-2-rc.1 prereleases; 2.5.0 and
# 2.5.0-RC2 aren't tags of a release. A tag that isn't for KOTLIN_VERSION
# fails.
#
# KOTLIN_VERSION in the environment takes the place of pr-checks.yml's
# (release-version_test.sh).
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
kotlin=${KOTLIN_VERSION:-$(sed -n 's/^  KOTLIN_VERSION: *//p' "$root/.github/workflows/pr-checks.yml")}
if [ -z "$kotlin" ]; then
	echo "::error::no KOTLIN_VERSION in pr-checks.yml" >&2
	exit 1
fi

prerelease=false
case ${1:-} in
tag)
	version=$2
	re='^([0-9]+\.[0-9]+\.[0-9]+(-(Beta|RC)[1-9][0-9]*)?)-[1-9][0-9]*(-[0-9A-Za-z.]+)?$'
	if ! [[ $version =~ $re ]]; then
		echo "::error::tag $version isn't <kotlin>-<n>[-<prerelease>], such as 2.5.0-1 or 2.5.0-RC2-1" >&2
		exit 1
	fi
	if [ "${BASH_REMATCH[1]}" != "$kotlin" ]; then
		echo "::error::tag $version is for Kotlin ${BASH_REMATCH[1]}, but kc is checked against $kotlin (pr-checks.yml)" >&2
		exit 1
	fi
	if [ -n "${BASH_REMATCH[2]}" ] || [ -n "${BASH_REMATCH[4]}" ]; then
		prerelease=true
	fi
	;;
branch)
	version=dev-${2::12}
	;;
*)
	echo "usage: $0 tag TAG | branch SHA" >&2
	exit 2
	;;
esac

printf 'version=%s\nkotlin=%s\nprerelease=%s\n' "$version" "$kotlin" "$prerelease"
