package fixture

import fixture.lib.Greeter
import fixture.lib.secret

fun doubled() = listOf(1, 2, 3).map { it * 2 }

fun now(): Long = System.currentTimeMillis()

fun greeting(): String = Greeter("kc").greet()

fun friendly(): Int = secret()

fun length(s: String?): Int = s?.length ?: 0
