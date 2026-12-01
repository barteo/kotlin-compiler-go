package kal

class ParseError(msg: String) : Exception(msg)

class Parser(private val tokens: List<Token>) {
    private var pos = 0

    fun parse(): List<Stmt> {
        val out = ArrayList<Stmt>()
        while (!at(T.EOF)) out.add(declaration())
        return out
    }

    private fun declaration(): Stmt = when {
        accept(T.LET) -> {
            val name = expect(T.IDENT, "variable name").text
            val init = if (accept(T.EQ)) expression() else null
            accept(T.SEMI)
            Stmt.Let(name, init)
        }
        at(T.FN) && peek(1).type == T.IDENT -> {
            advance()
            val name = advance().text
            Stmt.Fn(name, params(), block())
        }
        else -> statement()
    }

    private fun params(): List<String> {
        expect(T.LPAREN, "'('")
        val ps = ArrayList<String>()
        if (!at(T.RPAREN)) {
            do ps.add(expect(T.IDENT, "parameter").text) while (accept(T.COMMA))
        }
        expect(T.RPAREN, "')'")
        return ps
    }

    private fun block(): List<Stmt> {
        expect(T.LBRACE, "'{'")
        val stmts = ArrayList<Stmt>()
        while (!at(T.RBRACE) && !at(T.EOF)) stmts.add(declaration())
        expect(T.RBRACE, "'}'")
        return stmts
    }

    private fun statement(): Stmt {
        val t = peek(0)
        return when (t.type) {
            T.PRINT -> { advance(); val e = expression(); accept(T.SEMI); Stmt.Print(e) }
            T.LBRACE -> Stmt.Block(block())
            T.IF -> {
                advance()
                val cond = expression()
                val then = Stmt.Block(block())
                val otherwise = if (accept(T.ELSE)) {
                    if (at(T.IF)) statement() else Stmt.Block(block())
                } else null
                Stmt.If(cond, then, otherwise)
            }
            T.WHILE -> { advance(); val cond = expression(); Stmt.While(cond, Stmt.Block(block())) }
            T.FOR -> {
                advance()
                val name = expect(T.IDENT, "loop variable").text
                expect(T.IN, "'in'")
                val it = expression()
                Stmt.ForIn(name, it, Stmt.Block(block()))
            }
            T.RETURN -> {
                advance()
                val v = if (at(T.SEMI) || at(T.RBRACE)) null else expression()
                accept(T.SEMI)
                Stmt.Return(v)
            }
            T.BREAK -> { advance(); accept(T.SEMI); Stmt.Break }
            else -> { val e = expression(); accept(T.SEMI); Stmt.ExprStmt(e) }
        }
    }

    private fun expression(): Expr = assignment()

    private fun assignment(): Expr {
        val e = or()
        if (at(T.EQ)) {
            val line = advance().line
            val value = assignment()
            return when (e) {
                is Expr.Var -> Expr.Assign(e.name, value, line)
                is Expr.Index -> Expr.IndexSet(e.target, e.index, value, line)
                else -> throw ParseError("line $line: invalid assignment target")
            }
        }
        return e
    }

    private fun or(): Expr {
        var e = and()
        while (accept(T.OR)) e = Expr.Logical(e, false, and())
        return e
    }

    private fun and(): Expr {
        var e = equality()
        while (accept(T.AND)) e = Expr.Logical(e, true, equality())
        return e
    }

    private fun binary(next: () -> Expr, vararg ops: T): Expr {
        var e = next()
        while (peek(0).type in ops) {
            val op = advance()
            e = Expr.Binary(e, op.type, next(), op.line)
        }
        return e
    }

    private fun equality(): Expr = binary(::comparison, T.EQ_EQ, T.BANG_EQ)
    private fun comparison(): Expr = binary(::term, T.LT, T.LE, T.GT, T.GE)
    private fun term(): Expr = binary(::factor, T.PLUS, T.MINUS)
    private fun factor(): Expr = binary(::unary, T.STAR, T.SLASH, T.PERCENT)

    private fun unary(): Expr {
        if (at(T.BANG) || at(T.MINUS)) {
            val op = advance()
            return Expr.Unary(op.type, unary(), op.line)
        }
        return call()
    }

    private fun call(): Expr {
        var e = primary()
        while (true) {
            e = when {
                at(T.LPAREN) -> {
                    val line = advance().line
                    val args = ArrayList<Expr>()
                    if (!at(T.RPAREN)) {
                        do args.add(expression()) while (accept(T.COMMA))
                    }
                    expect(T.RPAREN, "')'")
                    Expr.Call(e, args, line)
                }
                at(T.LBRACKET) -> {
                    val line = advance().line
                    val idx = expression()
                    expect(T.RBRACKET, "']'")
                    Expr.Index(e, idx, line)
                }
                at(T.DOT) -> {
                    val line = advance().line
                    val name = expect(T.IDENT, "field name").text
                    Expr.Index(e, Expr.Str(name), line)
                }
                else -> return e
            }
        }
    }

    private fun primary(): Expr {
        val t = advance()
        return when (t.type) {
            T.NUMBER -> Expr.Num(t.value as Double)
            T.STRING -> Expr.Str(t.value as String)
            T.TRUE -> Expr.Bool(true)
            T.FALSE -> Expr.Bool(false)
            T.NIL -> Expr.Nil
            T.IDENT -> Expr.Var(t.text, t.line)
            T.LPAREN -> { val e = expression(); expect(T.RPAREN, "')'"); e }
            T.LBRACKET -> {
                val items = ArrayList<Expr>()
                if (!at(T.RBRACKET)) {
                    do items.add(expression()) while (accept(T.COMMA))
                }
                expect(T.RBRACKET, "']'")
                Expr.ListLit(items)
            }
            T.LBRACE -> {
                val entries = ArrayList<Pair<Expr, Expr>>()
                if (!at(T.RBRACE)) {
                    do {
                        val k = if (at(T.IDENT)) Expr.Str(advance().text) else expression()
                        expect(T.COLON, "':'")
                        entries.add(k to expression())
                    } while (accept(T.COMMA))
                }
                expect(T.RBRACE, "'}'")
                Expr.MapLit(entries)
            }
            T.FN -> Expr.Lambda(params(), block())
            else -> throw ParseError("line ${t.line}: unexpected $t")
        }
    }

    private fun peek(k: Int) = tokens[minOf(pos + k, tokens.size - 1)]
    private fun at(type: T) = peek(0).type == type
    private fun advance(): Token = tokens[pos].also { if (pos < tokens.size - 1) pos++ }
    private fun accept(type: T): Boolean {
        if (at(type)) {
            advance()
            return true
        }
        return false
    }
    private fun expect(type: T, what: String): Token {
        if (!at(type)) throw ParseError("line ${peek(0).line}: expected $what, got ${peek(0)}")
        return advance()
    }
}
