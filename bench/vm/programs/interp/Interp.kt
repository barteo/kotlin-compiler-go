package kal

class RuntimeError(msg: String) : RuntimeException(msg)

// Control flow signals: thrown through the evaluator, as tree-walking
// interpreters commonly do.
class ReturnSignal(val value: Any?) : RuntimeException()
class BreakSignal : RuntimeException()

class Env(val parent: Env?) {
    private val vars = HashMap<String, Any?>()

    fun define(name: String, value: Any?) {
        vars[name] = value
    }

    fun lookup(name: String, line: Int): Any? {
        var e: Env? = this
        while (e != null) {
            val v = e.vars[name]
            if (v != null || e.vars.containsKey(name)) return v
            e = e.parent
        }
        throw RuntimeError("line $line: undefined variable '$name'")
    }

    fun assign(name: String, value: Any?, line: Int) {
        var e: Env? = this
        while (e != null) {
            if (e.vars.containsKey(name)) {
                e.vars[name] = value
                return
            }
            e = e.parent
        }
        throw RuntimeError("line $line: undefined variable '$name'")
    }
}

interface Callable {
    val arity: Int
    fun call(interp: Interpreter, args: List<Any?>): Any?
}

class Native(val name: String, override val arity: Int, val fn: (List<Any?>) -> Any?) : Callable {
    override fun call(interp: Interpreter, args: List<Any?>) = fn(args)
    override fun toString() = "<native $name>"
}

class Function(val name: String, val params: List<String>, val body: List<Stmt>, val closure: Env) : Callable {
    override val arity get() = params.size
    override fun call(interp: Interpreter, args: List<Any?>): Any? {
        val env = Env(closure)
        for (i in params.indices) env.define(params[i], args[i])
        try {
            interp.execBlock(body, env)
        } catch (r: ReturnSignal) {
            return r.value
        }
        return null
    }
    override fun toString() = "<fn $name>"
}

class Interpreter(private val out: StringBuilder) {
    val globals = Env(null)
    var steps = 0L

    init {
        globals.define("len", Native("len", 1) { a ->
            when (val x = a[0]) {
                is String -> x.length.toDouble()
                is List<*> -> x.size.toDouble()
                is Map<*, *> -> x.size.toDouble()
                else -> throw RuntimeError("len of ${typeName(x)}")
            }
        })
        globals.define("push", Native("push", 2) { a ->
            @Suppress("UNCHECKED_CAST")
            (a[0] as MutableList<Any?>).add(a[1])
            null
        })
        globals.define("pop", Native("pop", 1) { a ->
            @Suppress("UNCHECKED_CAST")
            val l = a[0] as MutableList<Any?>
            l.removeAt(l.size - 1)
        })
        globals.define("str", Native("str", 1) { a -> stringify(a[0]) })
        globals.define("floor", Native("floor", 1) { a -> Math.floor(a[0] as Double) })
        globals.define("sqrt", Native("sqrt", 1) { a -> Math.sqrt(a[0] as Double) })
        globals.define("keys", Native("keys", 1) { a -> (a[0] as Map<*, *>).keys.toMutableList() })
        globals.define("has", Native("has", 2) { a -> (a[0] as Map<*, *>).containsKey(a[1]) })
        globals.define("chr", Native("chr", 1) { a -> (a[0] as Double).toInt().toChar().toString() })
        globals.define("ord", Native("ord", 1) { a -> (a[0] as String)[0].code.toDouble() })
        globals.define("substr", Native("substr", 3) { a ->
            (a[0] as String).substring((a[1] as Double).toInt(), (a[2] as Double).toInt())
        })
        globals.define("split", Native("split", 2) { a ->
            (a[0] as String).split(a[1] as String).toMutableList<Any?>()
        })
        globals.define("join", Native("join", 2) { a ->
            (a[0] as List<*>).joinToString(a[1] as String) { stringify(it) }
        })
        globals.define("range", Native("range", 1) { a ->
            val n = (a[0] as Double).toInt()
            MutableList<Any?>(n) { it.toDouble() }
        })
    }

    fun run(program: List<Stmt>) {
        for (s in program) exec(s, globals)
    }

    fun execBlock(stmts: List<Stmt>, env: Env) {
        for (s in stmts) exec(s, env)
    }

    fun exec(s: Stmt, env: Env) {
        steps++
        when (s) {
            is Stmt.ExprStmt -> eval(s.expr, env)
            is Stmt.Print -> out.append(stringify(eval(s.expr, env))).append('\n')
            is Stmt.Let -> env.define(s.name, s.init?.let { eval(it, env) })
            is Stmt.Block -> execBlock(s.stmts, Env(env))
            is Stmt.If -> if (truthy(eval(s.cond, env))) exec(s.then, env) else s.otherwise?.let { exec(it, env) }
            is Stmt.While -> try {
                while (truthy(eval(s.cond, env))) exec(s.body, env)
            } catch (b: BreakSignal) {
            }
            is Stmt.ForIn -> {
                val items = when (val it = eval(s.iterable, env)) {
                    is List<*> -> ArrayList(it)
                    is Map<*, *> -> ArrayList(it.keys)
                    is String -> it.map { c -> c.toString() }
                    else -> throw RuntimeError("cannot iterate ${typeName(it)}")
                }
                try {
                    for (x in items) {
                        val inner = Env(env)
                        inner.define(s.name, x)
                        exec(s.body, inner)
                    }
                } catch (b: BreakSignal) {
                }
            }
            is Stmt.Fn -> env.define(s.name, Function(s.name, s.params, s.body, env))
            is Stmt.Return -> throw ReturnSignal(s.value?.let { eval(it, env) })
            Stmt.Break -> throw BreakSignal()
        }
    }

