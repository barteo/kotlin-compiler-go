import sun.misc.Unsafe

class Cell {
    @Volatile @JvmField var count = 0
    @JvmField var total = 0L
    @JvmField var name: String? = "a"
    @JvmField var flag = false
    @JvmField var b: Byte = 0
    @JvmField var d = 0.0

    companion object {
        @JvmStatic var hits = 0
    }
}

object Holder {
    @JvmField var shared: String = "start"
}

fun main() {
    val f = Unsafe::class.java.getDeclaredField("theUnsafe")
    f.isAccessible = true
    val u = f.get(null) as Unsafe

    // Fields.
    val c = Cell()
    val count = u.objectFieldOffset(Cell::class.java.getDeclaredField("count"))
    val total = u.objectFieldOffset(Cell::class.java.getDeclaredField("total"))
    val name = u.objectFieldOffset(Cell::class.java.getDeclaredField("name"))
    val flag = u.objectFieldOffset(Cell::class.java.getDeclaredField("flag"))
    val b = u.objectFieldOffset(Cell::class.java.getDeclaredField("b"))
    val d = u.objectFieldOffset(Cell::class.java.getDeclaredField("d"))
    println(setOf(count, total, name, flag, b, d).size)
    u.putInt(c, count, 5)
    println("${c.count} ${u.getInt(c, count)} ${u.getIntVolatile(c, count)}")
    println(u.compareAndSwapInt(c, count, 5, 6))
    println(u.compareAndSwapInt(c, count, 5, 7))
    println(u.getAndAddInt(c, count, 10))
    println(u.getAndSetInt(c, count, 1))
    println(c.count)
    u.putOrderedInt(c, count, 2)
    println(c.count)
    u.putLong(c, total, 1L shl 40)
    println(u.getAndAddLong(c, total, 1))
    println(u.compareAndSwapLong(c, total, (1L shl 40) + 1, -1))
    println(c.total)
    println(u.compareAndSwapObject(c, name, "a", "b"))
    println(u.compareAndSwapObject(c, name, "a", "c"))
    println(u.getAndSetObject(c, name, null))
    println(u.getObjectVolatile(c, name))
    u.putBoolean(c, flag, true)
    println("${c.flag} ${u.getBoolean(c, flag)}")
    u.putByte(c, b, (-3).toByte())
    println("${c.b} ${u.getByte(c, b)}")
    u.putDouble(c, d, 2.5)
    println("${c.d} ${u.getDoubleVolatile(c, d)}")

    // Static fields.
    println(Holder.shared)
    val sf = Holder::class.java.getDeclaredField("shared")
    val base = u.staticFieldBase(sf)
    val off = u.staticFieldOffset(sf)
    println(u.getObject(base, off))
    u.putObject(base, off, "changed")
    println(Holder.shared)
    println(u.compareAndSwapObject(base, off, "changed", "again"))
    println(Holder.shared)

    // Arrays.
    for (k in listOf(BooleanArray::class.java, ByteArray::class.java, ShortArray::class.java, CharArray::class.java,
            IntArray::class.java, LongArray::class.java, FloatArray::class.java, DoubleArray::class.java, Array<Any>::class.java)) {
        println("${k.simpleName} ${u.arrayBaseOffset(k)} ${u.arrayIndexScale(k)}")
    }
    val ints = IntArray(4) { it * 10 }
    val ib = u.arrayBaseOffset(IntArray::class.java).toLong()
    val ishift = 31 - Integer.numberOfLeadingZeros(u.arrayIndexScale(IntArray::class.java))
    for (i in ints.indices) print("${u.getInt(ints, ib + (i.toLong() shl ishift))} ")
    println()
    println(u.compareAndSwapInt(ints, ib + (2L shl ishift), 20, 21))
    println(u.getAndAddInt(ints, ib + (3L shl ishift), 5))
    println(ints.joinToString())

    val longs = LongArray(3)
    val lb = u.arrayBaseOffset(LongArray::class.java).toLong()
    val ls = u.arrayIndexScale(LongArray::class.java).toLong()
    u.putLongVolatile(longs, lb + ls * 2, 99)
    println(u.getAndAddLong(longs, lb + ls, 7))
    println(longs.joinToString())

    val objs = arrayOfNulls<String>(3)
    val ob = u.arrayBaseOffset(Array<String>::class.java).toLong()
    val os = u.arrayIndexScale(Array<String>::class.java).toLong()
    println(u.compareAndSwapObject(objs, ob + os, null, "x"))
    u.putOrderedObject(objs, ob + 2 * os, "y")
    println(u.getObject(objs, ob + os))
    println(objs.joinToString())

    val bytes = byteArrayOf(1, 2, 3, 4, 5, 6, 7, 8, 9)
    val bb = u.arrayBaseOffset(ByteArray::class.java).toLong()
    println(u.getByte(bytes, bb + 8))
    u.putByte(bytes, bb, 100)
    println(bytes[0])
    val chars = "hey".toCharArray()
    val cb = u.arrayBaseOffset(CharArray::class.java).toLong()
    println(u.getChar(chars, cb + 2))

    // Allocation without a constructor, and throwing a checked exception.
    val a = u.allocateInstance(Cell::class.java) as Cell
    println("${a.count} ${a.name}")
    try {
        u.throwException(java.io.IOException("unchecked"))
    } catch (e: Exception) {
        println(e)
    }
    println(u.addressSize())
}
