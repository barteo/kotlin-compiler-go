#!/usr/bin/env bash
# release-version_test.sh checks release-version.sh against a table of tags,
# and the release workflow's tag filter against the same tags.
set -uo pipefail

here=$(cd "$(dirname "$0")" && pwd)
fail=0

# KOTLIN_VERSION JVM_KOTLIN_VERSION TAG WANT, where WANT is
# <prerelease>,<maven> or "error".
cases='
2.4.21     2.4.21     2.4.21-4         false,true
2.4.21     2.4.21     2.4.21-12        false,true
2.4.21     2.4.21     2.4.21-2-rc.1    true,true
2.5.0      2.5.0      2.5.0-1          false,true
2.5.0      2.4.21     2.5.0-1          false,false
2.5.0-RC2  2.4.21     2.5.0-RC2-1      true,false
2.5.0-RC2  2.5.0-RC2  2.5.0-RC2-1      true,true
2.5.0-RC2  2.5.0-RC2  2.5.0-RC2-3-x.1  true,true
2.5.0-Beta1 2.4.21    2.5.0-Beta1-3    true,false
2.5.0-RC2  2.4.21     2.5.0-RC2        error
2.5.0-RC2  2.4.21     2.5.0-RC2-0      error
2.5.0-RC    2.4.21    2.5.0-RC-1       error
2.5.0-RC0   2.4.21    2.5.0-RC0-1      error
2.5.0-rc2   2.4.21    2.5.0-rc2-1      error
2.5.0-M1    2.4.21    2.5.0-M1-1       error
2.5.0-Beta  2.4.21    2.5.0-Beta-1     error
2.5.0-RC2  2.4.21     2.5.0-1          error
2.5.0-RC2  2.4.21     2.5.0-RC1-1      error
2.5.0      2.4.21     2.5.0-RC2-1      error
2.5.0      2.4.21     2.5.0            error
2.5.0      2.4.21     2.5.0-01         error
2.5.0      2.4.21     2.5.0-1-         error
2.5.0      2.4.21     v2.5.0-1         error
2.4.21     2.4.21     2.5.0-1          error
'

while read -r kotlin jvm tag want; do
	[ -n "$kotlin" ] || continue
	if out=$(KOTLIN_VERSION=$kotlin JVM_KOTLIN_VERSION=$jvm "$here/release-version.sh" tag "$tag" 2>/dev/null); then
		got=$(sed -n 's/^prerelease=//p' <<<"$out"),$(sed -n 's/^maven=//p' <<<"$out")
		v=$(sed -n 's/^version=//p' <<<"$out")
		[ "$v" = "$tag" ] || got="version $v"
	else
		got=error
	fi
	if [ "$got" != "$want" ]; then
		echo "FAIL: KOTLIN_VERSION=$kotlin jvm=$jvm tag $tag: got $got, want $want"
		fail=1
	fi
done <<<"$cases"

out=$(KOTLIN_VERSION=2.5.0-RC2 JVM_KOTLIN_VERSION=2.5.0-RC2 "$here/release-version.sh" branch 0123456789abcdef0123)
if [ "$out" != $'version=dev-0123456789ab\nkotlin=2.5.0-RC2\njvm_kotlin=2.5.0-RC2\nprerelease=false\nmaven=true' ]; then
	echo "FAIL: branch: got $out"
	fail=1
fi

# The workflow's tag filter, as GitHub's filter patterns (* is any run of
# characters but /, + one or more of what's before it), runs on every tag
# release-version.sh takes and on none of 2.5.0 and 2.5.0-RC2.
filter_re() {
	local p=$1 re=
	while [ -n "$p" ]; do
		case $p in
		\[*) re+=${p%%]*}]; p=${p#*]} ;;
		\**) re+='[^/]*'; p=${p:1} ;;
		+*) re+=+; p=${p:1} ;;
		.*) re+='\.'; p=${p:1} ;;
		*) re+=${p::1}; p=${p:1} ;;
		esac
	done
	echo "^$re\$"
}
filters=$(sed -n '/^  push:/,/^  workflow_dispatch:/s/^      - '\''\(.*\)'\''$/\1/p' "$here/workflows/release.yml")
[ -n "$filters" ] || { echo "FAIL: no tag filters in release.yml"; fail=1; }
while read -r kotlin jvm tag want; do
	[ -n "$kotlin" ] || continue
	matched=false
	while read -r f; do
		re=$(filter_re "$f")
		if [[ $tag =~ $re ]]; then matched=true; fi
	done <<<"$filters"
	if [ "$want" != error ] && [ $matched = false ]; then
		echo "FAIL: no tag filter in release.yml runs on $tag"
		fail=1
	fi
done <<<"$cases"
for tag in 2.5.0 2.5.0-RC2 2.5.0-Beta1 v2.5.0-1; do
	while read -r f; do
		re=$(filter_re "$f")
		if [[ $tag =~ $re ]]; then
			echo "FAIL: tag filter $f runs on $tag"
			fail=1
		fi
	done <<<"$filters"
done

if [ $fail = 0 ]; then echo ok; fi
exit $fail
