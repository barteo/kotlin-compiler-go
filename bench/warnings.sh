#!/bin/sh
# Compares kc's warnings with kotlinc's on real libraries: the survey's
# clones of kotlinpoet, kotlinx-coroutines-core and Ktor's ktor-io,
# ktor-utils and ktor-http, with the options and dependencies of
# bench/kotlinpoet-time.sh, bench/coroutines-time.sh and bench/ktor-time.sh.
# Each module is compiled once by each compiler with its warnings on
# (kotlinc with -Xrender-internal-diagnostic-names, which kc takes too),
# and their warnings are matched by file, line and name. Writes
# bench/results/warnings-real.md, and bench/results/warnings-real.tsv with
# each warning only one of them reports.
#
#   bench/warnings.sh                  # about 2 minutes
#   bench/warnings.sh ktor             # only some projects
#   WEXTRA=1 bench/warnings.sh         # with -Wextra: warnings-real-wextra.md and .tsv
#
# Both compilers get the same options, but for kotlinc's multiplatform
# fragments (-Xfragments, as Gradle passes them), which kc doesn't take,
# and a few kotlinc options that change no warning. Unlike the time
# scripts, kotlinc runs at its default language version, as kc does.
#
# Needs: go, a JDK (JAVA_HOME), Kotlin (KOTLIN_HOME, as for bench/run.sh),
# the clones that bench/survey.sh makes, and for the first run network
# access to Maven Central (MAVEN_REPO) for the libraries' dependencies.
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
: "${TMPDIR:=/tmp}"
export JAVA_HOME=${JAVA_HOME:-/opt/homebrew/opt/openjdk@21/libexec/openjdk.jdk/Contents/Home}
export PATH="$JAVA_HOME/bin:$PATH"
export JAVA_OPTS="-Xmx${HEAP:-4g}"
kotlin_home=${KOTLIN_HOME:-/opt/homebrew/opt/kotlin/libexec}
work="$TMPDIR/kc-warnings"
rm -rf "$work"
mkdir -p "$work" "$TMPDIR/kc-warnings-deps"
(cd "$root" && go build -o "$work/kc" ./cmd/kc)
exec python3 - "$root" "$work" "$kotlin_home" "$TMPDIR/kc-survey" "$TMPDIR/kc-warnings-deps" \
	"${MAVEN_REPO:-https://repo1.maven.org/maven2/}" "$@" <<'PY'
import collections
import json
import os
import re
import subprocess
import sys
import time
from pathlib import Path

root, work, kotlin_home, survey, deps, repo = map(Path, sys.argv[1:7])
repo = sys.argv[6].rstrip('/') + '/'
only = set(sys.argv[7:])
kc = work / 'kc'
# WEXTRA=1 adds -Wextra, kotlinc's extra checkers, to both.
extra = ['-Wextra'] if os.environ.get('WEXTRA') else []
suffix = '-wextra' if extra else ''
stdlib = kotlin_home / 'lib/kotlin-stdlib.jar'
reflect = kotlin_home / 'lib/kotlin-reflect.jar'


def jar(path):
    f = deps / Path(path).name
    if not f.exists():
        # Maven Central answers 429 now and then: wait and try again.
        for i in range(20):
            if subprocess.run(['curl', '-fsSL', '-o', str(f), repo + path]).returncode == 0:
                break
            f.unlink(missing_ok=True)
            time.sleep(5)
        else:
            sys.exit(f'cannot download {repo + path}')
    return str(f)


def kt_files(dirs):
    return sorted(str(p) for d in dirs for p in Path(d).rglob('*.kt'))


# A module: its source sets in order, each refining the one before; the
# class path; the options both compilers take; and kotlinc's others.
Module = collections.namedtuple('Module', 'project name sets cp opts kotlinc_opts serialization')


def kotlinpoet():
    src = survey / 'kotlinpoet-2.4.0/kotlinpoet/src'
    return [Module('kotlinpoet', 'kotlinpoet', [('common', src / 'commonMain'), ('jvm', src / 'jvmMain')],
                   [str(stdlib), str(reflect)],
                   ['-jvm-default=no-compatibility', '-opt-in=com.squareup.kotlinpoet.DelicateKotlinPoetApi',
                    '-Xjdk-release=8'], [], False)]


