# What jars use of the JDK that kc's runtime library lacks

`go run ./tools/krtscan` writes this report from the constant pools of the jars' classes. Each gap is ranked by how many of the jars' classes refer to it. A class that refers to a gap may never run that reference, so this is everything the jars could reach, not what a program does reach. A method reference resolves as the JVM resolves it, to the class that declares the method, but a virtual call runs the receiver's override, so a missing native of a method that subclasses override (`Number.shortValue()`) may never run. `bench/interp-jars.sh scan` refreshes this file.

| Jar | Classes | Missing classes | Missing members | Missing natives |
|:---|---:|---:|---:|---:|
| antlr4-runtime-4.7.2.jar | 220 | 17 | 4 | 4 |
| commons-codec-1.16.1.jar | 109 | 16 | 4 | 0 |
| commons-io-2.15.1.jar | 338 | 91 | 20 | 29 |
| commons-lang3-3.14.0.jar | 403 | 46 | 8 | 18 |
| failureaccess-1.0.3.jar | 2 | 0 | 0 | 0 |
| gson-2.10.jar | 217 | 27 | 0 | 8 |
| guava-33.4.6-jre.jar | 1968 | 127 | 30 | 20 |
| jackson-annotations-2.16.1.jar | 73 | 2 | 0 | 2 |
| jackson-core-2.16.1.jar | 207 | 16 | 1 | 2 |
| jackson-databind-2.16.1.jar | 778 | 74 | 3 | 7 |
| jsoup-1.15.3.jar | 266 | 35 | 4 | 0 |
| snakeyaml-2.0.jar | 231 | 19 | 3 | 5 |
| tomlj-1.0.0.jar | 96 | 12 | 3 | 0 |

## JDK classes the library doesn't have (270)

