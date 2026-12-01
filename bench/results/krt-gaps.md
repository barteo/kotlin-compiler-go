# What jars use of the JDK that kc's runtime library lacks

`go run ./tools/krtscan` writes this report from the constant pools of the jars' classes. Each gap is ranked by how many of the jars' classes refer to it. A class that refers to a gap may never run that reference, so this is everything the jars could reach, not what a program does reach. A method reference resolves as the JVM resolves it, to the class that declares the method, but a virtual call runs the receiver's override, so a missing native of a method that subclasses override (`Number.shortValue()`) may never run. `bench/interp-jars.sh scan` refreshes this file.

| Jar | Classes | Missing classes | Missing members | Missing natives |
|:---|---:|---:|---:|---:|
| antlr4-runtime-4.7.2.jar | 220 | 11 | 18 | 2 |
| commons-codec-1.16.1.jar | 109 | 5 | 15 | 4 |
| commons-io-2.15.1.jar | 338 | 68 | 80 | 42 |
| commons-lang3-3.14.0.jar | 403 | 27 | 24 | 12 |
| failureaccess-1.0.3.jar | 2 | 0 | 0 | 0 |
| gson-2.10.jar | 217 | 0 | 0 | 6 |
| guava-33.4.6-jre.jar | 1968 | 88 | 107 | 45 |
| jackson-annotations-2.16.1.jar | 73 | 0 | 0 | 0 |
| jackson-core-2.16.1.jar | 207 | 3 | 7 | 6 |
| jackson-databind-2.16.1.jar | 778 | 23 | 16 | 13 |
| jsoup-1.15.3.jar | 266 | 27 | 9 | 2 |
| snakeyaml-2.0.jar | 231 | 2 | 4 | 0 |
| tomlj-1.0.0.jar | 96 | 10 | 12 | 2 |

## JDK classes the library doesn't have (183)

