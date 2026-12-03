package analysis

import "testing"

// A value called through its type's operator invoke, start(block, tag) for
// a start of an enum class with an operator fun invoke: the callee is the
// value's reference, as FIR resolves it, so a reference search finds the
// parameter used (detekt's UnusedParameter, kotlinx.coroutines'
// AbstractCoroutine.start); the call names invoke and is an implicit
// invoke, not a call of a function type's value.
func TestImplicitInvokeCallee(t *testing.T) {
	r, s := analyzed(t, withStdlib(t), `enum class Start {
    NOW, LATER;

    operator fun invoke(block: () -> Unit, tag: String) {
        if (this == NOW) block() else println(tag)
    }
}

object Runner {
    operator fun invoke(n: Int): Int = n
}

class Holder(val start: Start)

fun startWith(start: Start, tag: String, block: () -> Unit) {
    start(block, tag)
}

fun fromProperty(h: Holder, block: () -> Unit) {
    h.start(block, "p")
}

fun ofObject(): Int = Runner(1)

fun ofFunction(f: (Int) -> Int): Int = f(2)
`)
	param := fact(t, r, at(t, s, "VALUE_PARAMETER", "start: Start", 0))
	callee := fact(t, r, at(t, s, "REFERENCE_EXPRESSION", "start", 0))
	if callee.Symbol == 0 || callee.Symbol != param.Symbol {
		t.Errorf("start in start(block, tag) refers to %d, the parameter is %d", callee.Symbol, param.Symbol)
	}
	if callee.Type == nil || callee.Type.Name != "Start" {
		t.Errorf("start in start(block, tag): type %+v", callee.Type)
	}
	call := fact(t, r, at(t, s, "CALL_EXPRESSION", "start(block, tag)", 0))
	if call.Call == nil || call.Call.Name != "Start.invoke" || !call.Call.ImplicitInvoke || call.Call.ValueInvocation || !call.Call.Operator {
		t.Errorf("start(block, tag): %+v", call.Call)
	}

	prop := fact(t, r, at(t, s, "VALUE_PARAMETER", "val start: Start", 0))
	pcallee := fact(t, r, at(t, s, "REFERENCE_EXPRESSION", "start", 1))
	if pcallee.Symbol == 0 || pcallee.Symbol != prop.Symbol {
		t.Errorf("start in h.start(block, \"p\") refers to %d, the property is %d", pcallee.Symbol, prop.Symbol)
	}
	pcall := fact(t, r, at(t, s, "CALL_EXPRESSION", `start(block, "p")`, 0))
	if pcall.Call == nil || !pcall.Call.ImplicitInvoke {
		t.Errorf("h.start(block, \"p\"): %+v", pcall.Call)
	}

	// An object's invoke: the callee names the object's call, as before.
	ocall := fact(t, r, at(t, s, "CALL_EXPRESSION", "Runner(1)", 0))
	if ocall.Call == nil || ocall.Call.ImplicitInvoke {
		t.Errorf("Runner(1): %+v", ocall.Call)
	}
	// A function type's value: a value invocation, not an implicit invoke.
	fcall := fact(t, r, at(t, s, "CALL_EXPRESSION", "f(2)", 0))
	if fcall.Call == nil || !fcall.Call.ValueInvocation || fcall.Call.ImplicitInvoke {
		t.Errorf("f(2): %+v", fcall.Call)
	}
}
