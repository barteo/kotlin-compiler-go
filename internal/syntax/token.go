// Package syntax implements the lexer, AST and parser for the supported
// Kotlin subset.
package syntax

import (
	"fmt"

	"github.com/barteo/kotlin-compiler-go/internal/names"
)

// Pos is a 1-based line/column position in a source file.
type Pos struct {
	Line, Col int
}

func (p Pos) String() string { return fmt.Sprintf("%d:%d", p.Line, p.Col) }

// Error is a positioned diagnostic.
type Error struct {
	File string
	Pos  Pos
	Msg  string
	// Feature is set when the error is about a Kotlin feature kc doesn't
	// support, to a stable name such as "interface" or "modifier data".
	Feature string
	// Severity is SevError, or SevWarning for a warning, which doesn't
	// stop the compile.
	Severity Severity
	// Name is the name kotlinc gives the diagnostic, as DEPRECATION or
	// UNRESOLVED_REFERENCE: every warning has one, and every error but
	// those about kc's own limits and those kotlinc reports differently.
	// @Suppress names it.
	Name string
	// Robust is set on a warning judged by literals alone, as 1 is Int,
	// which no code recovery from syntax errors leaves out can be the
	// reason for (check.RecoveredWarning).
	Robust bool
}

// Severity is a diagnostic's severity.
type Severity uint8

const (
	SevError Severity = iota
	SevWarning
)

func (s Severity) String() string {
	if s == SevWarning {
		return "warning"
	}
	return "error"
}

// IsWarning reports whether e is a warning.
func (e *Error) IsWarning() bool { return e.Severity == SevWarning }

func (e *Error) Error() string {
	if e.IsWarning() {
		return fmt.Sprintf("%s:%d:%d: warning: %s", e.File, e.Pos.Line, e.Pos.Col, e.Msg)
	}
	return fmt.Sprintf("%s:%d:%d: %s", e.File, e.Pos.Line, e.Pos.Col, e.Msg)
}

type Kind uint8

const (
	EOF Kind = iota
	NL
	IDENT
	INT
	DOUBLE
	FLOAT    // 1f, 1.5F
	UNSIGNED // 1u, 1UL
	CHAR     // 'c'
	STRING

	// Keywords.
	FUN
	VAL
	VAR
	IF
	ELSE
	WHEN
	WHILE
	FOR
	IN
	RETURN
	BREAK
	CONTINUE
	CLASS
	THIS
	TRUE
	FALSE
	NULL
	IS
	AS
	TRY
	THROW
	INTERFACE
	OBJECT
	PACKAGE
	TYPEALIAS
	SUPER
	DO
	TYPEOF

	// Punctuation and operators.
	LPAREN
	RPAREN
	LBRACE
	RBRACE
	LBRACK
	RBRACK
	COMMA
	COLON
	SEMI
	DOT
	SAFE_DOT // ?.
	ELVIS    // ?:
	NOT_NULL // !!
	QUEST    // ?
	ARROW    // ->
	RANGE    // ..
	RANGE_LT // ..<
	PLUS     // +
	MINUS    // -
	STAR     // *
	SLASH    // /
	PERCENT  // %
	INC      // ++
	DEC      // --
	ASSIGN   // =
	PLUS_EQ  // +=
	MINUS_EQ // -=
	STAR_EQ  // *=
	SLASH_EQ // /=
	PERCENT_EQ
	EQ          // ==
	NE          // !=
	LT          // <
	GT          // >
	LE          // <=
	GE          // >=
	AND         // &&
	OR          // ||
	AMP         // &, in T & Any
	BAR         // |, in a union type, String | E
	ERROR_DOT   // |., an error-safe call
	NOT         // !
	NOT_IN      // !in
	NOT_IS      // !is
	AS_SAFE     // as?
	EQ_EQ_EQ    // ===
	NOT_EQ_EQ   // !==
	COLON_COLON // ::
	AT          // @, starting an annotation
	LABEL       // name@, a label; Text is the name

	// Soft keywords used as infix functions; produced by the parser, not the lexer.
	UNTIL
	DOWN_TO
	STEP
)

