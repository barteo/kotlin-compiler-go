package analysis

import "testing"

// A library's internal function called under the file's
// @Suppress("INVISIBLE_REFERENCE"): FIR resolves the call to an error,
// whose diagnostic is suppressed, with the function its only candidate,
// so detekt's UnnecessaryFullyQualifiedName, which reads a successful
// call, doesn't report it (kotlinx.coroutines' ProbesSupport.kt).
func TestSuppressedInvisibleErrorCall(t *testing.T) {
	r, s := analyzed(t, withStdlib(t), `@file:Suppress("INVISIBLE_REFERENCE", "INVISIBLE_MEMBER")

package a

import kotlin.coroutines.Continuation

fun <T> created(completion: Continuation<T>): Continuation<T> =
    kotlin.coroutines.jvm.internal.probeCoroutineCreated(completion)

fun <T> visible(completion: Continuation<T>): Continuation<T> = completion.also { println(it) }
`)
	call := fact(t, r, at(t, s, "CALL_EXPRESSION", "probeCoroutineCreated(completion)", 0))
	if call.Call == nil || !call.Call.ErrorCall {
		t.Errorf("probeCoroutineCreated(completion): %+v", call.Call)
	}
	also := fact(t, r, at(t, s, "CALL_EXPRESSION", "also { println(it) }", 0))
	if also.Call == nil || also.Call.ErrorCall {
		t.Errorf("also { }: %+v", also.Call)
	}
}
