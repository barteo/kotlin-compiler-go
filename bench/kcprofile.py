"""Shows where kc's CPU time goes, from CPU profiles of its compiles.

    python3 bench/kcprofile.py KC PROFILE...

KC is the kc binary the profiles were taken with (kc -cpuprofile, or
bench/serve.py --profile), one profile per compile. Every sample is put
in the phase of the compile it was taken in, by the frames on its stack,
and in a kind of work by its innermost frames: allocation, map access,
and so on, or the package of kc's code it was in. Times are per compile,
averaged over the profiles.

GC marking runs on goroutines of its own, which with -j 1 mostly use
idle CPUs, as do the class file writers: those two are apart from the
compile's own path.
"""
import collections
import re
import subprocess
import sys

if len(sys.argv) < 3:
    sys.exit(__doc__)
binary, profiles = sys.argv[1], sys.argv[2:]

# The phase of a sample is the first of these that a frame of its stack
# matches.
PHASES = [
    ('GC marking (background)', r'runtime\.gcBgMarkWorker|runtime\.bgsweep|runtime\.bgscavenge'),
    ('class file writers', r'driver\.newClassWriter'),
    ('code generation', r'codegen\.|driver\.writeModule'),
    ('check: bodies', r'\(\*Checker\)\.checkBodies$'),
    ('check: after bodies', r'check\.optInErrors$|check\.localClassNames$|check\.returnValueStatuses$|'
     r'\(\*Checker\)\.(shadowedErrors|dslErrors|versionOverloads|exposeBoxed|checkModifiers|checkExplicitAPI|'
     r'kclassSignatures|classPathChecks|jvmDefaultModeAnnotations|typeOfSuspend|callArgErrors|inferredBoundErrors|'
     r'wrappedLHSErrors|returnValueChecks|checkNames|suppressErrors|aliasArrayNothing)$'),
    ('check: signatures', r'check\.signatures$'),
    ('check: before bodies', r'check\.CheckOptions$'),
    ('parse', r'driver\.parse$|syntax\.Parse$'),
    ('driver', r'driver\.compile$'),
]
OFF_PATH = {'GC marking (background)', 'class file writers'}

# The kind of work of a sample is the first of these that one of its
# frames matches, among those from the innermost to the first of kc's own.
KINDS = [
    ('allocation', r'runtime\.(mallocgc|growslice|newobject|makeslice|makemap|newarray|rawstring|rawbyteslice|'
     r'slicebytetostring|stringtoslicebyte)'),
    ('GC assist, write barriers', r'runtime\.(gcAssistAlloc|wbBufFlush|gcDrain|gcStart|bulkBarrier)|gcWriteBarrier'),
    ('map access', r'runtime\.map|internal/runtime/maps\.|runtime\.memhash|aeshash|strhash'),
    ('strings', r'runtime\.(concatstring|intstring)|memeqbody|cmpbody|^strings\.|^strconv\.|^fmt\.'),
    ('memmove, memclr', r'runtime\.(memmove|memclr)'),
    ('locks, atomics', r'^sync\.|^sync/atomic\.|runtime\.(lock|unlock|futex|semacquire|semrelease)'),
    ('system calls', r'^syscall\.|^internal/poll|^os\.'),
    ('sorting', r'^sort\.|^slices\.(Sort|pdq)'),
    ('other runtime', r'^runtime\.|^internal/runtime'),
]
OURS = 'github.com/barteo/kotlin-compiler-go/'

phases = [(name, re.compile(rx)) for name, rx in PHASES]
kinds = [(name, re.compile(rx)) for name, rx in KINDS]

traces = subprocess.run(['go', 'tool', 'pprof', '-traces', binary, *profiles],
                        capture_output=True, text=True, check=True).stdout
samples = []  # (ms, frames from the innermost)
cur = None
for line in traces.splitlines():
    if line.startswith('-----'):
        cur = None
        continue
    m = re.match(r'^\s*([\d.]+)(ms|s)\s+(\S.*)$', line)
    if m and cur is None:
        cur = (float(m.group(1)) * (1000 if m.group(2) == 's' else 1), [m.group(3).strip()])
        samples.append(cur)
    elif cur is not None and line.strip():
        cur[1].append(line.strip())

n = len(profiles)
by_phase = collections.Counter()
by_kind = collections.Counter()
for ms, stack in samples:
    phase = next((name for name, rx in phases if any(rx.search(f) for f in stack)), 'other')
    # The runtime's frames up to the first of kc's, matched against the
    # kinds in order: mallocgc's helpers are allocation, not "other".
    runtime = []
    for f in stack:
        if f.startswith(OURS):
            break
        runtime.append(f)
    kind = next((name for name, rx in kinds if any(rx.search(f) for f in runtime)), None)
    if kind is None:
        m = re.match(re.escape(OURS) + r'(?:internal/)?(\w+)', stack[0])
        kind = f'kc: {m.group(1)}' if m else stack[0].split('.')[0]
    by_phase[phase] += ms
    by_kind[phase, kind] += ms

total = sum(by_phase.values())
path = sum(v for k, v in by_phase.items() if k not in OFF_PATH)
print(f'CPU per compile: {total / n:,.0f} ms, of which the compile\'s own path {path / n:,.0f} ms, '
      f'over {n} compiles\n')
print('| Phase | CPU per compile | Share | Largest kinds of work |')
print('|:---|---:|---:|:---|')
for phase, ms in by_phase.most_common():
    top = sorted(((k, v) for (p, k), v in by_kind.items() if p == phase), key=lambda kv: -kv[1])[:4]
    detail = ', '.join(f'{k} {v / n:,.1f}' for k, v in top)
    print(f'| {phase} | {ms / n:,.1f} ms | {100 * ms / total:.1f}% | {detail} |')
on_path = collections.Counter()
for (phase, kind), ms in by_kind.items():
    if phase not in OFF_PATH:
        on_path[kind] += ms
print('\nOn the compile\'s own path, by kind of work:\n')
print('| Kind | CPU per compile | Share |')
print('|:---|---:|---:|')
for kind, ms in on_path.most_common(12):
    print(f'| {kind} | {ms / n:,.1f} ms | {100 * ms / path:.1f}% |')