def coroutines():
    clone = survey / 'kotlinx-coroutines-1.11.0/kotlinx-coroutines-core'
    # As bench/coroutines-time.sh: a copy without the one @BuilderInference,
    # which Kotlin 2.5 deprecates with an error.
    src = work / 'src/kotlinx-coroutines-core'
    sets = []
    for s in ['common', 'concurrent', 'jvm']:
        subprocess.run(['mkdir', '-p', str(src / s)], check=True)
        subprocess.run(['cp', '-R', str(clone / s / 'src'), str(src / s)], check=True)
        sets.append((s, src / s / 'src'))
    f = src / 'common/src/channels/Deprecated.kt'
    f.write_text(f.read_text().replace('@BuilderInference ', ''))
    cp = [str(stdlib)] + [jar(j) for j in [
        'org/jetbrains/kotlinx/atomicfu-jvm/0.32.1/atomicfu-jvm-0.32.1.jar',
        'com/google/android/annotations/4.1.1.4/annotations-4.1.1.4.jar',
        'org/codehaus/mojo/animal-sniffer-annotations/1.24/animal-sniffer-annotations-1.24.jar']]
    optins = ['kotlin.ExperimentalMultiplatform', 'kotlin.experimental.ExperimentalTypeInference',
              'kotlinx.coroutines.DelicateCoroutinesApi', 'kotlinx.coroutines.ExperimentalCoroutinesApi',
              'kotlinx.coroutines.ObsoleteCoroutinesApi', 'kotlinx.coroutines.InternalCoroutinesApi',
              'kotlinx.coroutines.FlowPreview']
    return [Module('kotlinx-coroutines', 'kotlinx-coroutines-core', sets, cp,
                   ['-jvm-default=enable', '-Xexplicit-api=strict', '-jvm-target', '1.8'] + ['-opt-in=' + o for o in optins],
                   ['-Xno-param-assertions', '-Xno-call-assertions', '-Xno-receiver-assertions'], False)]


def ktor():
    src = survey / 'ktor-3.6.0'
    cp = [str(stdlib)] + [jar(j) for j in [
        'org/jetbrains/kotlinx/atomicfu-jvm/0.33.0/atomicfu-jvm-0.33.0.jar',
        'org/jetbrains/kotlinx/kotlinx-coroutines-core-jvm/1.11.0/kotlinx-coroutines-core-jvm-1.11.0.jar',
        'org/jetbrains/kotlinx/kotlinx-io-core-jvm/0.9.1/kotlinx-io-core-jvm-0.9.1.jar',
        'org/jetbrains/kotlinx/kotlinx-io-bytestring-jvm/0.9.1/kotlinx-io-bytestring-jvm-0.9.1.jar',
        'org/jetbrains/kotlinx/kotlinx-serialization-core-jvm/1.11.0/kotlinx-serialization-core-jvm-1.11.0.jar',
        'org/slf4j/slf4j-api/2.0.19/slf4j-api-2.0.19.jar']]
    mods = []
    for m in ['ktor-io', 'ktor-utils', 'ktor-http']:
        sets = ['common', 'jvmAndPosix', 'jvm'] if m == 'ktor-io' else ['common', 'jvm']
        mods.append(Module('ktor', m, [(s, src / m / s / 'src') for s in sets], cp,
                           ['-jvm-default=enable', '-api-version', '2.2', '-Xexplicit-api=strict', '-jvm-target', '1.8'],
                           [], True))
    return mods


projects = {'kotlinpoet': kotlinpoet, 'kotlinx-coroutines': coroutines, 'ktor': ktor}

# file:line:col: warning: [NAME] message, or an error, as both print them
# (kotlinc as "error:", kc without a severity).
diag = re.compile(r'^(/[^:]+):(\d+):(\d+): (?:(warning|error): )?(?:\[([A-Z0-9_]+)\] )?(.*)$')


def run(cmd, log):
    p = subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    log.write_text(p.stdout)
    out = []
    for line in p.stdout.splitlines():
        m = diag.match(line)
        if m:
            path, ln, _, sev, name, msg = m.groups()
            out.append((os.path.realpath(path), int(ln), 'warning' if sev == 'warning' else 'error', name or '-', msg))
    return p.returncode, out


results = []  # (module, kotlinc diags, kc diags, kotlinc code, kc code, clone root)
for project, make in projects.items():
    if only and project not in only:
        continue
    extra_cp = {'kotlinc': [], 'kc': []}
    for mod in make():
        files = kt_files([d for _, d in mod.sets])
        outs = {}
        diags = {}
        codes = {}
        for kind in ['kotlinc', 'kc']:
            dest = work / ('out-' + kind) / mod.name
            cp = ':'.join(mod.cp + extra_cp[kind])
            common = ['-module-name', mod.name, '-Xmulti-platform', '-Xrender-internal-diagnostic-names', *extra,
                      '-cp', cp, '-d', str(dest), *mod.opts]
            if kind == 'kotlinc':
                names = [s for s, _ in mod.sets]
                refines = [f'{names[i]}:{names[i - 1]}' for i in range(1, len(names))]
                fragments = [f'{s}:{p}' for s, d in mod.sets for p in kt_files([d])]
                args = [*common, '-Xexpect-actual-classes', '-Xfragments=' + ','.join(names),
                        '-Xfragment-refines=' + ','.join(refines), '-Xfragment-sources=' + ','.join(fragments),
                        '-kotlin-home', str(kotlin_home), *mod.kotlinc_opts, *files]
                if mod.serialization:
                    args.append('-Xplugin=' + str(kotlin_home / 'lib/kotlin-serialization-compiler-plugin.jar'))
                argfile = work / f'{mod.name}.kotlinc.args'
                argfile.write_text('\n'.join(json.dumps(a) for a in args) + '\n')
                cmd = [str(kotlin_home / 'bin/kotlinc'), '@' + str(argfile)]
            else:
                cmd = [str(kc), *common, *(['-serialization'] if mod.serialization else []), *[str(d) for _, d in mod.sets]]
            print(f'{mod.name}: {kind}', file=sys.stderr, flush=True)
            codes[kind], diags[kind] = run(cmd, work / f'{mod.name}.{kind}.log')
            extra_cp[kind].append(str(dest))
        results.append((mod, diags['kotlinc'], diags['kc'], codes['kotlinc'], codes['kc']))

