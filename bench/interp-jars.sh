#!/bin/sh
# Fetches the library jars kc run is tested against (testdata/interp_jars,
# TestInterpJars) from Maven Central, checked against their sha256 sums,
# into a directory, and prints the directory for KC_TEST_JARS. With scan,
# it then writes bench/results/krt-gaps.md: what the jars use of the JDK
# that kc's runtime library lacks (tools/krtscan).
#
#   export KC_TEST_JARS=$(bench/interp-jars.sh)
#   bench/interp-jars.sh scan
#
# The directory is $KC_JARS_DIR, or $XDG_CACHE_HOME/kc/interp-jars.
# Needs: curl, sha256sum, and go for scan.
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
dir=${KC_JARS_DIR:-${XDG_CACHE_HOME:-$HOME/.cache}/kc/interp-jars}
mkdir -p "$dir"

# path under maven2/, then sha256. The scan covers all but the Kotlin
# libraries, which krtscan would only find kc's own gaps in again.
jars='
com/google/code/gson/gson/2.10/gson-2.10.jar 0cdd163ce3598a20fc04eee71b140b24f6f2a3b35f0a499dbbdd9852e83fbfaf
com/fasterxml/jackson/core/jackson-databind/2.16.1/jackson-databind-2.16.1.jar baf8a8ebee8f45ef68cdd5e2dd3923b3e296c0937b96ec0b4806aa3a31bccd1d
com/fasterxml/jackson/core/jackson-core/2.16.1/jackson-core-2.16.1.jar f5f8ef90609e64fec82eb908e497dc7d81b2eb983fe509b870292a193cde4dfb
com/fasterxml/jackson/core/jackson-annotations/2.16.1/jackson-annotations-2.16.1.jar a4730771e6a495dd3793a42cdb8ce6bddb96c77e15f40c98fd8d9a7ae09e7286
org/apache/commons/commons-lang3/3.14.0/commons-lang3-3.14.0.jar 7b96bf3ee68949abb5bc465559ac270e0551596fa34523fddf890ec418dde13c
commons-codec/commons-codec/1.16.1/commons-codec-1.16.1.jar ec87bfb55f22cbd1b21e2190eeda28b2b312ed2a431ee49fbdcc01812d04a5e4
commons-io/commons-io/2.15.1/commons-io-2.15.1.jar a58af12ee1b68cfd2ebb0c27caef164f084381a00ec81a48cc275fd7ea54e154
org/yaml/snakeyaml/2.0/snakeyaml-2.0.jar 880c9d896e4b74a06c549c15ca496450165d6909fa15d7e662bee8f6a66d7afa
org/tomlj/tomlj/1.0.0/tomlj-1.0.0.jar 32697c7567b2921c473678a820b13fc64700aa87bb14576eeb48d0ed5847cfd4
org/antlr/antlr4-runtime/4.7.2/antlr4-runtime-4.7.2.jar 4c518b87d4bdff8b44cd8cbc1af816e944b62a3fe5b80b781501cf1f4759bbc4
com/google/guava/guava/33.4.6-jre/guava-33.4.6-jre.jar 958a035b74ff6c7d0cdff9c384524b645eb618f7117b60e1ee915f9cffd0e716
com/google/guava/failureaccess/1.0.3/failureaccess-1.0.3.jar cbfc3906b19b8f55dd7cfd6dfe0aa4532e834250d7f080bd8d211a3e246b59cb
org/jsoup/jsoup/1.15.3/jsoup-1.15.3.jar e20a5e78b1372f2a4e620832db4442d5077e5cbde280b24c666a3770844999bc
org/jetbrains/kotlinx/kotlinx-serialization-json-jvm/1.6.2/kotlinx-serialization-json-jvm-1.6.2.jar 8d2718bb042e830b12b7fb10af26d0fba43de1f1f9ffe0a6b131d4d251aac2cc
org/jetbrains/kotlinx/kotlinx-serialization-core-jvm/1.6.2/kotlinx-serialization-core-jvm-1.6.2.jar 8e6fc04e1a2efd2acbbc5503a1dc9d988166f99e4f1f51ef6b91c3a52077bdb1
'

scan=
echo "$jars" | while read -r path sum; do
	[ -n "$path" ] || continue
	f="$dir/$(basename "$path")"
	if ! echo "$sum  $f" | sha256sum -c - >/dev/null 2>&1; then
		n=0
		until curl -sSfLo "$f.part" "https://repo1.maven.org/maven2/$path"; do
			n=$((n + 1))
			[ $n -lt 5 ] || { echo "interp-jars: can't fetch $path" >&2; exit 1; }
			sleep $((n * n))
		done
		echo "$sum  $f.part" | sha256sum -c - >/dev/null || { echo "interp-jars: $path: wrong sha256" >&2; exit 1; }
		mv "$f.part" "$f"
	fi
done

if [ "${1:-}" = scan ]; then
	set --
	for f in "$dir"/*.jar; do
		case $(basename "$f") in kotlinx-*) ;; *) set -- "$@" "$f" ;; esac
	done
	cd "$root" && go run ./tools/krtscan -o bench/results/krt-gaps.md "$@"
	echo "interp-jars: wrote bench/results/krt-gaps.md" >&2
else
	echo "$dir"
fi