| Referring classes | Gap | Jars |
|---:|:---|:---|
| 54 | `java/util/Spliterator` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 45 | `java/nio/file/Path` | antlr4-runtime-4.7.2, commons-codec-1.16.1, commons-io-2.15.1, guava-33.4.6-jre, jackson-databind-2.16.1 |
| 37 | `java/nio/file/Files` | antlr4-runtime-4.7.2, commons-codec-1.16.1, commons-io-2.15.1, guava-33.4.6-jre |
| 31 | `java/util/Spliterators` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 22 | `java/util/stream/Collectors` | commons-codec-1.16.1, commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre, jackson-databind-2.16.1, tomlj-1.0.0 |
| 19 | `java/time/Duration` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 18 | `java/nio/file/FileVisitResult` | commons-io-2.15.1 |
| 17 | `java/nio/CharBuffer` | antlr4-runtime-4.7.2, commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre, jsoup-1.15.3, snakeyaml-2.0 |
| 17 | `java/nio/file/LinkOption` | commons-io-2.15.1, guava-33.4.6-jre |
| 14 | `java/nio/file/OpenOption` | antlr4-runtime-4.7.2, commons-io-2.15.1, guava-33.4.6-jre |
| 11 | `java/nio/ByteOrder` | commons-io-2.15.1, guava-33.4.6-jre |
| 11 | `java/util/stream/Collector` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 11 | `java/util/stream/Collector$Characteristics` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 10 | `java/nio/file/attribute/BasicFileAttributes` | commons-io-2.15.1, guava-33.4.6-jre |
| 9 | `java/util/Spliterator$OfInt` | guava-33.4.6-jre |
| 8 | `java/nio/channels/FileChannel` | commons-codec-1.16.1, commons-io-2.15.1, guava-33.4.6-jre |
| 8 | `java/nio/file/attribute/FileTime` | commons-io-2.15.1, guava-33.4.6-jre |
| 8 | `java/util/Spliterator$OfDouble` | guava-33.4.6-jre |
| 8 | `java/util/Spliterator$OfLong` | guava-33.4.6-jre |
| 7 | `java/nio/file/attribute/FileAttribute` | commons-io-2.15.1, guava-33.4.6-jre |
| 7 | `java/time/Instant` | commons-io-2.15.1, commons-lang3-3.14.0 |
| 7 | `java/util/Spliterators$AbstractSpliterator` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 7 | `java/util/stream/StreamSupport` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 6 | `java/nio/file/Paths` | antlr4-runtime-4.7.2, commons-io-2.15.1, guava-33.4.6-jre, jackson-databind-2.16.1 |
| 6 | `java/time/LocalTime` | commons-io-2.15.1, tomlj-1.0.0 |
| 5 | `java/lang/invoke/MethodHandles` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 5 | `java/lang/ref/PhantomReference` | commons-io-2.15.1, guava-33.4.6-jre |
| 5 | `java/nio/charset/CoderResult` | antlr4-runtime-4.7.2, commons-io-2.15.1, guava-33.4.6-jre |
| 5 | `java/time/LocalDate` | tomlj-1.0.0 |
| 5 | `java/time/OffsetDateTime` | commons-io-2.15.1, tomlj-1.0.0 |
| 5 | `java/util/function/ObjIntConsumer` | guava-33.4.6-jre |
| 4 | `java/io/FilterReader` | commons-io-2.15.1 |
| 4 | `java/io/FilterWriter` | commons-io-2.15.1 |
| 4 | `java/lang/invoke/MethodHandles$Lookup` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 4 | `java/net/HttpURLConnection` | commons-io-2.15.1, jsoup-1.15.3 |
| 4 | `java/nio/channels/Channels` | antlr4-runtime-4.7.2, commons-io-2.15.1, guava-33.4.6-jre, jackson-core-2.16.1 |
| 4 | `java/nio/channels/SeekableByteChannel` | commons-io-2.15.1, guava-33.4.6-jre |
| 4 | `java/nio/file/DirectoryStream` | commons-io-2.15.1, guava-33.4.6-jre |
| 4 | `java/nio/file/StandardOpenOption` | commons-io-2.15.1 |
| 4 | `java/time/LocalDateTime` | tomlj-1.0.0 |
| 4 | `java/util/PrimitiveIterator` | guava-33.4.6-jre |
| 4 | `java/util/Scanner` | commons-codec-1.16.1 |
| 4 | `java/util/Spliterator$OfPrimitive` | guava-33.4.6-jre |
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
| 3 | `java/util/concurrent/CopyOnWriteArraySet` | guava-33.4.6-jre |
| 3 | `java/util/function/BooleanSupplier` | commons-lang3-3.14.0, guava-33.4.6-jre, tomlj-1.0.0 |
| 3 | `javax/xml/datatype/XMLGregorianCalendar` | jackson-databind-2.16.1 |
| 3 | `javax/xml/namespace/QName` | jackson-databind-2.16.1 |
| 2 | `java/io/InterruptedIOException` | commons-io-2.15.1 |
| 2 | `java/lang/ClassValue` | guava-33.4.6-jre |
| 2 | `java/lang/invoke/MethodHandle` | guava-33.4.6-jre |
| 2 | `java/lang/invoke/MethodType` | guava-33.4.6-jre |
| 2 | `java/lang/invoke/VarHandle` | guava-33.4.6-jre |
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
| 2 | `java/text/DateFormatSymbols` | commons-lang3-3.14.0 |
| 2 | `java/text/MessageFormat` | commons-io-2.15.1, commons-lang3-3.14.0 |
| 2 | `java/time/DateTimeException` | tomlj-1.0.0 |
| 2 | `java/time/ZoneOffset` | tomlj-1.0.0 |
| 2 | `java/time/chrono/ChronoZonedDateTime` | commons-io-2.15.1 |
| 2 | `java/util/OptionalDouble` | guava-33.4.6-jre |
| 2 | `java/util/OptionalInt` | guava-33.4.6-jre |
| 2 | `java/util/OptionalLong` | guava-33.4.6-jre |
| 2 | `java/util/PrimitiveIterator$OfDouble` | guava-33.4.6-jre |
| 2 | `java/util/PrimitiveIterator$OfInt` | guava-33.4.6-jre |
| 2 | `java/util/PrimitiveIterator$OfLong` | guava-33.4.6-jre |
| 2 | `java/util/concurrent/BlockingDeque` | guava-33.4.6-jre |
| 2 | `java/util/concurrent/atomic/LongAdder` | guava-33.4.6-jre |
| 2 | `java/util/concurrent/locks/StampedLock` | commons-lang3-3.14.0 |
| 2 | `java/util/function/BiPredicate` | guava-33.4.6-jre |
| 2 | `java/util/function/DoubleBinaryOperator` | guava-33.4.6-jre |
| 2 | `java/util/function/DoubleConsumer` | guava-33.4.6-jre |
| 2 | `java/util/function/DoubleUnaryOperator` | guava-33.4.6-jre |
| 2 | `java/util/function/IntConsumer` | guava-33.4.6-jre |
| 2 | `java/util/function/LongConsumer` | guava-33.4.6-jre |
| 2 | `java/util/function/LongSupplier` | commons-lang3-3.14.0, tomlj-1.0.0 |
| 2 | `java/util/zip/GZIPInputStream` | jsoup-1.15.3 |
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
| 1 | `java/beans/PropertyChangeSupport` | commons-lang3-3.14.0 |
| 1 | `java/io/SequenceInputStream` | commons-io-2.15.1 |
| 1 | `java/io/StreamCorruptedException` | commons-io-2.15.1 |
| 1 | `java/lang/Character$UnicodeBlock` | antlr4-runtime-4.7.2 |
| 1 | `java/lang/Process` | commons-io-2.15.1 |
| 1 | `java/lang/invoke/MethodHandleProxies` | commons-lang3-3.14.0 |
| 1 | `java/lang/invoke/SerializedLambda` | commons-io-2.15.1 |
| 1 | `java/lang/reflect/AnnotatedType` | guava-33.4.6-jre |
| 1 | `java/net/IDN` | jsoup-1.15.3 |
| 1 | `java/net/NetworkInterface` | guava-33.4.6-jre |
| 1 | `java/net/Proxy$Type` | jsoup-1.15.3 |
| 1 | `java/net/SocketException` | guava-33.4.6-jre |
| 1 | `java/net/SocketTimeoutException` | jsoup-1.15.3 |
| 1 | `java/nio/file/AccessDeniedException` | commons-io-2.15.1 |
| 1 | `java/nio/file/DirectoryIteratorException` | guava-33.4.6-jre |
| 1 | `java/nio/file/FileAlreadyExistsException` | guava-33.4.6-jre |
| 1 | `java/nio/file/FileStore` | commons-io-2.15.1 |
| 1 | `java/nio/file/FileSystemNotFoundException` | jackson-databind-2.16.1 |
| 1 | `java/nio/file/SecureDirectoryStream` | guava-33.4.6-jre |
| 1 | `java/nio/file/SimpleFileVisitor` | commons-io-2.15.1 |
| 1 | `java/nio/file/StandardCopyOption` | commons-io-2.15.1 |
| 1 | `java/nio/file/attribute/AclEntry` | guava-33.4.6-jre |
| 1 | `java/nio/file/attribute/AclEntry$Builder` | guava-33.4.6-jre |
| 1 | `java/nio/file/attribute/AclEntryFlag` | guava-33.4.6-jre |
| 1 | `java/nio/file/attribute/AclEntryPermission` | guava-33.4.6-jre |
| 1 | `java/nio/file/attribute/AclEntryType` | guava-33.4.6-jre |
| 1 | `java/nio/file/attribute/AclFileAttributeView` | commons-io-2.15.1 |
| 1 | `java/nio/file/attribute/DosFileAttributeView` | commons-io-2.15.1 |
| 1 | `java/nio/file/attribute/DosFileAttributes` | commons-io-2.15.1 |
| 1 | `java/nio/file/attribute/PosixFileAttributeView` | commons-io-2.15.1 |
| 1 | `java/nio/file/attribute/PosixFileAttributes` | commons-io-2.15.1 |
| 1 | `java/nio/file/attribute/PosixFilePermission` | commons-io-2.15.1 |
| 1 | `java/nio/file/attribute/PosixFilePermissions` | guava-33.4.6-jre |
| 1 | `java/nio/file/attribute/UserPrincipal` | commons-io-2.15.1 |
| 1 | `java/nio/file/attribute/UserPrincipalLookupService` | guava-33.4.6-jre |
| 1 | `java/security/AccessControlException` | guava-33.4.6-jre |
| 1 | `java/text/DecimalFormat` | jackson-databind-2.16.1 |
| 1 | `java/text/Normalizer` | commons-lang3-3.14.0 |
| 1 | `java/text/Normalizer$Form` | commons-lang3-3.14.0 |
| 1 | `java/text/NumberFormat` | snakeyaml-2.0 |
| 1 | `java/time/OffsetTime` | commons-io-2.15.1 |
| 1 | `java/time/ZoneId` | commons-io-2.15.1 |
| 1 | `java/time/chrono/ChronoLocalDate` | commons-io-2.15.1 |
| 1 | `java/time/chrono/ChronoLocalDateTime` | commons-io-2.15.1 |
| 1 | `java/time/temporal/ChronoUnit` | commons-lang3-3.14.0 |
| 1 | `java/util/FormattableFlags` | commons-lang3-3.14.0 |
| 1 | `java/util/Formatter` | commons-lang3-3.14.0 |
| 1 | `java/util/Locale$Builder` | jackson-databind-2.16.1 |
| 1 | `java/util/concurrent/ConcurrentHashMap$KeySetView` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/LinkedBlockingDeque` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/PriorityBlockingQueue` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/SynchronousQueue` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/locks/AbstractOwnableSynchronizer` | guava-33.4.6-jre |
| 1 | `java/util/function/DoubleSupplier` | tomlj-1.0.0 |
| 1 | `java/util/function/IntPredicate` | commons-io-2.15.1 |
| 1 | `java/util/function/IntSupplier` | commons-lang3-3.14.0 |
| 1 | `java/util/function/IntUnaryOperator` | commons-io-2.15.1 |
| 1 | `java/util/function/LongBinaryOperator` | guava-33.4.6-jre |
| 1 | `java/util/function/LongUnaryOperator` | guava-33.4.6-jre |
| 1 | `java/util/jar/Attributes` | guava-33.4.6-jre |
| 1 | `java/util/jar/Attributes$Name` | guava-33.4.6-jre |
| 1 | `java/util/jar/JarEntry` | guava-33.4.6-jre |
| 1 | `java/util/jar/JarFile` | guava-33.4.6-jre |
| 1 | `java/util/jar/Manifest` | guava-33.4.6-jre |
| 1 | `java/util/zip/CheckedInputStream` | commons-io-2.15.1 |
| 1 | `java/util/zip/Inflater` | jsoup-1.15.3 |
| 1 | `java/util/zip/InflaterInputStream` | jsoup-1.15.3 |
| 1 | `javax/net/ssl/HttpsURLConnection` | jsoup-1.15.3 |
| 1 | `javax/xml/datatype/DatatypeConfigurationException` | jackson-databind-2.16.1 |
| 1 | `javax/xml/transform/TransformerConfigurationException` | jackson-databind-2.16.1 |
| 1 | `javax/xml/xpath/XPath` | jsoup-1.15.3 |
| 1 | `javax/xml/xpath/XPathConstants` | jsoup-1.15.3 |
| 1 | `javax/xml/xpath/XPathException` | jsoup-1.15.3 |
| 1 | `javax/xml/xpath/XPathExpression` | jsoup-1.15.3 |
| 1 | `javax/xml/xpath/XPathExpressionException` | jsoup-1.15.3 |
| 1 | `javax/xml/xpath/XPathFactory` | jsoup-1.15.3 |
| 1 | `javax/xml/xpath/XPathFactoryConfigurationException` | jsoup-1.15.3 |