# Match each compiler's warnings by file, line and name.
by_name = collections.defaultdict(lambda: [0, 0, 0])  # kotlinc, kc, both
rows = []
tsv = ['project\tmodule\tfile:line\tname\tonly\tmessage']
for mod, kd, cd, kcode, ccode in results:
    base = os.path.realpath(survey) + '/'
    def rel(p):
        p = p.replace(os.path.realpath(work / 'src') + '/', '')
        return p[len(base):] if p.startswith(base) else p
    kw = [d for d in kd if d[2] == 'warning']
    cw = [d for d in cd if d[2] == 'warning']
    kc_keys = collections.Counter((d[0], d[1], d[3]) for d in cw)
    k_keys = collections.Counter((d[0], d[1], d[3]) for d in kw)
    both = kc_keys & k_keys
    for (p, ln, name), n in k_keys.items():
        by_name[name][0] += n
    for (p, ln, name), n in kc_keys.items():
        by_name[name][1] += n
    for (p, ln, name), n in both.items():
        by_name[name][2] += n
    left_k, left_c = k_keys - both, kc_keys - both
    for who, left, ds in [('kotlinc', left_k, kw), ('kc', left_c, cw)]:
        seen = collections.Counter()
        for p, ln, _, name, msg in ds:
            key = (p, ln, name)
            if seen[key] < left[key]:
                seen[key] += 1
                tsv.append(f'{mod.project}\t{mod.name}\t{rel(p)}:{ln}\t{name}\t{who}\t{msg}')
    files = len(kt_files([d for _, d in mod.sets]))
    errors = lambda ds: sum(1 for d in ds if d[2] == 'error')
    rows.append((mod.project, mod.name, files, len(kw), len(cw), sum(both.values()),
                 sum(left_k.values()), sum(left_c.values()), errors(kd), errors(cd)))

out = root / f'bench/results/warnings-real{suffix}.md'
with open(out, 'w') as f:
    f.write('# Warnings on real code\n\n')
    f.write('kc\'s warnings against kotlinc\'s on the survey\'s libraries, each module compiled by both with its '
            'build\'s options, by `bench/warnings.sh`, which [docs/conformance.md](../../docs/conformance.md#warnings-on-real-code) '
            'explains. A warning matches if the other compiler reports one of its name on its line. '
            f'[warnings-real{suffix}.tsv](warnings-real{suffix}.tsv) lists those only one of them reports.\n\n')
    version = subprocess.run([str(kotlin_home / 'bin/kotlinc'), '-version'], capture_output=True, text=True).stderr
    f.write(f'- {version.strip().splitlines()[-1].removeprefix("info: ")}\n')
    f.write(f'- warnings: {"default and -Wextra" if extra else "default"}\n\n')
    f.write('| Module | Files | kotlinc | kc | Both | Only kotlinc | Only kc | Errors (kotlinc, kc) |\n')
    f.write('|:---|---:|---:|---:|---:|---:|---:|---:|\n')
    tot = [0] * 8
    for r in rows:
        f.write(f'| {r[1]} | {r[2]} | {r[3]} | {r[4]} | {r[5]} | {r[6]} | {r[7]} | {r[8]}, {r[9]} |\n')
        tot = [a + b for a, b in zip(tot, r[2:])]
    f.write(f'| **all** | {tot[0]} | {tot[1]} | {tot[2]} | {tot[3]} | {tot[4]} | {tot[5]} | {tot[6]}, {tot[7]} |\n\n')
    f.write('By warning, sorted by those only one compiler reports:\n\n')
    f.write('| Warning | kotlinc | kc | Both | Only kotlinc | Only kc |\n|:---|---:|---:|---:|---:|---:|\n')
    for name, (k, c, b) in sorted(by_name.items(), key=lambda kv: (-(kv[1][0] + kv[1][1] - 2 * kv[1][2]), -kv[1][0], kv[0])):
        f.write(f'| `{name}` | {k} | {c} | {b} | {k - b} | {c - b} |\n')
(root / f'bench/results/warnings-real{suffix}.tsv').write_text('\n'.join(tsv) + '\n')
print(f'wrote {out} and its .tsv', file=sys.stderr)
PY