    fun eval(e: Expr, env: Env): Any? = when (e) {
        is Expr.Num -> e.value
        is Expr.Str -> e.value
        is Expr.Bool -> e.value
        Expr.Nil -> null
        is Expr.Var -> env.lookup(e.name, e.line)
        is Expr.Assign -> eval(e.value, env).also { env.assign(e.name, it, e.line) }
        is Expr.Logical -> {
            val l = eval(e.left, env)
            if (e.and) (if (!truthy(l)) l else eval(e.right, env))
            else (if (truthy(l)) l else eval(e.right, env))
        }
        is Expr.Unary -> {
            val v = eval(e.operand, env)
            when (e.op) {
                T.MINUS -> -num(v, e.line)
                else -> !truthy(v)
            }
        }
        is Expr.Binary -> binary(e, eval(e.left, env), eval(e.right, env))
        is Expr.Call -> {
            val callee = eval(e.callee, env)
            val args = e.args.map { eval(it, env) }
            val fn = callee as? Callable ?: throw RuntimeError("line ${e.line}: ${typeName(callee)} is not callable")
            if (fn.arity != args.size) throw RuntimeError("line ${e.line}: ${fn} takes ${fn.arity} arguments, not ${args.size}")
            fn.call(this, args)
        }
        is Expr.ListLit -> e.items.mapTo(ArrayList<Any?>()) { eval(it, env) }
        is Expr.MapLit -> {
            val m = LinkedHashMap<Any?, Any?>()
            for ((k, v) in e.entries) m[eval(k, env)] = eval(v, env)
            m
        }
        is Expr.Index -> {
            val t = eval(e.target, env)
            val i = eval(e.index, env)
            when (t) {
                is List<*> -> t[index(i, t.size, e.line)]
                is Map<*, *> -> t[i]
                is String -> t[index(i, t.length, e.line)].toString()
                else -> throw RuntimeError("line ${e.line}: cannot index ${typeName(t)}")
            }
        }
        is Expr.IndexSet -> {
            val t = eval(e.target, env)
            val i = eval(e.index, env)
            val v = eval(e.value, env)
            @Suppress("UNCHECKED_CAST")
            when (t) {
                is MutableList<*> -> (t as MutableList<Any?>)[index(i, t.size, e.line)] = v
                is MutableMap<*, *> -> (t as MutableMap<Any?, Any?>)[i] = v
                else -> throw RuntimeError("line ${e.line}: cannot index ${typeName(t)}")
            }
            v
        }
        is Expr.Lambda -> Function("lambda", e.params, e.body, env)
    }

    private fun binary(e: Expr.Binary, l: Any?, r: Any?): Any? = when (e.op) {
        T.PLUS -> when {
            l is Double && r is Double -> l + r
            l is String || r is String -> stringify(l) + stringify(r)
            l is List<*> && r is List<*> -> ArrayList<Any?>(l).apply { addAll(r) }
            else -> throw RuntimeError("line ${e.line}: cannot add ${typeName(l)} and ${typeName(r)}")
        }
        T.MINUS -> num(l, e.line) - num(r, e.line)
        T.STAR -> num(l, e.line) * num(r, e.line)
        T.SLASH -> num(l, e.line) / num(r, e.line)
        T.PERCENT -> num(l, e.line) % num(r, e.line)
        T.LT -> compare(l, r, e.line) < 0
        T.LE -> compare(l, r, e.line) <= 0
        T.GT -> compare(l, r, e.line) > 0
        T.GE -> compare(l, r, e.line) >= 0
        T.EQ_EQ -> l == r
        T.BANG_EQ -> l != r
        else -> throw RuntimeError("line ${e.line}: bad operator ${e.op}")
    }

    private fun compare(l: Any?, r: Any?, line: Int): Int = when {
        l is Double && r is Double -> l.compareTo(r)
        l is String && r is String -> l.compareTo(r)
        else -> throw RuntimeError("line $line: cannot compare ${typeName(l)} and ${typeName(r)}")
    }

    private fun num(v: Any?, line: Int): Double = v as? Double ?: throw RuntimeError("line $line: ${typeName(v)} is not a number")

    private fun index(i: Any?, size: Int, line: Int): Int {
        val d = num(i, line)
        val k = d.toInt()
        if (k < 0 || k >= size) throw RuntimeError("line $line: index $k out of range 0..${size - 1}")
        return k
    }

    companion object {
        fun truthy(v: Any?) = v != null && v != false

        fun typeName(v: Any?): String = when (v) {
            null -> "nil"
            is Double -> "number"
            is String -> "string"
            is Boolean -> "bool"
            is List<*> -> "list"
            is Map<*, *> -> "map"
            is Callable -> "function"
            else -> v.javaClass.simpleName
        }

        fun stringify(v: Any?): String = when (v) {
            null -> "nil"
            is Double -> if (v == Math.floor(v) && Math.abs(v) < 1e15) v.toLong().toString() else v.toString()
            is List<*> -> v.joinToString(", ", "[", "]") { stringify(it) }
            is Map<*, *> -> v.entries.joinToString(", ", "{", "}") { stringify(it.key) + ": " + stringify(it.value) }
            else -> v.toString()
        }
    }
}
