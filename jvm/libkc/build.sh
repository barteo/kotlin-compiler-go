#!/usr/bin/env bash
# build.sh builds libkc, kc's analysis as a JNI library (cmd/libkc), for
# the host: libkc.so on Linux, libkc.dylib on macOS, kc.dll on Windows,
# the names System.mapLibraryName("kc") gives.
#
#	jvm/libkc/build.sh OUT_DIR
#
# It prints the library's path. jvm/kc-aa/build.sh, test.sh and the
# release workflow build it with this script, which is what the Maven
# artifacts io.github.barteo.kc:libkc:<version>:natives-<os>-<arch> hold
# (docs/analysis-api.md, "Published artifacts").
#
# The build is reproducible: -trimpath, no VCS stamp, and the Go version
# of go.mod. The library is stripped (-s -w: no symbol table, no DWARF),
# which takes about 40% off the Linux and Windows natives jars; Go's stack
# traces don't need either, and the JNI exports stay in the dynamic symbol
# table. KC_LIBKC_DEBUG=1 keeps them, for a debugger; the release
# workflow keeps such a build for each platform as a run artifact.
#
# Go's asynchronous preemption is off (GODEBUG asyncpreemptoff=1, set as
# the binary's default through runtime.godebugDefault, since //go:debug
# doesn't take runtime settings): it signals threads running Go code with
# SIGURG, and in a JVM nobody preloaded libjsig into, a handler the JVM
# installs later could take that signal from Go (docs/analysis-api.md,
# "Signals").
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
dst=${1:?usage: build.sh OUT_DIR}
mkdir -p "$dst"
dst=$(cd "$dst" && pwd)
java_home=${JAVA_HOME:-$(dirname "$(dirname "$(readlink -f "$(command -v javac)")")")}

case $(uname -s) in
Linux) os=linux lib=libkc.so ;;
Darwin) os=darwin lib=libkc.dylib ;;
MINGW* | MSYS* | CYGWIN* | Windows_NT) os=win32 lib=kc.dll ;;
*) echo "build.sh: unknown OS $(uname -s)" >&2; exit 1 ;;
esac
if [ "$os" = win32 ] && command -v cygpath >/dev/null; then
	java_home=$(cygpath -m "$java_home")
fi

strip='-s -w '
if [ "${KC_LIBKC_DEBUG:-}" = 1 ]; then strip=; fi

(cd "$root" && CGO_ENABLED=1 CGO_CFLAGS="-I$java_home/include -I$java_home/include/$os" \
	go build -tags libkc -buildmode=c-shared -trimpath -buildvcs=false \
	-ldflags="${strip}-X=runtime.godebugDefault=asyncpreemptoff=1" -o "$dst/$lib" ./cmd/libkc)
rm -f "$dst/${lib%.*}.h"
echo "$dst/$lib"
