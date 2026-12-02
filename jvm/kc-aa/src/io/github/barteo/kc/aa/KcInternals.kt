package io.github.barteo.kc.aa

import org.jetbrains.kotlin.analysis.api.KaSession
import org.jetbrains.kotlin.analysis.api.internals.KaInternals
import org.jetbrains.kotlin.analysis.api.types.KaClassType
import org.jetbrains.kotlin.analysis.api.types.KaType
import java.lang.reflect.InvocationHandler
import java.lang.reflect.InvocationTargetException
import java.lang.reflect.Method
import java.lang.reflect.Proxy
import java.util.concurrent.ConcurrentHashMap

/**
 * The session's [KaInternals]: the components the Analysis API's
 * context-parameter functions call (`context(session: KaSession) val
 * KtDeclaration.symbol` is `(session as KaInternals).symbolProvider.symbol(this)`).
 * kc's session proxy implements it too (see [KcAnalysis.session]).
 *
 * Each component is a proxy whose members answer as the session's member
 * of the same name, or of the getter's name for a property (`symbol(KtDeclaration)`
 * is the session's `getSymbol(KtDeclaration)`), and the same parameter types;
 * an enum the internals take from another package (`types.KaSubtypingErrorTypePolicy`
 * for `components.KaSubtypingErrorTypePolicy`) is passed as the session's
 * constant of the same name, and one they return is converted back. So kc
 * answers them where it answers the session's members ([KcAnalysis]), with
 * the session's default bodies otherwise, and a member neither answers is
 * missing ([KcMissing]) as `KaInternalsX.name(...)`.
 */
internal object KcInternals {
    /** Whether [m], a method of the session's proxy, is a [KaInternals] component's getter. */
    fun isComponent(m: Method): Boolean =
        m.declaringClass == KaInternals::class.java && m.returnType.isInterface &&
            m.returnType.simpleName.startsWith("KaInternals") && m.parameterCount == 0

    /** The component [m] gets of [session], made once for each session and component. */
    fun component(session: KaSession, m: Method, cache: ConcurrentHashMap<Class<*>, Any>): Any =
        cache.computeIfAbsent(m.returnType) { c ->
            Proxy.newProxyInstance(c.classLoader, arrayOf(c), Component(session, c))
        }

    /** A member of a component as the session answers it: [target], with [m]'s arguments converted. */
    private class Route(val target: Method, val args: Array<(Any?) -> Any?>, val result: (Any?) -> Any?)

    private val none = Route(Any::class.java.getMethod("hashCode"), emptyArray()) { it }
    private val routes = ConcurrentHashMap<Method, Route>()

    /** The component members each thread is answering, so that a session default that calls back into one is missing, not a loop. */
    private val active = ThreadLocal.withInitial { HashSet<Method>() }

    private class Component(val session: KaSession, val type: Class<*>) : InvocationHandler {
        override fun invoke(proxy: Any, method: Method, args: Array<out Any?>?): Any? {
            val a = args ?: emptyArray()
            when (method.name) {
                "equals" -> if (a.size == 1 && method.parameterTypes[0] == Any::class.java) return proxy === a[0]
                "hashCode" -> if (a.isEmpty()) return System.identityHashCode(proxy)
                "toString" -> if (a.isEmpty()) return "Kc${type.simpleName}"
            }
            // KaType.classId, which 2.5 added to the internals alone: a class type's class.
            if (method.name == "classId" && a.size == 1 && a[0] is KaType) return (a[0] as? KaClassType)?.classId
            val route = routes[method] ?: (route(method) ?: none).let { routes.putIfAbsent(method, it) ?: it }
            if (KcStats.enabled) KcStats.count(type.simpleName + "." + method.name, null)
            val busy = active.get()
            if (route === none || !busy.add(method)) return missing(method)
            try {
                val converted = Array(a.size) { i -> route.args[i](a[i]) }
                val r = route.result(Proxy.getInvocationHandler(session).invoke(session, route.target, converted))
                return if (r == null || box(method.returnType).isInstance(r)) r else missing(method)
            } catch (e: InvocationTargetException) {
                throw e.targetException
            } finally {
                busy.remove(method)
            }
        }

        /** [method] as missing: its name is made only then, not on every call. */
        private fun missing(method: Method): Any? =
            missing("${type.simpleName}.${method.name}(${method.parameterTypes.joinToString { it.simpleName }})", method.returnType)
    }

    /** Component members 2.5 renamed, by the name of the session member that still answers them. */
    private val renamed = mapOf(
        "resolveSuccessfulSymbol" to "resolveSymbol",
        "resolveSuccessfulSymbols" to "resolveSymbols",
        "resolveSuccessfulCall" to "resolveCall",
    )

    /** The session member that answers component member [m], if any. */
    private fun route(m: Method): Route? {
        val n = m.name
        val names = listOfNotNull(n, "get" + n.replaceFirstChar(Char::uppercaseChar), n.removeSuffix("Impl"), renamed[n])
        // An exact overload first: resolveSymbol(KtCallElement) before resolveSymbol(KtResolvable).
        val candidates = KaSession::class.java.methods.filter { it.name in names && it.parameterCount == m.parameterCount }
            .sortedByDescending { t -> t.parameterTypes.contentEquals(m.parameterTypes) }
        for (name in names) {
            for (t in candidates.filter { it.name == name }) {
                val args = m.parameterTypes.indices.map { i -> convert(m.parameterTypes[i], t.parameterTypes[i]) }
                if (args.any { it == null }) continue
                val result = convert(t.returnType, m.returnType) ?: { r: Any? -> r }
                @Suppress("UNCHECKED_CAST")
                return Route(t, args.toTypedArray() as Array<(Any?) -> Any?>, result)
            }
        }
        return null
    }

    /**
     * How a value of type [from] is passed as [to]: as it is, or for enums
     * of the same name in different packages, as [to]'s constant of the
     * same name; null if it can't be.
     */
    private fun convert(from: Class<*>, to: Class<*>): ((Any?) -> Any?)? = when {
        to.isAssignableFrom(from) || box(to).isAssignableFrom(box(from)) -> { v -> v }
        from.isEnum && to.isEnum && from.simpleName == to.simpleName -> { v ->
            (v as Enum<*>?)?.let { e -> to.enumConstants.first { (it as Enum<*>).name == e.name } }
        }
        else -> null
    }

    private fun box(c: Class<*>): Class<*> = if (c.isPrimitive) c.kotlin.javaObjectType else c

    /** A member kc doesn't answer: its empty value in lenient mode ([KcMissing]); otherwise it throws. */
    fun missing(what: String, r: Class<*>): Any? {
        val default: Any? = when {
            r == java.lang.Boolean.TYPE -> false
            r == Integer.TYPE -> 0
            r == java.lang.Void.TYPE -> null
            r.isPrimitive -> KcMissing.fail(what)
            List::class.java.isAssignableFrom(r) || r == Collection::class.java -> emptyList<Any>()
            r == Set::class.java -> emptySet<Any>()
            r == Map::class.java -> emptyMap<Any, Any>()
            r == Sequence::class.java -> emptySequence<Any>()
            else -> null
        }
        return KcMissing.miss(what, default)
    }
}
