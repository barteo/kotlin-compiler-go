package kal

sealed class Expr {
    data class Num(val value: Double) : Expr()
    data class Str(val value: String) : Expr()
    data class Bool(val value: Boolean) : Expr()
    object Nil : Expr()
    data class Var(val name: String, val line: Int) : Expr()
    data class Assign(val name: String, val value: Expr, val line: Int) : Expr()
    data class Binary(val left: Expr, val op: T, val right: Expr, val line: Int) : Expr()
    data class Logical(val left: Expr, val and: Boolean, val right: Expr) : Expr()
    data class Unary(val op: T, val operand: Expr, val line: Int) : Expr()
    data class Call(val callee: Expr, val args: List<Expr>, val line: Int) : Expr()
    data class ListLit(val items: List<Expr>) : Expr()
    data class MapLit(val entries: List<Pair<Expr, Expr>>) : Expr()
    data class Index(val target: Expr, val index: Expr, val line: Int) : Expr()
    data class IndexSet(val target: Expr, val index: Expr, val value: Expr, val line: Int) : Expr()
    data class Lambda(val params: List<String>, val body: List<Stmt>) : Expr()
}

sealed class Stmt {
    data class ExprStmt(val expr: Expr) : Stmt()
    data class Print(val expr: Expr) : Stmt()
    data class Let(val name: String, val init: Expr?) : Stmt()
    data class Block(val stmts: List<Stmt>) : Stmt()
    data class If(val cond: Expr, val then: Stmt, val otherwise: Stmt?) : Stmt()
    data class While(val cond: Expr, val body: Stmt) : Stmt()
    data class ForIn(val name: String, val iterable: Expr, val body: Stmt) : Stmt()
    data class Fn(val name: String, val params: List<String>, val body: List<Stmt>) : Stmt()
    data class Return(val value: Expr?) : Stmt()
    object Break : Stmt()
}
