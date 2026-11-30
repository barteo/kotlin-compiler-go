"""Times a build's kc commands warm, on one `kc -serve`, against a kc
process per command, as warm kotlinc compiles in one JVM.

    python3 bench/serve.py RUNNER [JOBS [ROUNDS [KC...]]]

RUNNER is a run-kc.sh that bench/ktor-time.sh, coroutines-time.sh or
kotlinpoet-time.sh wrote in its work directory, or a run-kc-N.sh of
bench/run.sh: a kc command per module, with "$1" for -j.
Each round builds every module once with each KC (the runner's kc by
default), cold and then warm, in turn, into outputs of their own under
OUT (/dev/shm if it exists, as disk writes vary a lot between runs).
The first two rounds are left out. JOBS is 1 by default, ROUNDS 22.
"""
import json
import os
import shlex
import shutil
import statistics
import subprocess
import sys
import tempfile
import time

runner = sys.argv[1]
jobs = sys.argv[2] if len(sys.argv) > 2 else '1'
rounds = int(sys.argv[3]) if len(sys.argv) > 3 else 22
lines = [shlex.split(l.replace('"$1"', jobs)) for l in open(runner).read().splitlines()
         if l and not l.startswith(('#', 'set '))]
kcs = sys.argv[4:] or [lines[0][0]]
outs = [a[a.index('-d') + 1] for a in lines]
root = os.path.commonpath(outs)
base = os.environ.get('OUT') or ('/dev/shm' if os.path.isdir('/dev/shm') else tempfile.gettempdir())


def requests(out):
    # Each later module reads the earlier ones' outputs: this build's own.
    return [[x.replace(root, out) for x in a[1:]] for a in lines]


configs = []
for i, kc in enumerate(kcs):
    for mode in ['cold', 'warm']:
        out = os.path.join(base, f'kc-serve-bench-{i}-{mode}')
        c = {'name': f'{kc} {"-serve" if mode == "warm" else ""}'.strip(),
             'kc': kc, 'mode': mode, 'out': out, 'reqs': requests(out), 't': []}
        if mode == 'warm':
            c['p'] = subprocess.Popen([kc, '-serve'], stdin=subprocess.PIPE,
                                      stdout=subprocess.PIPE, text=True)
        configs.append(c)

for _ in range(rounds):
    for c in configs:
        shutil.rmtree(c['out'], ignore_errors=True)
        start = time.perf_counter()
        for args in c['reqs']:
            if c['mode'] == 'cold':
                r = subprocess.run([c['kc']] + args, capture_output=True, text=True)
                code, output = r.returncode, r.stderr
            else:
                c['p'].stdin.write(json.dumps(args) + '\n')
                c['p'].stdin.flush()
                answer = json.loads(c['p'].stdout.readline())
                code, output = answer['code'], answer['out']
            if code:
                sys.exit(f'{c["name"]}: exit {code}\n{output[:2000]}')
        c['t'].append((time.perf_counter() - start) * 1000)

print(f'`-j {jobs}`, {rounds - 2} rounds:\n')
print('| Command | Median | Min | Max |')
print('|:---|---:|---:|---:|')
for c in configs:
    t = c['t'][2:] or c['t']
    print(f'| {c["name"]} | {statistics.median(t):.0f} ms | {min(t):.0f} ms | {max(t):.0f} ms |')
for c in configs:
    if 'p' in c:
        c['p'].stdin.close()
        c['p'].wait()
    shutil.rmtree(c['out'], ignore_errors=True)