var kindNames = [...]string{
	EOF: "end of file", NL: "newline", IDENT: "identifier", INT: "integer literal",
	DOUBLE: "double literal", FLOAT: "float literal", UNSIGNED: "unsigned literal",
	CHAR: "character literal", STRING: "string literal",
	FUN: "fun", VAL: "val", VAR: "var", IF: "if", ELSE: "else", WHEN: "when", WHILE: "while",
	FOR: "for", IN: "in", RETURN: "return", BREAK: "break", CONTINUE: "continue", CLASS: "class",
	THIS: "this", TRUE: "true", FALSE: "false", NULL: "null",
	IS: "is", AS: "as", TRY: "try", THROW: "throw", INTERFACE: "interface", OBJECT: "object",
	PACKAGE: "package", TYPEALIAS: "typealias", SUPER: "super", DO: "do", TYPEOF: "typeof",
	LPAREN: "(", RPAREN: ")", LBRACE: "{", RBRACE: "}", LBRACK: "[", RBRACK: "]", COMMA: ",",
	COLON: ":", SEMI: ";", DOT: ".", SAFE_DOT: "?.", ELVIS: "?:", NOT_NULL: "!!", QUEST: "?",
	ARROW: "->", RANGE: "..", RANGE_LT: "..<", PLUS: "+", MINUS: "-", STAR: "*", SLASH: "/",
	PERCENT: "%", INC: "++", DEC: "--", ASSIGN: "=", PLUS_EQ: "+=", MINUS_EQ: "-=", STAR_EQ: "*=",
	SLASH_EQ: "/=", PERCENT_EQ: "%=", EQ: "==", NE: "!=", LT: "<", GT: ">", LE: "<=", GE: ">=",
	AND: "&&", OR: "||", AMP: "&", BAR: "|", ERROR_DOT: "|.", NOT: "!", NOT_IN: "!in", NOT_IS: "!is", AS_SAFE: "as?",
	EQ_EQ_EQ: "===", NOT_EQ_EQ: "!==", COLON_COLON: "::", AT: "@", LABEL: "label", UNTIL: "until", DOWN_TO: "downTo", STEP: "step",
}

func (k Kind) String() string {
	if int(k) < len(kindNames) && kindNames[k] != "" {
		return kindNames[k]
	}
	return fmt.Sprintf("Kind(%d)", k)
}

var keywords = map[string]Kind{
	"fun": FUN, "val": VAL, "var": VAR, "if": IF, "else": ELSE, "when": WHEN, "while": WHILE,
	"for": FOR, "in": IN, "return": RETURN, "break": BREAK, "continue": CONTINUE, "class": CLASS,
	"this": THIS, "true": TRUE, "false": FALSE, "null": NULL,
	"is": IS, "as": AS, "try": TRY, "throw": THROW, "interface": INTERFACE, "object": OBJECT,
	"package": PACKAGE, "typealias": TYPEALIAS, "super": SUPER, "do": DO, "typeof": TYPEOF,
}

// keywordKinds are the keywords' kinds by their Names, which are among
// the first interned; 0, which is EOF, for a Name that isn't a keyword's.
var keywordKinds = func() []Kind {
	var kinds []Kind
	for word, k := range keywords {
		id := names.Of(word)
		for int(id) >= len(kinds) {
			kinds = append(kinds, 0)
		}
		kinds[id] = k
	}
	return kinds
}()

// keywordKind returns the kind of the keyword that id spells, if it
// spells one.
func keywordKind(id names.Name) (Kind, bool) {
	if int(id) < len(keywordKinds) && keywordKinds[id] != 0 {
		return keywordKinds[id], true
	}
	return 0, false
}

// StrPart is one piece of a string literal: either literal text or an
// embedded template expression whose source is parsed later.
type StrPart struct {
	Lit    string
	IsExpr bool
	Src    string // expression source for ${...} or $name
	SrcPos Pos
}

// Token is a lexical token.
type Token struct {
	Kind   Kind
	Quoted bool // a `backticked` identifier
	Pos    Pos
	Text   string    // identifier name or literal text; a STRING's source after its Prefix
	Parts  []StrPart // STRING only
	Prefix int       // STRING only: the number of $ of its interpolation prefix ($$"..."), 0 if none
}