| Referring classes | Gap | Jars |
|---:|:---|:---|
| 75 | `java/util/stream/Stream` | commons-codec-1.16.1, commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre, jackson-databind-2.16.1, tomlj-1.0.0 |
| 54 | `java/util/Spliterator` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 49 | `java/nio/ByteBuffer` | antlr4-runtime-4.7.2, commons-codec-1.16.1, commons-io-2.15.1, guava-33.4.6-jre, jackson-core-2.16.1, jackson-databind-2.16.1, jsoup-1.15.3, snakeyaml-2.0 |
| 46 | `java/util/Calendar` | commons-lang3-3.14.0, gson-2.10, jackson-databind-2.16.1, snakeyaml-2.0 |
| 45 | `java/nio/file/Path` | antlr4-runtime-4.7.2, commons-codec-1.16.1, commons-io-2.15.1, guava-33.4.6-jre, jackson-databind-2.16.1 |
| 42 | `java/util/Date` | antlr4-runtime-4.7.2, commons-io-2.15.1, commons-lang3-3.14.0, gson-2.10, jackson-databind-2.16.1, snakeyaml-2.0 |
| 41 | `java/io/ObjectInputStream` | commons-io-2.15.1, commons-lang3-3.14.0, gson-2.10, guava-33.4.6-jre, jackson-core-2.16.1 |
| 38 | `java/io/InvalidObjectException` | gson-2.10, guava-33.4.6-jre, jackson-databind-2.16.1 |
| 37 | `java/nio/file/Files` | antlr4-runtime-4.7.2, commons-codec-1.16.1, commons-io-2.15.1, guava-33.4.6-jre |
| 35 | `java/util/logging/Logger` | guava-33.4.6-jre, jackson-databind-2.16.1, snakeyaml-2.0 |
| 32 | `java/io/ObjectOutputStream` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre, jackson-core-2.16.1 |
| 31 | `java/util/Spliterators` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 29 | `java/util/TimeZone` | commons-lang3-3.14.0, gson-2.10, jackson-annotations-2.16.1, jackson-databind-2.16.1, snakeyaml-2.0 |
| 29 | `java/util/logging/Level` | guava-33.4.6-jre, snakeyaml-2.0 |
| 22 | `java/util/EnumSet` | commons-io-2.15.1, commons-lang3-3.14.0, gson-2.10, guava-33.4.6-jre, jackson-databind-2.16.1 |
| 22 | `java/util/stream/Collectors` | commons-codec-1.16.1, commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre, jackson-databind-2.16.1, tomlj-1.0.0 |
| 20 | `java/util/UUID` | antlr4-runtime-4.7.2, commons-io-2.15.1, commons-lang3-3.14.0, gson-2.10, jackson-annotations-2.16.1, jackson-databind-2.16.1, snakeyaml-2.0 |
| 19 | `java/time/Duration` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 18 | `java/nio/file/FileVisitResult` | commons-io-2.15.1 |
| 17 | `java/nio/CharBuffer` | antlr4-runtime-4.7.2, commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre, jsoup-1.15.3, snakeyaml-2.0 |
| 17 | `java/nio/file/LinkOption` | commons-io-2.15.1, guava-33.4.6-jre |
| 17 | `java/text/DateFormat` | commons-lang3-3.14.0, gson-2.10, jackson-databind-2.16.1 |
| 16 | `java/net/URI` | commons-io-2.15.1, gson-2.10, guava-33.4.6-jre, jackson-core-2.16.1, jackson-databind-2.16.1, jsoup-1.15.3 |
| 16 | `java/text/ParseException` | commons-lang3-3.14.0, gson-2.10, guava-33.4.6-jre, jackson-databind-2.16.1 |
| 14 | `java/nio/file/OpenOption` | antlr4-runtime-4.7.2, commons-io-2.15.1, guava-33.4.6-jre |
| 13 | `java/util/stream/IntStream` | commons-codec-1.16.1, commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre, jackson-databind-2.16.1, tomlj-1.0.0 |
| 12 | `java/text/ParsePosition` | commons-lang3-3.14.0, gson-2.10, jackson-databind-2.16.1 |
| 11 | `java/nio/ByteOrder` | commons-io-2.15.1, guava-33.4.6-jre |
| 11 | `java/nio/charset/CharsetEncoder` | commons-io-2.15.1, guava-33.4.6-jre, jsoup-1.15.3 |
| 11 | `java/security/MessageDigest` | commons-codec-1.16.1, commons-io-2.15.1, guava-33.4.6-jre |
| 11 | `java/util/GregorianCalendar` | commons-lang3-3.14.0, gson-2.10, jackson-databind-2.16.1 |
| 11 | `java/util/stream/Collector` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 11 | `java/util/stream/Collector$Characteristics` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 10 | `java/nio/file/attribute/BasicFileAttributes` | commons-io-2.15.1, guava-33.4.6-jre |
| 10 | `java/text/SimpleDateFormat` | antlr4-runtime-4.7.2, commons-lang3-3.14.0, gson-2.10, jackson-databind-2.16.1 |
| 9 | `java/net/InetAddress` | gson-2.10, guava-33.4.6-jre, jackson-databind-2.16.1 |
| 9 | `java/util/Spliterator$OfInt` | guava-33.4.6-jre |
| 8 | `java/nio/channels/FileChannel` | commons-codec-1.16.1, commons-io-2.15.1, guava-33.4.6-jre |
| 8 | `java/nio/file/attribute/FileTime` | commons-io-2.15.1, guava-33.4.6-jre |
| 8 | `java/util/Spliterator$OfDouble` | guava-33.4.6-jre |
| 8 | `java/util/Spliterator$OfLong` | guava-33.4.6-jre |
| 8 | `java/util/stream/LongStream` | commons-io-2.15.1, guava-33.4.6-jre, jackson-databind-2.16.1 |
| 7 | `java/nio/Buffer` | commons-io-2.15.1, guava-33.4.6-jre, jsoup-1.15.3 |
| 7 | `java/nio/charset/CodingErrorAction` | antlr4-runtime-4.7.2, commons-io-2.15.1, guava-33.4.6-jre, snakeyaml-2.0 |
| 7 | `java/nio/file/attribute/FileAttribute` | commons-io-2.15.1, guava-33.4.6-jre |
| 7 | `java/security/NoSuchAlgorithmException` | commons-codec-1.16.1, commons-io-2.15.1, guava-33.4.6-jre |
| 7 | `java/time/Instant` | commons-io-2.15.1, commons-lang3-3.14.0 |
| 7 | `java/util/Properties` | commons-lang3-3.14.0, gson-2.10, guava-33.4.6-jre, jackson-core-2.16.1, jackson-databind-2.16.1, jsoup-1.15.3 |
| 7 | `java/util/Spliterators$AbstractSpliterator` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 7 | `java/util/stream/DoubleStream` | commons-io-2.15.1, guava-33.4.6-jre, jackson-databind-2.16.1 |
| 7 | `java/util/stream/StreamSupport` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 7 | `java/util/zip/Checksum` | commons-codec-1.16.1, commons-io-2.15.1, guava-33.4.6-jre |
| 6 | `java/net/URISyntaxException` | commons-io-2.15.1, gson-2.10, guava-33.4.6-jre, jackson-databind-2.16.1, jsoup-1.15.3 |
| 6 | `java/nio/charset/CharsetDecoder` | antlr4-runtime-4.7.2, commons-io-2.15.1, snakeyaml-2.0 |
| 6 | `java/nio/file/Paths` | antlr4-runtime-4.7.2, commons-io-2.15.1, guava-33.4.6-jre, jackson-databind-2.16.1 |
| 6 | `java/security/AccessController` | gson-2.10, guava-33.4.6-jre, jackson-databind-2.16.1 |
| 6 | `java/sql/Date` | gson-2.10, jackson-databind-2.16.1 |
| 6 | `java/time/LocalTime` | commons-io-2.15.1, tomlj-1.0.0 |
| 6 | `java/util/Currency` | gson-2.10, jackson-databind-2.16.1 |
| 5 | `java/lang/Package` | commons-lang3-3.14.0, jackson-core-2.16.1, jackson-databind-2.16.1, snakeyaml-2.0 |
| 5 | `java/lang/invoke/MethodHandles` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 5 | `java/lang/ref/PhantomReference` | commons-io-2.15.1, guava-33.4.6-jre |
| 5 | `java/net/InetSocketAddress` | jackson-databind-2.16.1, jsoup-1.15.3 |
| 5 | `java/nio/charset/CoderResult` | antlr4-runtime-4.7.2, commons-io-2.15.1, guava-33.4.6-jre |
| 5 | `java/sql/Timestamp` | gson-2.10, jackson-databind-2.16.1 |
| 5 | `java/time/LocalDate` | tomlj-1.0.0 |
| 5 | `java/time/OffsetDateTime` | commons-io-2.15.1, tomlj-1.0.0 |
| 5 | `java/util/function/ObjIntConsumer` | guava-33.4.6-jre |
| 5 | `java/util/stream/BaseStream` | commons-io-2.15.1, guava-33.4.6-jre, jackson-databind-2.16.1 |
| 5 | `sun/misc/Unsafe` | guava-33.4.6-jre |
| 4 | `java/io/FilterReader` | commons-io-2.15.1 |
| 4 | `java/io/FilterWriter` | commons-io-2.15.1 |
| 4 | `java/io/ObjectStreamClass` | commons-io-2.15.1, commons-lang3-3.14.0, gson-2.10 |
| 4 | `java/io/ObjectStreamException` | gson-2.10, guava-33.4.6-jre, jackson-core-2.16.1 |
| 4 | `java/lang/invoke/MethodHandles$Lookup` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 4 | `java/net/HttpURLConnection` | commons-io-2.15.1, jsoup-1.15.3 |
| 4 | `java/nio/channels/Channels` | antlr4-runtime-4.7.2, commons-io-2.15.1, guava-33.4.6-jre, jackson-core-2.16.1 |
| 4 | `java/nio/channels/SeekableByteChannel` | commons-io-2.15.1, guava-33.4.6-jre |
| 4 | `java/nio/file/DirectoryStream` | commons-io-2.15.1, guava-33.4.6-jre |
| 4 | `java/nio/file/StandardOpenOption` | commons-io-2.15.1 |
| 4 | `java/text/Format` | commons-lang3-3.14.0 |
| 4 | `java/time/LocalDateTime` | tomlj-1.0.0 |
| 4 | `java/util/PrimitiveIterator` | guava-33.4.6-jre |
| 4 | `java/util/Scanner` | commons-codec-1.16.1 |
| 4 | `java/util/Spliterator$OfPrimitive` | guava-33.4.6-jre |
| 4 | `java/util/StringTokenizer` | commons-io-2.15.1, commons-lang3-3.14.0, gson-2.10, jackson-databind-2.16.1 |
| 4 | `java/util/concurrent/ArrayBlockingQueue` | guava-33.4.6-jre, jackson-core-2.16.1, jackson-databind-2.16.1 |
| 3 | `java/io/InvalidClassException` | antlr4-runtime-4.7.2, commons-io-2.15.1 |
| 3 | `java/lang/ThreadGroup` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 3 | `java/net/CookieManager` | jsoup-1.15.3 |
| 3 | `java/net/URLClassLoader` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 3 | `java/nio/IntBuffer` | antlr4-runtime-4.7.2, jackson-core-2.16.1 |
| 3 | `java/nio/channels/ReadableByteChannel` | antlr4-runtime-4.7.2, commons-io-2.15.1, guava-33.4.6-jre |
| 3 | `java/nio/channels/WritableByteChannel` | commons-io-2.15.1, guava-33.4.6-jre, jackson-core-2.16.1 |
| 3 | `java/nio/file/DirectoryStream$Filter` | commons-io-2.15.1 |
| 3 | `java/nio/file/FileSystem` | commons-io-2.15.1, guava-33.4.6-jre |
| 3 | `java/nio/file/NoSuchFileException` | commons-io-2.15.1, guava-33.4.6-jre |
| 3 | `java/security/PrivilegedAction` | gson-2.10, jackson-databind-2.16.1 |
| 3 | `java/security/PrivilegedActionException` | guava-33.4.6-jre |
| 3 | `java/security/SecureRandom` | commons-codec-1.16.1 |
| 3 | `java/sql/Time` | gson-2.10, jackson-databind-2.16.1 |
| 3 | `java/util/concurrent/CopyOnWriteArraySet` | guava-33.4.6-jre |
| 3 | `java/util/function/BooleanSupplier` | commons-lang3-3.14.0, guava-33.4.6-jre, tomlj-1.0.0 |
| 3 | `javax/crypto/Mac` | commons-codec-1.16.1, guava-33.4.6-jre |
| 3 | `javax/xml/datatype/XMLGregorianCalendar` | jackson-databind-2.16.1 |
| 3 | `javax/xml/namespace/QName` | jackson-databind-2.16.1 |
| 2 | `java/beans/PropertyDescriptor` | snakeyaml-2.0 |
| 2 | `java/io/CharConversionException` | jackson-core-2.16.1 |
| 2 | `java/io/Externalizable` | jackson-core-2.16.1, jackson-databind-2.16.1 |
| 2 | `java/io/InterruptedIOException` | commons-io-2.15.1 |
| 2 | `java/io/ObjectInput` | jackson-core-2.16.1, jackson-databind-2.16.1 |
| 2 | `java/io/ObjectOutput` | jackson-core-2.16.1, jackson-databind-2.16.1 |
| 2 | `java/lang/ClassValue` | guava-33.4.6-jre |
| 2 | `java/lang/SecurityManager` | jackson-databind-2.16.1 |
| 2 | `java/lang/ThreadDeath` | guava-33.4.6-jre, jackson-databind-2.16.1 |
| 2 | `java/lang/invoke/MethodHandle` | guava-33.4.6-jre |
| 2 | `java/lang/invoke/MethodType` | guava-33.4.6-jre |
| 2 | `java/lang/invoke/VarHandle` | guava-33.4.6-jre |
| 2 | `java/net/Inet4Address` | guava-33.4.6-jre |
| 2 | `java/net/Inet6Address` | guava-33.4.6-jre, jackson-databind-2.16.1 |
| 2 | `java/net/Proxy` | jsoup-1.15.3 |
| 2 | `java/nio/channels/FileChannel$MapMode` | commons-io-2.15.1, guava-33.4.6-jre |
| 2 | `java/nio/file/CopyOption` | commons-io-2.15.1 |
| 2 | `java/nio/file/FileSystemException` | guava-33.4.6-jre |
| 2 | `java/nio/file/FileSystems` | commons-io-2.15.1, guava-33.4.6-jre |
| 2 | `java/nio/file/FileVisitOption` | commons-io-2.15.1 |
| 2 | `java/nio/file/FileVisitor` | commons-io-2.15.1 |
| 2 | `java/nio/file/PathMatcher` | commons-io-2.15.1 |
| 2 | `java/nio/file/attribute/BasicFileAttributeView` | commons-io-2.15.1, guava-33.4.6-jre |
| 2 | `java/nio/file/spi/FileSystemProvider` | commons-io-2.15.1, jackson-databind-2.16.1 |
| 2 | `java/security/InvalidKeyException` | commons-codec-1.16.1, guava-33.4.6-jre |
| 2 | `java/security/Key` | guava-33.4.6-jre |
| 2 | `java/text/DateFormatSymbols` | commons-lang3-3.14.0 |
| 2 | `java/text/MessageFormat` | commons-io-2.15.1, commons-lang3-3.14.0 |
| 2 | `java/time/DateTimeException` | tomlj-1.0.0 |
| 2 | `java/time/ZoneOffset` | tomlj-1.0.0 |
| 2 | `java/time/chrono/ChronoZonedDateTime` | commons-io-2.15.1 |
| 2 | `java/util/AbstractMap$SimpleEntry` | jackson-databind-2.16.1 |
| 2 | `java/util/AbstractMap$SimpleImmutableEntry` | guava-33.4.6-jre |
| 2 | `java/util/OptionalDouble` | guava-33.4.6-jre |
| 2 | `java/util/OptionalInt` | guava-33.4.6-jre |
| 2 | `java/util/OptionalLong` | guava-33.4.6-jre |
| 2 | `java/util/PrimitiveIterator$OfDouble` | guava-33.4.6-jre |
| 2 | `java/util/PrimitiveIterator$OfInt` | guava-33.4.6-jre |
| 2 | `java/util/PrimitiveIterator$OfLong` | guava-33.4.6-jre |
| 2 | `java/util/concurrent/BlockingDeque` | guava-33.4.6-jre |
| 2 | `java/util/concurrent/ConcurrentNavigableMap` | gson-2.10, jackson-databind-2.16.1 |
| 2 | `java/util/concurrent/ConcurrentSkipListMap` | gson-2.10, jackson-databind-2.16.1 |
| 2 | `java/util/concurrent/atomic/LongAdder` | guava-33.4.6-jre |
| 2 | `java/util/concurrent/locks/StampedLock` | commons-lang3-3.14.0 |
| 2 | `java/util/function/BiPredicate` | guava-33.4.6-jre |
| 2 | `java/util/function/DoubleBinaryOperator` | guava-33.4.6-jre |
| 2 | `java/util/function/DoubleConsumer` | guava-33.4.6-jre |
| 2 | `java/util/function/DoubleUnaryOperator` | guava-33.4.6-jre |
| 2 | `java/util/function/IntConsumer` | guava-33.4.6-jre |
| 2 | `java/util/function/LongConsumer` | guava-33.4.6-jre |
| 2 | `java/util/function/LongSupplier` | commons-lang3-3.14.0, tomlj-1.0.0 |
| 2 | `java/util/zip/CRC32` | commons-io-2.15.1, guava-33.4.6-jre |
| 2 | `java/util/zip/GZIPInputStream` | jsoup-1.15.3 |
| 2 | `javax/crypto/spec/SecretKeySpec` | commons-codec-1.16.1, guava-33.4.6-jre |
| 2 | `javax/xml/XMLConstants` | jackson-databind-2.16.1 |
| 2 | `javax/xml/datatype/DatatypeFactory` | jackson-databind-2.16.1 |
| 2 | `javax/xml/datatype/Duration` | jackson-databind-2.16.1 |
| 2 | `javax/xml/parsers/DocumentBuilder` | jackson-databind-2.16.1, jsoup-1.15.3 |
| 2 | `javax/xml/parsers/DocumentBuilderFactory` | jackson-databind-2.16.1, jsoup-1.15.3 |
| 2 | `javax/xml/parsers/ParserConfigurationException` | jackson-databind-2.16.1, jsoup-1.15.3 |
| 2 | `javax/xml/transform/OutputKeys` | jackson-databind-2.16.1, jsoup-1.15.3 |
| 2 | `javax/xml/transform/Transformer` | jackson-databind-2.16.1, jsoup-1.15.3 |
| 2 | `javax/xml/transform/TransformerException` | jackson-databind-2.16.1, jsoup-1.15.3 |
| 2 | `javax/xml/transform/TransformerFactory` | jackson-databind-2.16.1, jsoup-1.15.3 |
| 2 | `javax/xml/transform/dom/DOMSource` | jackson-databind-2.16.1, jsoup-1.15.3 |
| 2 | `javax/xml/transform/stream/StreamResult` | jackson-databind-2.16.1, jsoup-1.15.3 |
| 1 | `java/beans/BeanInfo` | snakeyaml-2.0 |
| 1 | `java/beans/ConstructorProperties` | jackson-databind-2.16.1 |
| 1 | `java/beans/FeatureDescriptor` | snakeyaml-2.0 |
| 1 | `java/beans/IntrospectionException` | snakeyaml-2.0 |
| 1 | `java/beans/Introspector` | snakeyaml-2.0 |
| 1 | `java/beans/PropertyChangeSupport` | commons-lang3-3.14.0 |
| 1 | `java/beans/Transient` | jackson-databind-2.16.1 |
| 1 | `java/io/PushbackInputStream` | snakeyaml-2.0 |
| 1 | `java/io/SequenceInputStream` | commons-io-2.15.1 |
| 1 | `java/io/StreamCorruptedException` | commons-io-2.15.1 |
| 1 | `java/lang/BootstrapMethodError` | jackson-databind-2.16.1 |
| 1 | `java/lang/Character$UnicodeBlock` | antlr4-runtime-4.7.2 |
| 1 | `java/lang/ClassCircularityError` | jackson-databind-2.16.1 |
| 1 | `java/lang/ClassFormatError` | jackson-databind-2.16.1 |
| 1 | `java/lang/IllegalAccessError` | jackson-databind-2.16.1 |
| 1 | `java/lang/Process` | commons-io-2.15.1 |
| 1 | `java/lang/VerifyError` | jackson-databind-2.16.1 |
| 1 | `java/lang/invoke/MethodHandleProxies` | commons-lang3-3.14.0 |
| 1 | `java/lang/invoke/SerializedLambda` | commons-io-2.15.1 |
| 1 | `java/lang/reflect/AnnotatedType` | guava-33.4.6-jre |
| 1 | `java/net/IDN` | jsoup-1.15.3 |
| 1 | `java/net/NetworkInterface` | guava-33.4.6-jre |
| 1 | `java/net/Proxy$Type` | jsoup-1.15.3 |
| 1 | `java/net/SocketException` | guava-33.4.6-jre |
| 1 | `java/net/SocketTimeoutException` | jsoup-1.15.3 |
| 1 | `java/net/URLDecoder` | snakeyaml-2.0 |
| 1 | `java/net/URLEncoder` | jsoup-1.15.3 |
| 1 | `java/net/UnknownHostException` | guava-33.4.6-jre |