## Fields and methods the library's classes don't declare (172)

| Referring classes | Gap | Jars |
|---:|:---|:---|
| 26 | `java/nio/ByteBuffer.remaining()I` | antlr4-runtime-4.7.2, commons-codec-1.16.1, commons-io-2.15.1, guava-33.4.6-jre, jackson-core-2.16.1, jackson-databind-2.16.1, jsoup-1.15.3 |
| 26 | `java/util/stream/Stream.filter(Ljava/util/function/Predicate;)Ljava/util/stream/Stream;` | commons-codec-1.16.1, commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre, tomlj-1.0.0 |
| 26 | `java/util/stream/Stream.of([Ljava/lang/Object;)Ljava/util/stream/Stream;` | commons-io-2.15.1, commons-lang3-3.14.0 |
| 25 | `java/util/stream/Stream.collect(Ljava/util/stream/Collector;)Ljava/lang/Object;` | commons-codec-1.16.1, commons-io-2.15.1, commons-lang3-3.14.0, jackson-databind-2.16.1, tomlj-1.0.0 |
| 22 | `java/util/stream/Stream.map(Ljava/util/function/Function;)Ljava/util/stream/Stream;` | commons-codec-1.16.1, commons-io-2.15.1, commons-lang3-3.14.0, jackson-databind-2.16.1, tomlj-1.0.0 |
| 21 | `java/nio/ByteBuffer.allocate(I)Ljava/nio/ByteBuffer;` | antlr4-runtime-4.7.2, commons-codec-1.16.1, commons-io-2.15.1, guava-33.4.6-jre, jsoup-1.15.3, snakeyaml-2.0 |
| 16 | `java/util/stream/Stream.anyMatch(Ljava/util/function/Predicate;)Z` | commons-io-2.15.1, commons-lang3-3.14.0 |
| 16 | `java/util/stream/Stream.forEach(Ljava/util/function/Consumer;)V` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 15 | `java/io/File.toPath()Ljava/nio/file/Path;` | commons-io-2.15.1 |
| 15 | `java/nio/ByteBuffer.array()[B` | antlr4-runtime-4.7.2, commons-codec-1.16.1, commons-io-2.15.1, guava-33.4.6-jre, jackson-databind-2.16.1, jsoup-1.15.3 |
| 15 | `java/util/Set.spliterator()Ljava/util/Spliterator;` | guava-33.4.6-jre |
| 13 | `java/nio/ByteBuffer.get()B` | antlr4-runtime-4.7.2, commons-io-2.15.1, guava-33.4.6-jre, jackson-databind-2.16.1 |
| 13 | `java/nio/ByteBuffer.position()I` | antlr4-runtime-4.7.2, commons-io-2.15.1, guava-33.4.6-jre, jackson-core-2.16.1, jackson-databind-2.16.1 |
| 11 | `java/nio/ByteBuffer.hasRemaining()Z` | antlr4-runtime-4.7.2, commons-io-2.15.1, guava-33.4.6-jre, jackson-databind-2.16.1 |
| 11 | `java/util/stream/Stream.findFirst()Ljava/util/Optional;` | commons-io-2.15.1, commons-lang3-3.14.0 |
| 10 | `java/lang/Iterable.spliterator()Ljava/util/Spliterator;` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 10 | `java/nio/ByteBuffer.wrap([B)Ljava/nio/ByteBuffer;` | commons-codec-1.16.1, commons-io-2.15.1, guava-33.4.6-jre, jackson-core-2.16.1, jackson-databind-2.16.1, jsoup-1.15.3 |
| 9 | `java/nio/ByteBuffer.flip()Ljava/nio/Buffer;` | antlr4-runtime-4.7.2, commons-codec-1.16.1, commons-io-2.15.1 |
| 8 | `java/nio/ByteBuffer.get([BII)Ljava/nio/ByteBuffer;` | commons-io-2.15.1, guava-33.4.6-jre, jackson-databind-2.16.1 |
| 8 | `java/nio/ByteBuffer.position(I)Ljava/nio/Buffer;` | antlr4-runtime-4.7.2, commons-codec-1.16.1, commons-io-2.15.1 |
| 8 | `java/util/Collection.spliterator()Ljava/util/Spliterator;` | guava-33.4.6-jre |
| 7 | `java/nio/ByteBuffer.order(Ljava/nio/ByteOrder;)Ljava/nio/ByteBuffer;` | guava-33.4.6-jre |
| 6 | `java/nio/ByteBuffer.put(B)Ljava/nio/ByteBuffer;` | commons-codec-1.16.1, commons-io-2.15.1, guava-33.4.6-jre, jackson-databind-2.16.1, snakeyaml-2.0 |
| 6 | `java/util/stream/Stream.allMatch(Ljava/util/function/Predicate;)Z` | commons-io-2.15.1, commons-lang3-3.14.0 |
| 6 | `java/util/stream/Stream.empty()Ljava/util/stream/Stream;` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 6 | `java/util/stream/Stream.flatMap(Ljava/util/function/Function;)Ljava/util/stream/Stream;` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre, tomlj-1.0.0 |
| 5 | `java/nio/ByteBuffer.arrayOffset()I` | antlr4-runtime-4.7.2, guava-33.4.6-jre, jackson-databind-2.16.1 |
| 5 | `java/nio/ByteBuffer.compact()Ljava/nio/ByteBuffer;` | antlr4-runtime-4.7.2, commons-io-2.15.1, guava-33.4.6-jre |
| 5 | `java/nio/ByteBuffer.limit()I` | guava-33.4.6-jre, jackson-core-2.16.1, jackson-databind-2.16.1 |
| 5 | `java/nio/ByteBuffer.putLong(J)Ljava/nio/ByteBuffer;` | guava-33.4.6-jre |
| 5 | `java/util/stream/Stream.iterator()Ljava/util/Iterator;` | commons-io-2.15.1, guava-33.4.6-jre, tomlj-1.0.0 |
| 5 | `java/util/stream/Stream.limit(J)Ljava/util/stream/Stream;` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 4 | `java/nio/Buffer.limit(I)Ljava/nio/Buffer;` | commons-io-2.15.1, guava-33.4.6-jre |
| 4 | `java/nio/ByteBuffer.clear()Ljava/nio/Buffer;` | commons-codec-1.16.1, commons-io-2.15.1 |
| 4 | `java/nio/ByteBuffer.getLong()J` | guava-33.4.6-jre |
| 4 | `java/nio/ByteBuffer.hasArray()Z` | commons-codec-1.16.1, guava-33.4.6-jre, jackson-databind-2.16.1 |
| 4 | `java/util/stream/Stream.forEachOrdered(Ljava/util/function/Consumer;)V` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 4 | `java/util/stream/Stream.sorted()Ljava/util/stream/Stream;` | commons-io-2.15.1, tomlj-1.0.0 |
| 4 | `java/util/stream/Stream.spliterator()Ljava/util/Spliterator;` | guava-33.4.6-jre |
| 4 | `java/util/stream/Stream.toArray(Ljava/util/function/IntFunction;)[Ljava/lang/Object;` | commons-io-2.15.1, commons-lang3-3.14.0 |
| 3 | `java/io/RandomAccessFile.getChannel()Ljava/nio/channels/FileChannel;` | commons-codec-1.16.1, commons-io-2.15.1, guava-33.4.6-jre |
| 3 | `java/io/Reader.read(Ljava/nio/CharBuffer;)I` | antlr4-runtime-4.7.2, commons-io-2.15.1 |
| 3 | `java/lang/Readable.read(Ljava/nio/CharBuffer;)I` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 3 | `java/nio/Buffer.clear()Ljava/nio/Buffer;` | guava-33.4.6-jre |
| 3 | `java/nio/Buffer.flip()Ljava/nio/Buffer;` | guava-33.4.6-jre |
| 3 | `java/nio/Buffer.position(I)Ljava/nio/Buffer;` | guava-33.4.6-jre |
| 3 | `java/nio/ByteBuffer.get(I)B` | antlr4-runtime-4.7.2, guava-33.4.6-jre, jackson-core-2.16.1 |
| 3 | `java/nio/ByteBuffer.limit(I)Ljava/nio/Buffer;` | commons-io-2.15.1 |
| 3 | `java/nio/ByteBuffer.put([BII)Ljava/nio/ByteBuffer;` | commons-io-2.15.1, jackson-core-2.16.1, jackson-databind-2.16.1 |
| 3 | `java/nio/ByteBuffer.putChar(C)Ljava/nio/ByteBuffer;` | guava-33.4.6-jre |
| 3 | `java/nio/ByteBuffer.putInt(I)Ljava/nio/ByteBuffer;` | guava-33.4.6-jre |
| 3 | `java/nio/ByteBuffer.putShort(S)Ljava/nio/ByteBuffer;` | guava-33.4.6-jre |
| 3 | `java/nio/ByteBuffer.wrap([BII)Ljava/nio/ByteBuffer;` | commons-io-2.15.1, guava-33.4.6-jre |
| 3 | `java/nio/charset/Charset.decode(Ljava/nio/ByteBuffer;)Ljava/nio/CharBuffer;` | commons-io-2.15.1, jsoup-1.15.3 |
| 3 | `java/nio/charset/CharsetEncoder.encode(Ljava/nio/CharBuffer;Ljava/nio/ByteBuffer;Z)Ljava/nio/charset/CoderResult;` | commons-io-2.15.1, guava-33.4.6-jre |
| 3 | `java/util/stream/IntStream.spliterator()Ljava/util/Spliterator$OfInt;` | guava-33.4.6-jre |
| 3 | `java/util/stream/Stream.collect(Ljava/util/function/Supplier;Ljava/util/function/BiConsumer;Ljava/util/function/BiConsumer;)Ljava/lang/Object;` | commons-io-2.15.1, commons-lang3-3.14.0 |
| 3 | `java/util/stream/Stream.of(Ljava/lang/Object;)Ljava/util/stream/Stream;` | commons-io-2.15.1, guava-33.4.6-jre, tomlj-1.0.0 |
| 3 | `java/util/stream/Stream.reduce(Ljava/lang/Object;Ljava/util/function/BinaryOperator;)Ljava/lang/Object;` | commons-io-2.15.1, commons-lang3-3.14.0 |
| 3 | `java/util/stream/Stream.skip(J)Ljava/util/stream/Stream;` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 3 | `sun/misc/Unsafe.getLong(Ljava/lang/Object;J)J` | guava-33.4.6-jre |
| 3 | `sun/misc/Unsafe.getUnsafe()Lsun/misc/Unsafe;` | guava-33.4.6-jre |
| 2 | `java/nio/Buffer.mark()Ljava/nio/Buffer;` | guava-33.4.6-jre, jsoup-1.15.3 |
| 2 | `java/nio/Buffer.rewind()Ljava/nio/Buffer;` | jsoup-1.15.3 |
| 2 | `java/nio/ByteBuffer.allocateDirect(I)Ljava/nio/ByteBuffer;` | commons-io-2.15.1 |
| 2 | `java/nio/ByteBuffer.asReadOnlyBuffer()Ljava/nio/ByteBuffer;` | commons-io-2.15.1, jackson-databind-2.16.1 |
| 2 | `java/nio/ByteBuffer.capacity()I` | antlr4-runtime-4.7.2, guava-33.4.6-jre |
| 2 | `java/nio/ByteBuffer.get([B)Ljava/nio/ByteBuffer;` | commons-codec-1.16.1, jsoup-1.15.3 |
| 2 | `java/nio/ByteBuffer.getDouble()D` | guava-33.4.6-jre |
| 2 | `java/nio/ByteBuffer.getInt()I` | guava-33.4.6-jre |
| 2 | `java/nio/ByteBuffer.isDirect()Z` | commons-io-2.15.1 |
| 2 | `java/nio/ByteBuffer.order()Ljava/nio/ByteOrder;` | guava-33.4.6-jre |
| 2 | `java/nio/ByteBuffer.put(Ljava/nio/ByteBuffer;)Ljava/nio/ByteBuffer;` | antlr4-runtime-4.7.2, guava-33.4.6-jre |
| 2 | `java/nio/ByteBuffer.putDouble(D)Ljava/nio/ByteBuffer;` | guava-33.4.6-jre |
| 2 | `java/nio/charset/CharsetDecoder.decode(Ljava/nio/ByteBuffer;Ljava/nio/CharBuffer;Z)Ljava/nio/charset/CoderResult;` | antlr4-runtime-4.7.2, commons-io-2.15.1 |
| 2 | `java/nio/charset/CharsetEncoder.flush(Ljava/nio/ByteBuffer;)Ljava/nio/charset/CoderResult;` | commons-io-2.15.1, guava-33.4.6-jre |
| 2 | `java/util/Collections.max(Ljava/util/Collection;)Ljava/lang/Object;` | antlr4-runtime-4.7.2, guava-33.4.6-jre |
| 2 | `java/util/List.spliterator()Ljava/util/Spliterator;` | guava-33.4.6-jre |
| 2 | `java/util/stream/DoubleStream.collect(Ljava/util/function/Supplier;Ljava/util/function/ObjDoubleConsumer;Ljava/util/function/BiConsumer;)Ljava/lang/Object;` | guava-33.4.6-jre |
| 2 | `java/util/stream/DoubleStream.spliterator()Ljava/util/Spliterator$OfDouble;` | guava-33.4.6-jre |
| 2 | `java/util/stream/IntStream.boxed()Ljava/util/stream/Stream;` | guava-33.4.6-jre, tomlj-1.0.0 |
| 2 | `java/util/stream/IntStream.collect(Ljava/util/function/Supplier;Ljava/util/function/ObjIntConsumer;Ljava/util/function/BiConsumer;)Ljava/lang/Object;` | guava-33.4.6-jre |
| 2 | `java/util/stream/IntStream.range(II)Ljava/util/stream/IntStream;` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 2 | `java/util/stream/IntStream.rangeClosed(II)Ljava/util/stream/IntStream;` | commons-lang3-3.14.0, tomlj-1.0.0 |
| 2 | `java/util/stream/IntStream.toArray()[I` | commons-io-2.15.1, guava-33.4.6-jre |
| 2 | `java/util/stream/LongStream.collect(Ljava/util/function/Supplier;Ljava/util/function/ObjLongConsumer;Ljava/util/function/BiConsumer;)Ljava/lang/Object;` | guava-33.4.6-jre |
| 2 | `java/util/stream/LongStream.spliterator()Ljava/util/Spliterator$OfLong;` | guava-33.4.6-jre |
| 2 | `java/util/stream/Stream.concat(Ljava/util/stream/Stream;Ljava/util/stream/Stream;)Ljava/util/stream/Stream;` | guava-33.4.6-jre, tomlj-1.0.0 |
| 2 | `java/util/stream/Stream.distinct()Ljava/util/stream/Stream;` | commons-io-2.15.1, tomlj-1.0.0 |
| 2 | `java/util/stream/Stream.findAny()Ljava/util/Optional;` | commons-io-2.15.1, tomlj-1.0.0 |
| 2 | `java/util/stream/Stream.mapToInt(Ljava/util/function/ToIntFunction;)Ljava/util/stream/IntStream;` | commons-io-2.15.1, commons-lang3-3.14.0 |
| 2 | `java/util/stream/Stream.mapToLong(Ljava/util/function/ToLongFunction;)Ljava/util/stream/LongStream;` | commons-io-2.15.1, guava-33.4.6-jre |
| 2 | `java/util/stream/Stream.noneMatch(Ljava/util/function/Predicate;)Z` | commons-io-2.15.1, commons-lang3-3.14.0 |
| 2 | `java/util/stream/Stream.onClose(Ljava/lang/Runnable;)Ljava/util/stream/BaseStream;` | guava-33.4.6-jre |
| 2 | `java/util/stream/Stream.peek(Ljava/util/function/Consumer;)Ljava/util/stream/Stream;` | commons-io-2.15.1, guava-33.4.6-jre |
| 2 | `java/util/stream/Stream.sorted(Ljava/util/Comparator;)Ljava/util/stream/Stream;` | commons-io-2.15.1 |
| 2 | `sun/misc/Unsafe.arrayBaseOffset(Ljava/lang/Class;)I` | guava-33.4.6-jre |
| 2 | `sun/misc/Unsafe.arrayIndexScale(Ljava/lang/Class;)I` | guava-33.4.6-jre |
| 2 | `sun/misc/Unsafe.putLong(Ljava/lang/Object;JJ)V` | guava-33.4.6-jre |
| 1 | `java/io/BufferedReader.read(Ljava/nio/CharBuffer;)I` | commons-io-2.15.1 |
| 1 | `java/io/FileInputStream.getChannel()Ljava/nio/channels/FileChannel;` | guava-33.4.6-jre |
| 1 | `java/lang/Runtime.exec([Ljava/lang/String;)Ljava/lang/Process;` | commons-io-2.15.1 |
| 1 | `java/lang/Thread.<init>(Ljava/lang/ThreadGroup;Ljava/lang/Runnable;Ljava/lang/String;)V` | guava-33.4.6-jre |
| 1 | `java/lang/Thread.getThreadGroup()Ljava/lang/ThreadGroup;` | commons-lang3-3.14.0 |
| 1 | `java/lang/reflect/Constructor.getAnnotatedParameterTypes()[Ljava/lang/reflect/AnnotatedType;` | guava-33.4.6-jre |
| 1 | `java/lang/reflect/Constructor.getAnnotatedReturnType()Ljava/lang/reflect/AnnotatedType;` | guava-33.4.6-jre |
| 1 | `java/lang/reflect/Method.getAnnotatedParameterTypes()[Ljava/lang/reflect/AnnotatedType;` | guava-33.4.6-jre |
| 1 | `java/lang/reflect/Method.getAnnotatedReturnType()Ljava/lang/reflect/AnnotatedType;` | guava-33.4.6-jre |
| 1 | `java/net/Inet6Address.getByAddress(Ljava/lang/String;[BLjava/net/NetworkInterface;)Ljava/net/Inet6Address;` | guava-33.4.6-jre |
| 1 | `java/net/Inet6Address.getScopedInterface()Ljava/net/NetworkInterface;` | guava-33.4.6-jre |
| 1 | `java/net/URL.openConnection(Ljava/net/Proxy;)Ljava/net/URLConnection;` | jsoup-1.15.3 |
| 1 | `java/net/URLConnection.getPermission()Ljava/security/Permission;` | commons-io-2.15.1 |
| 1 | `java/nio/Buffer.capacity()I` | guava-33.4.6-jre |
| 1 | `java/nio/Buffer.limit()I` | guava-33.4.6-jre |
| 1 | `java/nio/Buffer.reset()Ljava/nio/Buffer;` | guava-33.4.6-jre |
| 1 | `java/nio/ByteBuffer.asIntBuffer()Ljava/nio/IntBuffer;` | jackson-core-2.16.1 |
| 1 | `java/nio/ByteBuffer.flip()Ljava/nio/ByteBuffer;` | snakeyaml-2.0 |
| 1 | `java/nio/ByteBuffer.mark()Ljava/nio/Buffer;` | commons-io-2.15.1 |
| 1 | `java/nio/ByteBuffer.rewind()Ljava/nio/Buffer;` | commons-io-2.15.1 |
| 1 | `java/nio/charset/CharsetDecoder.decode(Ljava/nio/ByteBuffer;)Ljava/nio/CharBuffer;` | snakeyaml-2.0 |
| 1 | `java/nio/charset/CharsetDecoder.flush(Ljava/nio/CharBuffer;)Ljava/nio/charset/CoderResult;` | antlr4-runtime-4.7.2 |
| 1 | `java/text/DateFormat.numberFormat` | jackson-databind-2.16.1 |
| 1 | `java/util/Collections.min(Ljava/util/Collection;)Ljava/lang/Object;` | antlr4-runtime-4.7.2 |
| 1 | `java/util/Date.toInstant()Ljava/time/Instant;` | commons-io-2.15.1 |
| 1 | `java/util/EnumSet.spliterator()Ljava/util/Spliterator;` | guava-33.4.6-jre |
| 1 | `java/util/NavigableSet.spliterator()Ljava/util/Spliterator;` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/ConcurrentHashMap.newKeySet()Ljava/util/concurrent/ConcurrentHashMap$KeySetView;` | guava-33.4.6-jre |
| 1 | `java/util/stream/BaseStream.isParallel()Z` | commons-io-2.15.1 |
| 1 | `java/util/stream/BaseStream.iterator()Ljava/util/Iterator;` | commons-io-2.15.1 |
| 1 | `java/util/stream/BaseStream.onClose(Ljava/lang/Runnable;)Ljava/util/stream/BaseStream;` | commons-io-2.15.1 |
| 1 | `java/util/stream/BaseStream.parallel()Ljava/util/stream/BaseStream;` | commons-io-2.15.1 |
| 1 | `java/util/stream/BaseStream.sequential()Ljava/util/stream/BaseStream;` | commons-io-2.15.1 |
| 1 | `java/util/stream/BaseStream.spliterator()Ljava/util/Spliterator;` | commons-io-2.15.1 |
| 1 | `java/util/stream/BaseStream.unordered()Ljava/util/stream/BaseStream;` | commons-io-2.15.1 |
| 1 | `java/util/stream/DoubleStream.boxed()Ljava/util/stream/Stream;` | guava-33.4.6-jre |
| 1 | `java/util/stream/DoubleStream.empty()Ljava/util/stream/DoubleStream;` | guava-33.4.6-jre |
| 1 | `java/util/stream/DoubleStream.isParallel()Z` | guava-33.4.6-jre |
| 1 | `java/util/stream/DoubleStream.of(D)Ljava/util/stream/DoubleStream;` | guava-33.4.6-jre |
| 1 | `java/util/stream/DoubleStream.onClose(Ljava/lang/Runnable;)Ljava/util/stream/BaseStream;` | guava-33.4.6-jre |
| 1 | `java/util/stream/DoubleStream.toArray()[D` | guava-33.4.6-jre |
| 1 | `java/util/stream/IntStream.anyMatch(Ljava/util/function/IntPredicate;)Z` | commons-codec-1.16.1 |
| 1 | `java/util/stream/IntStream.empty()Ljava/util/stream/IntStream;` | guava-33.4.6-jre |
| 1 | `java/util/stream/IntStream.isParallel()Z` | guava-33.4.6-jre |
| 1 | `java/util/stream/IntStream.map(Ljava/util/function/IntUnaryOperator;)Ljava/util/stream/IntStream;` | commons-io-2.15.1 |
| 1 | `java/util/stream/IntStream.noneMatch(Ljava/util/function/IntPredicate;)Z` | commons-io-2.15.1 |
| 1 | `java/util/stream/IntStream.of(I)Ljava/util/stream/IntStream;` | guava-33.4.6-jre |
| 1 | `java/util/stream/IntStream.onClose(Ljava/lang/Runnable;)Ljava/util/stream/BaseStream;` | guava-33.4.6-jre |
| 1 | `java/util/stream/IntStream.sum()I` | commons-lang3-3.14.0 |
| 1 | `java/util/stream/LongStream.boxed()Ljava/util/stream/Stream;` | guava-33.4.6-jre |
| 1 | `java/util/stream/LongStream.empty()Ljava/util/stream/LongStream;` | guava-33.4.6-jre |
| 1 | `java/util/stream/LongStream.isParallel()Z` | guava-33.4.6-jre |
| 1 | `java/util/stream/LongStream.of(J)Ljava/util/stream/LongStream;` | guava-33.4.6-jre |
| 1 | `java/util/stream/LongStream.onClose(Ljava/lang/Runnable;)Ljava/util/stream/BaseStream;` | guava-33.4.6-jre |
| 1 | `java/util/stream/LongStream.sum()J` | guava-33.4.6-jre |
| 1 | `java/util/stream/LongStream.toArray()[J` | guava-33.4.6-jre |
| 1 | `java/util/stream/Stream.count()J` | commons-io-2.15.1 |
| 1 | `java/util/stream/Stream.flatMapToDouble(Ljava/util/function/Function;)Ljava/util/stream/DoubleStream;` | commons-io-2.15.1 |
| 1 | `java/util/stream/Stream.flatMapToInt(Ljava/util/function/Function;)Ljava/util/stream/IntStream;` | commons-io-2.15.1 |
| 1 | `java/util/stream/Stream.flatMapToLong(Ljava/util/function/Function;)Ljava/util/stream/LongStream;` | commons-io-2.15.1 |
| 1 | `java/util/stream/Stream.generate(Ljava/util/function/Supplier;)Ljava/util/stream/Stream;` | guava-33.4.6-jre |
| 1 | `java/util/stream/Stream.isParallel()Z` | guava-33.4.6-jre |
| 1 | `java/util/stream/Stream.mapToDouble(Ljava/util/function/ToDoubleFunction;)Ljava/util/stream/DoubleStream;` | commons-io-2.15.1 |
| 1 | `java/util/stream/Stream.max(Ljava/util/Comparator;)Ljava/util/Optional;` | commons-io-2.15.1 |
| 1 | `java/util/stream/Stream.min(Ljava/util/Comparator;)Ljava/util/Optional;` | commons-io-2.15.1 |
| 1 | `java/util/stream/Stream.parallel()Ljava/util/stream/BaseStream;` | guava-33.4.6-jre |
| 1 | `java/util/stream/Stream.reduce(Ljava/lang/Object;Ljava/util/function/BiFunction;Ljava/util/function/BinaryOperator;)Ljava/lang/Object;` | commons-io-2.15.1 |
| 1 | `java/util/stream/Stream.reduce(Ljava/util/function/BinaryOperator;)Ljava/util/Optional;` | commons-io-2.15.1 |
| 1 | `java/util/stream/Stream.toArray()[Ljava/lang/Object;` | commons-io-2.15.1 |
| 1 | `sun/misc/Unsafe.compareAndSwapObject(Ljava/lang/Object;JLjava/lang/Object;Ljava/lang/Object;)Z` | guava-33.4.6-jre |
| 1 | `sun/misc/Unsafe.getAndSetObject(Ljava/lang/Object;JLjava/lang/Object;)Ljava/lang/Object;` | guava-33.4.6-jre |
| 1 | `sun/misc/Unsafe.objectFieldOffset(Ljava/lang/reflect/Field;)J` | guava-33.4.6-jre |
| 1 | `sun/misc/Unsafe.putObject(Ljava/lang/Object;JLjava/lang/Object;)V` | guava-33.4.6-jre |

## Methods the library declares that the VM has no native of (105)

| Referring classes | Gap | Jars |
|---:|:---|:---|
| 39 | `java/util/Collection.stream()Ljava/util/stream/Stream;` | commons-codec-1.16.1, commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre, jackson-databind-2.16.1, tomlj-1.0.0 |
| 31 | `java/io/ObjectInputStream.defaultReadObject()V` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 26 | `java/io/ObjectOutputStream.defaultWriteObject()V` | guava-33.4.6-jre |
| 22 | `java/io/ObjectInputStream.readObject()Ljava/lang/Object;` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 21 | `java/io/ObjectOutputStream.writeObject(Ljava/lang/Object;)V` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 9 | `java/io/ObjectInputStream.readInt()I` | guava-33.4.6-jre |
| 7 | `java/io/ObjectOutputStream.writeInt(I)V` | guava-33.4.6-jre |
| 7 | `java/util/Collections.unmodifiableSortedSet(Ljava/util/SortedSet;)Ljava/util/SortedSet;` | guava-33.4.6-jre |
| 5 | `java/util/Arrays.setAll([Ljava/lang/Object;Ljava/util/function/IntFunction;)V` | commons-io-2.15.1, commons-lang3-3.14.0 |
| 5 | `java/util/concurrent/ConcurrentMap.computeIfAbsent(Ljava/lang/Object;Ljava/util/function/Function;)Ljava/lang/Object;` | commons-lang3-3.14.0 |
| 4 | `java/io/BufferedReader.lines()Ljava/util/stream/Stream;` | commons-io-2.15.1, guava-33.4.6-jre |
| 4 | `java/io/ObjectInputStream.<init>(Ljava/io/InputStream;)V` | commons-io-2.15.1, commons-lang3-3.14.0 |
| 4 | `java/util/Arrays.stream([Ljava/lang/Object;)Ljava/util/stream/Stream;` | commons-io-2.15.1, tomlj-1.0.0 |
| 4 | `java/util/Collection.parallelStream()Ljava/util/stream/Stream;` | guava-33.4.6-jre |
| 4 | `java/util/Collections.unmodifiableSortedMap(Ljava/util/SortedMap;)Ljava/util/SortedMap;` | commons-io-2.15.1, guava-33.4.6-jre |
| 3 | `java/io/ObjectStreamClass.getName()Ljava/lang/String;` | commons-io-2.15.1, commons-lang3-3.14.0 |
| 3 | `java/net/InetAddress.getHostAddress()Ljava/lang/String;` | gson-2.10, guava-33.4.6-jre, jackson-databind-2.16.1 |
| 3 | `java/net/URL.toURI()Ljava/net/URI;` | commons-io-2.15.1, guava-33.4.6-jre, jsoup-1.15.3 |
| 3 | `java/security/AccessController.doPrivileged(Ljava/security/PrivilegedAction;)Ljava/lang/Object;` | gson-2.10, jackson-databind-2.16.1 |
| 3 | `java/security/AccessController.doPrivileged(Ljava/security/PrivilegedExceptionAction;)Ljava/lang/Object;` | guava-33.4.6-jre |
| 2 | `java/io/File.toURI()Ljava/net/URI;` | commons-io-2.15.1, guava-33.4.6-jre |
| 2 | `java/io/ObjectInputStream.readDouble()D` | guava-33.4.6-jre |
| 2 | `java/io/ObjectInputStream.resolveClass(Ljava/io/ObjectStreamClass;)Ljava/lang/Class;` | commons-io-2.15.1 |
| 2 | `java/io/ObjectOutputStream.<init>(Ljava/io/OutputStream;)V` | commons-lang3-3.14.0 |
| 2 | `java/io/ObjectOutputStream.writeDouble(D)V` | guava-33.4.6-jre |
| 2 | `java/lang/CharSequence.chars()Ljava/util/stream/IntStream;` | commons-codec-1.16.1, commons-io-2.15.1 |
| 2 | `java/lang/InheritableThreadLocal.<init>()V` | commons-io-2.15.1 |
| 2 | `java/lang/System.getSecurityManager()Ljava/lang/SecurityManager;` | jackson-databind-2.16.1 |
| 2 | `java/lang/ref/ReferenceQueue.remove()Ljava/lang/ref/Reference;` | commons-io-2.15.1, guava-33.4.6-jre |
| 2 | `java/net/InetAddress.getByName(Ljava/lang/String;)Ljava/net/InetAddress;` | gson-2.10, jackson-databind-2.16.1 |
| 2 | `java/net/InetAddress.toString()Ljava/lang/String;` | jackson-databind-2.16.1 |
| 2 | `java/net/URLConnection.getContentType()Ljava/lang/String;` | commons-io-2.15.1 |
| 2 | `java/security/MessageDigest.update(Ljava/nio/ByteBuffer;)V` | commons-codec-1.16.1, guava-33.4.6-jre |
| 2 | `java/util/Currency.getInstance(Ljava/lang/String;)Ljava/util/Currency;` | gson-2.10, jackson-databind-2.16.1 |
| 2 | `java/util/concurrent/ArrayBlockingQueue.<init>(I)V` | guava-33.4.6-jre, jackson-core-2.16.1 |
| 2 | `javax/crypto/Mac.update(Ljava/nio/ByteBuffer;)V` | commons-codec-1.16.1, guava-33.4.6-jre |
| 1 | `java/io/File.<init>(Ljava/net/URI;)V` | guava-33.4.6-jre |
| 1 | `java/io/ObjectInputStream.close()V` | commons-lang3-3.14.0 |
| 1 | `java/io/ObjectInputStream.readUTF()Ljava/lang/String;` | jackson-core-2.16.1 |
| 1 | `java/io/ObjectInputStream.resolveProxyClass([Ljava/lang/String;)Ljava/lang/Class;` | commons-io-2.15.1 |
| 1 | `java/io/ObjectOutputStream.close()V` | commons-lang3-3.14.0 |
| 1 | `java/io/ObjectOutputStream.writeUTF(Ljava/lang/String;)V` | jackson-core-2.16.1 |
| 1 | `java/lang/Character.isUnicodeIdentifierPart(I)Z` | antlr4-runtime-4.7.2 |
| 1 | `java/lang/Character.isUnicodeIdentifierStart(I)Z` | antlr4-runtime-4.7.2 |
| 1 | `java/lang/Runtime.addShutdownHook(Ljava/lang/Thread;)V` | guava-33.4.6-jre |
| 1 | `java/lang/String.chars()Ljava/util/stream/IntStream;` | commons-io-2.15.1 |
| 1 | `java/net/Inet4Address.getAddress()[B` | guava-33.4.6-jre |
| 1 | `java/net/Inet4Address.hashCode()I` | guava-33.4.6-jre |
| 1 | `java/net/Inet6Address.getAddress()[B` | guava-33.4.6-jre |
| 1 | `java/net/Inet6Address.getByAddress(Ljava/lang/String;[BI)Ljava/net/Inet6Address;` | guava-33.4.6-jre |
| 1 | `java/net/Inet6Address.getHostAddress()Ljava/lang/String;` | guava-33.4.6-jre |
| 1 | `java/net/Inet6Address.getScopeId()I` | guava-33.4.6-jre |
| 1 | `java/net/Inet6Address.isIPv4CompatibleAddress()Z` | guava-33.4.6-jre |
| 1 | `java/net/InetAddress.getAddress()[B` | guava-33.4.6-jre |
| 1 | `java/net/InetAddress.getByAddress([B)Ljava/net/InetAddress;` | guava-33.4.6-jre |
| 1 | `java/net/InetSocketAddress.<init>(Ljava/lang/String;I)V` | jackson-databind-2.16.1 |
| 1 | `java/net/InetSocketAddress.createUnresolved(Ljava/lang/String;I)Ljava/net/InetSocketAddress;` | jsoup-1.15.3 |
| 1 | `java/net/InetSocketAddress.getAddress()Ljava/net/InetAddress;` | jackson-databind-2.16.1 |
| 1 | `java/net/InetSocketAddress.getHostName()Ljava/lang/String;` | jackson-databind-2.16.1 |
| 1 | `java/net/InetSocketAddress.getPort()I` | jackson-databind-2.16.1 |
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
| 1 | `java/nio/charset/Charset.encode(Ljava/lang/String;)Ljava/nio/ByteBuffer;` | commons-io-2.15.1 |
| 1 | `java/util/AbstractQueue.remove()Ljava/lang/Object;` | guava-33.4.6-jre |
| 1 | `java/util/Arrays.compareUnsigned([B[B)I` | guava-33.4.6-jre |
| 1 | `java/util/Arrays.stream([DII)Ljava/util/stream/DoubleStream;` | guava-33.4.6-jre |
| 1 | `java/util/Arrays.stream([III)Ljava/util/stream/IntStream;` | guava-33.4.6-jre |
| 1 | `java/util/Arrays.stream([JII)Ljava/util/stream/LongStream;` | guava-33.4.6-jre |
| 1 | `java/util/BitSet.stream()Ljava/util/stream/IntStream;` | commons-lang3-3.14.0 |
| 1 | `java/util/Collections.enumeration(Ljava/util/Collection;)Ljava/util/Enumeration;` | commons-io-2.15.1 |
| 1 | `java/util/Currency.getCurrencyCode()Ljava/lang/String;` | gson-2.10 |
| 1 | `java/util/concurrent/ArrayBlockingQueue.<init>(IZ)V` | jackson-databind-2.16.1 |
| 1 | `java/util/concurrent/ArrayBlockingQueue.<init>(IZLjava/util/Collection;)V` | jackson-databind-2.16.1 |
| 1 | `java/util/concurrent/ArrayBlockingQueue.offer(Ljava/lang/Object;)Z` | jackson-core-2.16.1 |
| 1 | `java/util/concurrent/ArrayBlockingQueue.poll()Ljava/lang/Object;` | jackson-core-2.16.1 |
| 1 | `java/util/concurrent/ConcurrentLinkedDeque.<init>()V` | jackson-core-2.16.1 |
| 1 | `java/util/concurrent/ConcurrentSkipListMap.<init>()V` | gson-2.10 |
| 1 | `java/util/concurrent/TimeUnit.timedJoin(Ljava/lang/Thread;J)V` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/TimeUnit.timedWait(Ljava/lang/Object;J)V` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/atomic/AtomicIntegerFieldUpdater.decrementAndGet(Ljava/lang/Object;)I` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/atomic/AtomicLongFieldUpdater.getAndSet(Ljava/lang/Object;J)J` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/atomic/AtomicReferenceFieldUpdater.getAndSet(Ljava/lang/Object;Ljava/lang/Object;)Ljava/lang/Object;` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/locks/ReentrantLock.hasQueuedThread(Ljava/lang/Thread;)Z` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/locks/ReentrantReadWriteLock$ReadLock.<init>(Ljava/util/concurrent/locks/ReentrantReadWriteLock;)V` | guava-33.4.6-jre |
| 1 | `java/util/concurrent/locks/ReentrantReadWriteLock$WriteLock.<init>(Ljava/util/concurrent/locks/ReentrantReadWriteLock;)V` | guava-33.4.6-jre |
