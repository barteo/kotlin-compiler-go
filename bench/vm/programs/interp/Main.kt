// Benchmark interp: a multi-file program, a tree-walking interpreter of a
// small dynamic language (Lexer.kt, Parser.kt, Ast.kt, Interp.kt), running
// the script below. Args: [scale] [reps]. Each rep prints
// bench=interp n=<scale> ops=<interpreter steps> ns=<time> result=<checksum>.
package kal

val SCRIPT = """
// recursion
fn fib(n) { if n < 2 { return n } return fib(n - 1) + fib(n - 2) }

// lists: quicksort, returning new lists
fn qsort(xs) {
  if len(xs) <= 1 { return xs }
  let p = xs[floor(len(xs) / 2)]
  let lo = []; let eq = []; let hi = []
  for x in xs {
    if x < p { push(lo, x) } else if x > p { push(hi, x) } else { push(eq, x) }
  }
  return qsort(lo) + eq + qsort(hi)
}

// a sieve over a list of booleans
fn primes(n) {
  let comp = []
  let i = 0
  while i <= n { push(comp, false); i = i + 1 }
  let out = []
  i = 2
  while i <= n {
    if !comp[i] {
      push(out, i)
      let j = i * i
      while j <= n { comp[j] = true; j = j + i }
    }
    i = i + 1
  }
  return out
}

// closures
fn counter() {
  let n = 0
  return fn() { n = n + 1; return n }
}
fn compose(f, g) { return fn(x) { return f(g(x)) } }

// maps and strings: word frequencies
fn words(text) {
  let freq = {}
  for w in split(text, " ") {
    if w != "" {
      if has(freq, w) { freq[w] = freq[w] + 1 } else { freq[w] = 1 }
    }
  }
  return freq
}

// nested lists: matrix product
fn matmul(a, b) {
  let n = len(a); let m = len(b[0]); let k = len(b)
  let c = []
  for i in range(n) {
    let row = []
    for j in range(m) {
      let s = 0
      for t in range(k) { s = s + a[i][t] * b[t][j] }
      push(row, s)
    }
    push(c, row)
  }
  return c
}

// objects as maps with methods
fn makeAccount(owner) {
  let self = {owner: owner, balance: 0, log: []}
  self.deposit = fn(x) { self.balance = self.balance + x; push(self.log, "+" + str(x)) }
  self.withdraw = fn(x) {
    if x > self.balance { push(self.log, "refused " + str(x)); return false }
    self.balance = self.balance - x; push(self.log, "-" + str(x)); return true
  }
  return self
}

let checksum = 0
let scale = SCALE

checksum = checksum + fib(14 + scale)

let seed = 42
let data = []
for i in range(400 * scale) { seed = (seed * 1103515245 + 12345) % 2147483648; push(data, seed % 10000) }
let sorted = qsort(data)
checksum = checksum + sorted[0] + sorted[len(sorted) - 1] + len(sorted)

let ps = primes(3000 * scale)
checksum = checksum + len(ps) + ps[len(ps) - 1]

let c = counter()
let inc2 = compose(fn(x) { return x + 2 }, fn(x) { return x * 3 })
for i in range(500 * scale) { checksum = checksum + inc2(c()) % 7 }

let text = ""
let vocab = ["alpha", "beta", "gamma", "delta", "epsilon", "zeta", "eta", "theta"]
for i in range(300 * scale) { text = text + vocab[(i * 7 + i / 3) % 8 - ((i * 7 + i / 3) % 8) % 1] + " " }
let freq = words(text)
for w in keys(freq) { checksum = checksum + freq[w] * len(w) }

let a = []
for i in range(12) { let row = []; for j in range(12) { push(row, (i + j) % 5) } push(a, row) }
let p = a
for r in range(scale) { p = matmul(p, a); for i in range(12) { for j in range(12) { p[i][j] = p[i][j] % 1000 } } }
checksum = checksum + p[3][4]

let acct = makeAccount("kc")
for i in range(200 * scale) { acct.deposit(i % 13); acct.withdraw(i % 17) }
checksum = checksum + acct.balance + len(acct.log)

let parts = []
for i in range(200 * scale) { push(parts, str(i * i % 97)) }
let joined = join(parts, ",")
checksum = checksum + len(joined) + len(split(joined, ","))

print "checksum " + str(checksum)
"""

fun runScript(scale: Int): Pair<String, Long> {
    val out = StringBuilder()
    val tokens = Lexer(SCRIPT.replace("SCALE", scale.toString())).lex()
    val program = Parser(tokens).parse()
    val interp = Interpreter(out)
    interp.run(program)
    return out.toString().trim() to interp.steps
}

fun main(args: Array<String>) {
    val scale = if (args.isNotEmpty()) args[0].toInt() else 6
    val reps = if (args.size > 1) args[1].toInt() else 1
    for (r in 0 until reps) {
        val t0 = System.nanoTime()
        val (result, steps) = runScript(scale)
        val t1 = System.nanoTime()
        println("bench=interp n=" + scale + " ops=" + steps + " ns=" + (t1 - t0) + " result=" + result.replace(' ', '_'))
    }
}