70 more not listed.

## Fields and methods the library's classes don't declare (50)

| Referring classes | Gap | Jars |
|---:|:---|:---|
| 16 | `java/util/List.stream()Ljava/util/stream/Stream;` | commons-codec-1.16.1, commons-io-2.15.1, commons-lang3-3.14.0, jackson-databind-2.16.1, tomlj-1.0.0 |
| 15 | `java/io/File.toPath()Ljava/nio/file/Path;` | commons-io-2.15.1 |
| 15 | `java/util/Set.spliterator()Ljava/util/Spliterator;` | guava-33.4.6-jre |
| 13 | `java/util/Collection.stream()Ljava/util/stream/Stream;` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 10 | `java/lang/Iterable.spliterator()Ljava/util/Spliterator;` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 10 | `java/util/Set.stream()Ljava/util/stream/Stream;` | commons-codec-1.16.1, commons-lang3-3.14.0, guava-33.4.6-jre, tomlj-1.0.0 |
| 8 | `java/util/Collection.spliterator()Ljava/util/Spliterator;` | guava-33.4.6-jre |
| 7 | `java/nio/charset/Charset.newEncoder()Ljava/nio/charset/CharsetEncoder;` | commons-io-2.15.1, guava-33.4.6-jre, jsoup-1.15.3 |
| 6 | `java/nio/charset/Charset.newDecoder()Ljava/nio/charset/CharsetDecoder;` | antlr4-runtime-4.7.2, commons-io-2.15.1, snakeyaml-2.0 |
| 5 | `java/lang/Class.getPackage()Ljava/lang/Package;` | commons-lang3-3.14.0, jackson-core-2.16.1, jackson-databind-2.16.1, snakeyaml-2.0 |
| 4 | `java/io/BufferedReader.lines()Ljava/util/stream/Stream;` | commons-io-2.15.1, guava-33.4.6-jre |
| 4 | `java/util/Arrays.stream([Ljava/lang/Object;)Ljava/util/stream/Stream;` | commons-io-2.15.1, tomlj-1.0.0 |
| 3 | `java/io/RandomAccessFile.getChannel()Ljava/nio/channels/FileChannel;` | commons-codec-1.16.1, commons-io-2.15.1, guava-33.4.6-jre |
| 3 | `java/io/Reader.read(Ljava/nio/CharBuffer;)I` | antlr4-runtime-4.7.2, commons-io-2.15.1 |
| 3 | `java/lang/Readable.read(Ljava/nio/CharBuffer;)I` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 3 | `java/net/URL.toURI()Ljava/net/URI;` | commons-io-2.15.1, guava-33.4.6-jre, jsoup-1.15.3 |
| 3 | `java/nio/charset/Charset.decode(Ljava/nio/ByteBuffer;)Ljava/nio/CharBuffer;` | commons-io-2.15.1, jsoup-1.15.3 |
| 2 | `java/io/File.toURI()Ljava/net/URI;` | commons-io-2.15.1, guava-33.4.6-jre |
| 2 | `java/lang/CharSequence.chars()Ljava/util/stream/IntStream;` | commons-codec-1.16.1, commons-io-2.15.1 |
| 2 | `java/lang/System.getSecurityManager()Ljava/lang/SecurityManager;` | jackson-databind-2.16.1 |
| 2 | `java/util/Collections.max(Ljava/util/Collection;)Ljava/lang/Object;` | antlr4-runtime-4.7.2, guava-33.4.6-jre |
| 2 | `java/util/List.spliterator()Ljava/util/Spliterator;` | guava-33.4.6-jre |
| 2 | `java/util/Set.parallelStream()Ljava/util/stream/Stream;` | guava-33.4.6-jre |
| 1 | `java/io/BufferedReader.read(Ljava/nio/CharBuffer;)I` | commons-io-2.15.1 |
| 1 | `java/io/File.<init>(Ljava/net/URI;)V` | guava-33.4.6-jre |
| 1 | `java/io/FileInputStream.getChannel()Ljava/nio/channels/FileChannel;` | guava-33.4.6-jre |
| 1 | `java/io/InputStreamReader.<init>(Ljava/io/InputStream;Ljava/nio/charset/CharsetDecoder;)V` | snakeyaml-2.0 |
| 1 | `java/io/OutputStreamWriter.<init>(Ljava/io/OutputStream;Ljava/nio/charset/CharsetEncoder;)V` | commons-io-2.15.1 |
| 1 | `java/lang/Runtime.exec([Ljava/lang/String;)Ljava/lang/Process;` | commons-io-2.15.1 |
| 1 | `java/lang/String.chars()Ljava/util/stream/IntStream;` | commons-io-2.15.1 |
| 1 | `java/lang/Thread.<init>(Ljava/lang/ThreadGroup;Ljava/lang/Runnable;Ljava/lang/String;)V` | guava-33.4.6-jre |
| 1 | `java/lang/Thread.getThreadGroup()Ljava/lang/ThreadGroup;` | commons-lang3-3.14.0 |
| 1 | `java/lang/reflect/Constructor.getAnnotatedParameterTypes()[Ljava/lang/reflect/AnnotatedType;` | guava-33.4.6-jre |
| 1 | `java/lang/reflect/Constructor.getAnnotatedReturnType()Ljava/lang/reflect/AnnotatedType;` | guava-33.4.6-jre |
| 1 | `java/lang/reflect/Method.getAnnotatedParameterTypes()[Ljava/lang/reflect/AnnotatedType;` | guava-33.4.6-jre |
| 1 | `java/lang/reflect/Method.getAnnotatedReturnType()Ljava/lang/reflect/AnnotatedType;` | guava-33.4.6-jre |
| 1 | `java/net/URL.openConnection(Ljava/net/Proxy;)Ljava/net/URLConnection;` | jsoup-1.15.3 |
| 1 | `java/net/URLConnection.getPermission()Ljava/security/Permission;` | commons-io-2.15.1 |
| 1 | `java/nio/charset/Charset.encode(Ljava/lang/String;)Ljava/nio/ByteBuffer;` | commons-io-2.15.1 |
| 1 | `java/util/Arrays.stream([DII)Ljava/util/stream/DoubleStream;` | guava-33.4.6-jre |
| 1 | `java/util/Arrays.stream([III)Ljava/util/stream/IntStream;` | guava-33.4.6-jre |
| 1 | `java/util/Arrays.stream([JII)Ljava/util/stream/LongStream;` | guava-33.4.6-jre |
| 1 | `java/util/BitSet.stream()Ljava/util/stream/IntStream;` | commons-lang3-3.14.0 |
| 1 | `java/util/Collection.parallelStream()Ljava/util/stream/Stream;` | guava-33.4.6-jre |
| 1 | `java/util/Collections.min(Ljava/util/Collection;)Ljava/lang/Object;` | antlr4-runtime-4.7.2 |
| 1 | `java/util/NavigableSet.parallelStream()Ljava/util/stream/Stream;` | guava-33.4.6-jre |
| 1 | `java/util/NavigableSet.spliterator()Ljava/util/Spliterator;` | guava-33.4.6-jre |
| 1 | `java/util/NavigableSet.stream()Ljava/util/stream/Stream;` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/ConcurrentHashMap.newKeySet()Ljava/util/concurrent/ConcurrentHashMap$KeySetView;` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/locks/Condition.awaitUntil(Ljava/util/Date;)Z` | guava-33.4.6-jre |

