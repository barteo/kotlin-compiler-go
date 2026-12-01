package kal

enum class T {
    LPAREN, RPAREN, LBRACE, RBRACE, LBRACKET, RBRACKET, COMMA, DOT, SEMI, COLON,
    PLUS, MINUS, STAR, SLASH, PERCENT,
    BANG, BANG_EQ, EQ, EQ_EQ, LT, LE, GT, GE, ARROW,
    IDENT, STRING, NUMBER,
    AND, OR, ELSE, FALSE, FN, FOR, IF, IN, NIL, PRINT, RETURN, TRUE, LET, WHILE, BREAK,
    EOF,
}

data class Token(val type: T, val text: String, val value: Any?, val line: Int) {
    override fun toString() = "$type '$text' @$line"
}

class LexError(msg: String) : Exception(msg)

class Lexer(private val src: String) {
    private val tokens = ArrayList<Token>()
    private var start = 0
    private var pos = 0
    private var line = 1

    fun lex(): List<Token> {
        while (pos < src.length) {
            start = pos
            scan()
        }
        tokens.add(Token(T.EOF, "", null, line))
        return tokens
    }

    private fun scan() {
        val c = src[pos++]
        when (c) {
            '(' -> add(T.LPAREN)
            ')' -> add(T.RPAREN)
            '{' -> add(T.LBRACE)
            '}' -> add(T.RBRACE)
            '[' -> add(T.LBRACKET)
            ']' -> add(T.RBRACKET)
            ',' -> add(T.COMMA)
            '.' -> add(T.DOT)
            ';' -> add(T.SEMI)
            ':' -> add(T.COLON)
            '+' -> add(T.PLUS)
            '-' -> add(if (match('>')) T.ARROW else T.MINUS)
            '*' -> add(T.STAR)
            '%' -> add(T.PERCENT)
            '!' -> add(if (match('=')) T.BANG_EQ else T.BANG)
            '=' -> add(if (match('=')) T.EQ_EQ else T.EQ)
            '<' -> add(if (match('=')) T.LE else T.LT)
            '>' -> add(if (match('=')) T.GE else T.GT)
            '/' -> if (match('/')) {
                while (pos < src.length && src[pos] != '\n') pos++
            } else add(T.SLASH)
            ' ', '\r', '\t' -> {}
            '\n' -> line++
            '"' -> string()
            else -> when {
                c.isDigit() -> number()
                c.isLetter() || c == '_' -> ident()
                else -> throw LexError("line $line: unexpected '$c'")
            }
        }
    }

    private fun match(c: Char): Boolean {
        if (pos < src.length && src[pos] == c) {
            pos++
            return true
        }
        return false
    }

    private fun add(type: T, value: Any? = null) {
        tokens.add(Token(type, src.substring(start, pos), value, line))
    }

    private fun string() {
        val sb = StringBuilder()
        while (pos < src.length && src[pos] != '"') {
            var c = src[pos++]
            if (c == '\\' && pos < src.length) {
                c = when (val e = src[pos++]) {
                    'n' -> '\n'
                    't' -> '\t'
                    else -> e
                }
            }
            if (c == '\n') line++
            sb.append(c)
        }
        if (pos >= src.length) throw LexError("line $line: unterminated string")
        pos++
        add(T.STRING, sb.toString())
    }

    private fun number() {
        while (pos < src.length && src[pos].isDigit()) pos++
        if (pos + 1 < src.length && src[pos] == '.' && src[pos + 1].isDigit()) {
            pos++
            while (pos < src.length && src[pos].isDigit()) pos++
        }
        add(T.NUMBER, src.substring(start, pos).toDouble())
    }

    private fun ident() {
        while (pos < src.length && (src[pos].isLetterOrDigit() || src[pos] == '_')) pos++
        val text = src.substring(start, pos)
        add(keywords[text] ?: T.IDENT)
    }

    companion object {
        val keywords = mapOf(
            "and" to T.AND, "or" to T.OR, "else" to T.ELSE, "false" to T.FALSE, "fn" to T.FN,
            "for" to T.FOR, "if" to T.IF, "in" to T.IN, "nil" to T.NIL, "print" to T.PRINT,
            "return" to T.RETURN, "true" to T.TRUE, "let" to T.LET, "while" to T.WHILE, "break" to T.BREAK,
        )
    }
}
