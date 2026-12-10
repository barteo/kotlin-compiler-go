"""Compares kc binaries on one compile, each warm on a kc -serve of its own.

    python3 bench/serve-ab.py [-rounds N] [-out DIR] [-profile DIR] \\
        NAME=KC [NAME=KC ...] -- KC-ARGS...

Each NAME=KC starts KC -serve. Every round sends each server the same
compile, -d <out>/<NAME> and KC-ARGS, in turn, so that a busy machine
slows all of them alike; the output directory is emptied, and the disk
synced, before each compile, as Gradle empties a task's outputs. The first
two rounds are left out. It prints each binary's median, mean and fastest
compile, as the client sees it.

-rounds: the rounds measured (default 16). -out: where the class files go
(default a directory under $TMPDIR). -profile: also write a CPU profile of
each measured compile, DIR/<NAME>-<round>.pprof, to merge with go tool
pprof -proto and compare what a change saved where: on a noisy machine,
the samples of the functions changed show a 10 ms difference that the
wall time hides.

To compare a change on kotlinx-coroutines-core, as bench/coroutines-time.sh
compiles it (its sources copied to $TMPDIR/kc-coroutines-time/src):

    go build -o /tmp/kc-old ./cmd/kc   # before the change
    go build -o /tmp/kc-new ./cmd/kc   # after
    s=$TMPDIR/kc-coroutines-time/src
    python3 bench/serve-ab.py old=/tmp/kc-old new=/tmp/kc-new -- -j 1 -nowarn \\
        -module-name kotlinx-coroutines-core -jvm-default=enable -Xmulti-platform \\
        -cp <the class path coroutines-time.sh passes> $s/common/src $s/concurrent/src $s/jvm/src
"""
import json
import os
import shutil
import statistics
import subprocess
import sys
import tempfile
import time

args = sys.argv[1:]
rounds, out, profile = 16, None, None
while args and args[0] in ('-rounds', '-out', '-profile'):
    flag, value, args = args[0], args[1], args[2:]
    if flag == '-rounds':
        rounds = int(value)
    elif flag == '-out':
        out = value
    else:
        profile = os.path.abspath(value)
        os.makedirs(profile, exist_ok=True)
if '--' not in args:
    sys.exit(__doc__)
split = args.index('--')
specs, kc_args = args[:split], args[split + 1:]
if not specs or not all('=' in s for s in specs):
    sys.exit(__doc__)
own = out is None
if own:
    out = tempfile.mkdtemp(prefix='kc-serve-ab-')

servers = []
for spec in specs:
    name, binary = spec.split('=', 1)
    p = subprocess.Popen([binary, '-serve'], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                         stderr=subprocess.DEVNULL, text=True)
    servers.append((name, p, []))

for r in range(rounds + 2):
    for name, p, times in servers:
        d = os.path.join(out, name)
        shutil.rmtree(d, ignore_errors=True)
        os.makedirs(d)
        os.sync()
        extra = []
        if profile and r >= 2:
            extra = ['-cpuprofile', os.path.join(profile, f'{name}-{r - 2}.pprof')]
        request = json.dumps(extra + ['-d', d] + kc_args)
        start = time.perf_counter()
        p.stdin.write(request + '\n')
        p.stdin.flush()
        answer = json.loads(p.stdout.readline())
        ms = (time.perf_counter() - start) * 1000
        if answer['code'] != 0:
            sys.exit(f'{name}: kc exited with {answer["code"]}:\n{answer["out"][:4000]}')
        if r >= 2:
            times.append(ms)

for name, p, times in servers:
    print(f'{name:16s} median {statistics.median(times):6.0f} ms   mean {statistics.mean(times):6.0f} ms'
          f'   fastest {min(times):6.0f} ms   ({len(times)} compiles)')
    p.stdin.close()
    p.wait()
if own:
    shutil.rmtree(out, ignore_errors=True)