## Methods the library declares that the VM has no native of (65)

| Referring classes | Gap | Jars |
|---:|:---|:---|
| 15 | `java/util/Locale.getDefault()Ljava/util/Locale;` | antlr4-runtime-4.7.2, commons-io-2.15.1, commons-lang3-3.14.0, gson-2.10, jackson-databind-2.16.1 |
| 8 | `java/lang/Number.shortValue()S` | commons-lang3-3.14.0, gson-2.10, guava-33.4.6-jre, jackson-core-2.16.1, jackson-databind-2.16.1, snakeyaml-2.0 |
| 7 | `java/lang/Number.byteValue()B` | commons-lang3-3.14.0, gson-2.10, guava-33.4.6-jre, jackson-core-2.16.1, jackson-databind-2.16.1, snakeyaml-2.0 |
| 7 | `java/util/Collections.unmodifiableSortedSet(Ljava/util/SortedSet;)Ljava/util/SortedSet;` | guava-33.4.6-jre |
| 6 | `java/util/Locale.equals(Ljava/lang/Object;)Z` | commons-lang3-3.14.0, gson-2.10, jackson-databind-2.16.1 |
| 5 | `java/lang/Character.codePointAt(Ljava/lang/CharSequence;I)I` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 5 | `java/util/Arrays.setAll([Ljava/lang/Object;Ljava/util/function/IntFunction;)V` | commons-io-2.15.1, commons-lang3-3.14.0 |
| 5 | `java/util/concurrent/ConcurrentMap.computeIfAbsent(Ljava/lang/Object;Ljava/util/function/Function;)Ljava/lang/Object;` | commons-lang3-3.14.0 |
| 4 | `java/util/Collections.unmodifiableSortedMap(Ljava/util/SortedMap;)Ljava/util/SortedMap;` | commons-io-2.15.1, guava-33.4.6-jre |
| 4 | `java/util/Locale.<init>(Ljava/lang/String;)V` | commons-lang3-3.14.0, gson-2.10, jackson-annotations-2.16.1, jackson-databind-2.16.1 |
| 4 | `java/util/Locale.<init>(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)V` | commons-lang3-3.14.0, gson-2.10, jackson-databind-2.16.1 |
| 4 | `java/util/Locale.hashCode()I` | commons-lang3-3.14.0, jackson-annotations-2.16.1 |
| 3 | `java/util/Locale.<init>(Ljava/lang/String;Ljava/lang/String;)V` | commons-lang3-3.14.0, gson-2.10, jackson-databind-2.16.1 |
| 2 | `java/lang/Character.codePointAt([CI)I` | snakeyaml-2.0 |
| 2 | `java/lang/Character.codePointCount(Ljava/lang/CharSequence;II)I` | commons-lang3-3.14.0 |
| 2 | `java/lang/Character.toChars(I[CI)I` | antlr4-runtime-4.7.2, snakeyaml-2.0 |
| 2 | `java/lang/InheritableThreadLocal.<init>()V` | commons-io-2.15.1 |
| 2 | `java/lang/Long.decode(Ljava/lang/String;)Ljava/lang/Long;` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 2 | `java/lang/ref/ReferenceQueue.remove()Ljava/lang/ref/Reference;` | commons-io-2.15.1, guava-33.4.6-jre |
| 2 | `java/net/URLConnection.getContentType()Ljava/lang/String;` | commons-io-2.15.1 |
| 1 | `java/lang/Character.codePointCount([CII)I` | snakeyaml-2.0 |
| 1 | `java/lang/Character.isUnicodeIdentifierPart(I)Z` | antlr4-runtime-4.7.2 |
| 1 | `java/lang/Character.isUnicodeIdentifierStart(I)Z` | antlr4-runtime-4.7.2 |
| 1 | `java/lang/Runtime.addShutdownHook(Ljava/lang/Thread;)V` | guava-33.4.6-jre |
| 1 | `java/lang/Short.decode(Ljava/lang/String;)Ljava/lang/Short;` | guava-33.4.6-jre |
| 1 | `java/net/URLConnection.addRequestProperty(Ljava/lang/String;Ljava/lang/String;)V` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.getAllowUserInteraction()Z` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.getContent()Ljava/lang/Object;` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.getContent([Ljava/lang/Class;)Ljava/lang/Object;` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.getContentEncoding()Ljava/lang/String;` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.getDate()J` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.getExpiration()J` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.getHeaderField(I)Ljava/lang/String;` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.getHeaderField(Ljava/lang/String;)Ljava/lang/String;` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.getHeaderFieldDate(Ljava/lang/String;J)J` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.getHeaderFieldInt(Ljava/lang/String;I)I` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.getHeaderFieldKey(I)Ljava/lang/String;` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.getHeaderFieldLong(Ljava/lang/String;J)J` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.getHeaderFields()Ljava/util/Map;` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.getIfModifiedSince()J` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.getLastModified()J` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.getOutputStream()Ljava/io/OutputStream;` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.getRequestProperties()Ljava/util/Map;` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.getRequestProperty(Ljava/lang/String;)Ljava/lang/String;` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.setAllowUserInteraction(Z)V` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.setIfModifiedSince(J)V` | commons-io-2.15.1 |
| 1 | `java/net/URLConnection.setRequestProperty(Ljava/lang/String;Ljava/lang/String;)V` | commons-io-2.15.1 |
| 1 | `java/util/AbstractQueue.remove()Ljava/lang/Object;` | guava-33.4.6-jre |
| 1 | `java/util/Arrays.compareUnsigned([B[B)I` | guava-33.4.6-jre |
| 1 | `java/util/Arrays.copyOfRange([Ljava/lang/Object;IILjava/lang/Class;)[Ljava/lang/Object;` | guava-33.4.6-jre |
| 1 | `java/util/Collections.enumeration(Ljava/util/Collection;)Ljava/util/Enumeration;` | commons-io-2.15.1 |
| 1 | `java/util/Locale.getAvailableLocales()[Ljava/util/Locale;` | commons-lang3-3.14.0 |
| 1 | `java/util/Locale.getCountry()Ljava/lang/String;` | commons-lang3-3.14.0 |
| 1 | `java/util/Locale.getLanguage()Ljava/lang/String;` | commons-lang3-3.14.0 |
| 1 | `java/util/Locale.getVariant()Ljava/lang/String;` | commons-lang3-3.14.0 |
| 1 | `java/util/Locale.toLanguageTag()Ljava/lang/String;` | commons-lang3-3.14.0 |
| 1 | `java/util/Locale.toString()Ljava/lang/String;` | gson-2.10 |
| 1 | `java/util/concurrent/TimeUnit.timedJoin(Ljava/lang/Thread;J)V` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/TimeUnit.timedWait(Ljava/lang/Object;J)V` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/atomic/AtomicIntegerFieldUpdater.decrementAndGet(Ljava/lang/Object;)I` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/atomic/AtomicLongFieldUpdater.getAndSet(Ljava/lang/Object;J)J` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/atomic/AtomicReferenceFieldUpdater.getAndSet(Ljava/lang/Object;Ljava/lang/Object;)Ljava/lang/Object;` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/locks/ReentrantLock.hasQueuedThread(Ljava/lang/Thread;)Z` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/locks/ReentrantReadWriteLock$ReadLock.<init>(Ljava/util/concurrent/locks/ReentrantReadWriteLock;)V` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/locks/ReentrantReadWriteLock$WriteLock.<init>(Ljava/util/concurrent/locks/ReentrantReadWriteLock;)V` | guava-33.4.6-jre |
