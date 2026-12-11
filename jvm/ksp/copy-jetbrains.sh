#!/usr/bin/env bash
# copy-jetbrains.sh copies classes of JetBrains' released Analysis API jars,
# and their sources, for kc-aa and kc-aa-standalone to bundle: the classes
# of JetBrains' implementation jars that kc's artifacts replace, which kc
# uses as JetBrains compiled them.
#
#	jvm/ksp/copy-jetbrains.sh LIST M2 CLASSES [SOURCES]
#
# LIST has a line per class, ARTIFACT CLASS SOURCE: the artifact of group
# org.jetbrains.kotlin whose jar, of the Kotlin version of jvm/ksp/build.sh,
# has the class, the class file's path in it, and the path of its source
# file in the artifact's sources jar; # starts a comment. A line can name
# another file of the jar, such as a module's META-INF/*.kotlin_module, which
# the Kotlin compiler finds a module's top-level functions and internal
# declarations by, with - as its source. M2 is the
# directory the jars and sources jars are in. It writes the classes into
# CLASSES and their sources into SOURCES (each emptied first), and fails if
# a jar has no class or source LIST names.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
list=$1 m2=$2 classes=$3 sources=${4:-}
version=$(sed -n 's/^VERSION=//p' "$here/build.sh")
entries=$(grep -v '^#' "$list" | awk 'NF')

rm -rf "$classes"
mkdir -p "$classes"
if [ -n "$sources" ]; then
	rm -rf "$sources"
	mkdir -p "$sources"
fi
for a in $(echo "$entries" | awk '{print $1}' | sort -u); do
	# jar reads the names from its arguments: a class name's $ is no
	# shell expansion here, as it comes from a command substitution.
	(cd "$classes" && jar xf "$m2/$a-$version.jar" $(echo "$entries" | awk -v a="$a" '$1 == a {print $2}'))
	if [ -n "$sources" ]; then
		(cd "$sources" && jar xf "$m2/$a-$version-sources.jar" $(echo "$entries" | awk -v a="$a" '$1 == a && $3 != "-" {print $3}' | sort -u))
	fi
done
# jar extracts what it finds and skips the rest without a word.
missing=$(echo "$entries" | while read -r a c s; do
	[ -f "$classes/$c" ] || echo "$a: $c"
	[ -z "$sources" ] || [ "$s" = - ] || [ -f "$sources/$s" ] || echo "$a: $s"
done)
if [ -n "$missing" ]; then
	echo "copy-jetbrains.sh: not in JetBrains' $version jars:" >&2
	echo "$missing" >&2
	exit 1
fi
