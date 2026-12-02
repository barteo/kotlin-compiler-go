#!/usr/bin/env bash
# release-version.sh works out what the release workflow builds for a ref
# (.github/workflows/release.yml), and prints it as key=value lines for
# $GITHUB_OUTPUT:
#
#	.github/release-version.sh tag TAG
#	.github/release-version.sh branch SHA
#
#	version     kc's version: TAG, or dev-<SHA's first 12 characters>
#	kotlin      the Kotlin release kc follows (KOTLIN_VERSION in pr-checks.yml)
#	jvm_kotlin  the Kotlin release the JVM side is built on (jvm/kotlin-version.txt)
#	prerelease  true if the GitHub release is a prerelease
#	maven       true if the Maven artifacts (kc-aa, kc-aa-api, libkc) are
#	            built: only when jvm_kotlin is kotlin, since they are
#	            built against the JVM side's Kotlin
#
# A tag is <kotlin>-<n>[-<suffix>]: <kotlin> is KOTLIN_VERSION, x.y.z with
# an optional -Beta<k> or -RC<k>; <n> is kc's n-th release for it; any
# <suffix> ([0-9A-Za-z.]+) marks a prerelease of kc. A Beta or RC Kotlin
# makes a prerelease too. So 2.4.21-4 and 2.5.0-1 are releases, and
# 2.5.0-RC2-1, 2.5.0-Beta1-3 and 2.5.0-2-rc.1 prereleases; 2.5.0 and
# 2.5.0-RC2 aren't tags of a release. A tag that isn't for KOTLIN_VERSION
# fails.
#
# KOTLIN_VERSION and JVM_KOTLIN_VERSION in the environment take the place
# of the files (release-version_test.sh).
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
kotlin=${KOTLIN_VERSION:-$(sed -n 's/^  KOTLIN_VERSION: *//p' "$root/.github/workflows/pr-checks.yml")}
jvm=${JVM_KOTLIN_VERSION:-$(cat "$root/jvm/kotlin-version.txt")}
if [ -z "$kotlin" ] || [ -z "$jvm" ]; then
	echo "::error::no KOTLIN_VERSION in pr-checks.yml, or no jvm/kotlin-version.txt" >&2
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

maven=false
if [ "$jvm" = "$kotlin" ]; then
	maven=true
fi

printf 'version=%s\nkotlin=%s\njvm_kotlin=%s\nprerelease=%s\nmaven=%s\n' "$version" "$kotlin" "$jvm" "$prerelease" "$maven"
