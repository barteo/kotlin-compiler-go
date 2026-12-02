# What jars use of the JDK that kc's runtime library lacks

`go run ./tools/krtscan` writes this report from the constant pools of the jars' classes. Each gap is ranked by how many of the jars' classes refer to it. A class that refers to a gap may never run that reference, so this is everything the jars could reach, not what a program does reach. A method reference resolves as the JVM resolves it, to the class that declares the method, but a virtual call runs the receiver's override, so a missing native of a method that subclasses override (`Number.shortValue()`) may never run. `bench/interp-jars.sh scan` refreshes this file.

| Jar | Classes | Missing classes | Missing members | Missing natives |
|:---|---:|---:|---:|---:|
| antlr4-runtime-4.7.2.jar | 220 | 2 | 2 | 2 |
| commons-codec-1.16.1.jar | 109 | 1 | 0 | 0 |
| commons-io-2.15.1.jar | 338 | 23 | 10 | 34 |
| commons-lang3-3.14.0.jar | 403 | 16 | 1 | 9 |
| failureaccess-1.0.3.jar | 2 | 0 | 0 | 0 |
| gson-2.10.jar | 217 | 0 | 0 | 6 |
| guava-33.4.6-jre.jar | 1968 | 35 | 20 | 36 |
| jackson-annotations-2.16.1.jar | 73 | 0 | 0 | 0 |
| jackson-core-2.16.1.jar | 207 | 0 | 0 | 6 |
| jackson-databind-2.16.1.jar | 778 | 20 | 1 | 12 |
| jsoup-1.15.3.jar | 266 | 26 | 1 | 2 |
| snakeyaml-2.0.jar | 231 | 1 | 0 | 0 |
| tomlj-1.0.0.jar | 96 | 2 | 11 | 0 |

## JDK classes the library doesn't have (104)

| Referring classes | Gap | Jars |
|---:|:---|:---|
| 19 | `java/time/Duration` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 7 | `java/time/Instant` | commons-io-2.15.1, commons-lang3-3.14.0 |
| 5 | `java/lang/invoke/MethodHandles` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 5 | `java/lang/ref/PhantomReference` | commons-io-2.15.1, guava-33.4.6-jre |
| 4 | `java/io/FilterReader` | commons-io-2.15.1 |
| 4 | `java/io/FilterWriter` | commons-io-2.15.1 |
| 4 | `java/lang/invoke/MethodHandles$Lookup` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 4 | `java/net/HttpURLConnection` | commons-io-2.15.1, jsoup-1.15.3 |
| 4 | `java/util/Scanner` | commons-codec-1.16.1 |
| 3 | `java/io/InvalidClassException` | antlr4-runtime-4.7.2, commons-io-2.15.1 |
| 3 | `java/lang/ThreadGroup` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 3 | `java/net/CookieManager` | jsoup-1.15.3 |
| 3 | `java/net/URLClassLoader` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 3 | `java/util/concurrent/CopyOnWriteArraySet` | guava-33.4.6-jre |
| 3 | `javax/xml/datatype/XMLGregorianCalendar` | jackson-databind-2.16.1 |
| 3 | `javax/xml/namespace/QName` | jackson-databind-2.16.1 |
| 2 | `java/io/InterruptedIOException` | commons-io-2.15.1 |
| 2 | `java/lang/ClassValue` | guava-33.4.6-jre |
| 2 | `java/lang/invoke/MethodHandle` | guava-33.4.6-jre |
| 2 | `java/lang/invoke/MethodType` | guava-33.4.6-jre |
| 2 | `java/lang/invoke/VarHandle` | guava-33.4.6-jre |
| 2 | `java/net/Proxy` | jsoup-1.15.3 |
| 2 | `java/nio/channels/FileChannel$MapMode` | commons-io-2.15.1, guava-33.4.6-jre |
| 2 | `java/nio/file/spi/FileSystemProvider` | commons-io-2.15.1, jackson-databind-2.16.1 |
| 2 | `java/text/DateFormatSymbols` | commons-lang3-3.14.0 |
| 2 | `java/text/MessageFormat` | commons-io-2.15.1, commons-lang3-3.14.0 |
| 2 | `java/time/DateTimeException` | tomlj-1.0.0 |
| 2 | `java/time/ZoneOffset` | tomlj-1.0.0 |
| 2 | `java/time/chrono/ChronoZonedDateTime` | commons-io-2.15.1 |
| 2 | `java/util/concurrent/BlockingDeque` | guava-33.4.6-jre |
| 2 | `java/util/concurrent/atomic/LongAdder` | guava-33.4.6-jre |
| 2 | `java/util/concurrent/locks/StampedLock` | commons-lang3-3.14.0 |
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
| 1 | `java/nio/file/FileStore` | commons-io-2.15.1 |
| 1 | `java/nio/file/FileSystemNotFoundException` | jackson-databind-2.16.1 |
| 1 | `java/nio/file/SecureDirectoryStream` | guava-33.4.6-jre |
| 1 | `java/nio/file/attribute/AclEntry` | guava-33.4.6-jre |
| 1 | `java/nio/file/attribute/AclEntry$Builder` | guava-33.4.6-jre |
| 1 | `java/nio/file/attribute/AclEntryFlag` | guava-33.4.6-jre |
| 1 | `java/nio/file/attribute/AclEntryPermission` | guava-33.4.6-jre |
| 1 | `java/nio/file/attribute/AclEntryType` | guava-33.4.6-jre |
| 1 | `java/nio/file/attribute/AclFileAttributeView` | commons-io-2.15.1 |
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

## Fields and methods the library's classes don't declare (44)

| Referring classes | Gap | Jars |
|---:|:---|:---|
| 3 | `java/nio/file/attribute/FileTime.from(Ljava/time/Instant;)Ljava/nio/file/attribute/FileTime;` | commons-io-2.15.1 |
| 3 | `sun/misc/Unsafe.getLong(Ljava/lang/Object;J)J` | guava-33.4.6-jre |
| 3 | `sun/misc/Unsafe.getUnsafe()Lsun/misc/Unsafe;` | guava-33.4.6-jre |
| 2 | `java/nio/channels/FileChannel.map(Ljava/nio/channels/FileChannel$MapMode;JJ)Ljava/nio/MappedByteBuffer;` | commons-io-2.15.1, guava-33.4.6-jre |
| 2 | `java/nio/file/attribute/FileTime.toInstant()Ljava/time/Instant;` | commons-io-2.15.1 |
| 2 | `java/util/Collections.max(Ljava/util/Collection;)Ljava/lang/Object;` | antlr4-runtime-4.7.2, guava-33.4.6-jre |
| 2 | `sun/misc/Unsafe.arrayBaseOffset(Ljava/lang/Class;)I` | guava-33.4.6-jre |
| 2 | `sun/misc/Unsafe.arrayIndexScale(Ljava/lang/Class;)I` | guava-33.4.6-jre |
| 2 | `sun/misc/Unsafe.putLong(Ljava/lang/Object;JJ)V` | guava-33.4.6-jre |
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
| 1 | `java/nio/file/FileSystem.getUserPrincipalLookupService()Ljava/nio/file/attribute/UserPrincipalLookupService;` | guava-33.4.6-jre |
| 1 | `java/nio/file/FileSystem.provider()Ljava/nio/file/spi/FileSystemProvider;` | commons-io-2.15.1 |
| 1 | `java/nio/file/Files.getFileStore(Ljava/nio/file/Path;)Ljava/nio/file/FileStore;` | commons-io-2.15.1 |
| 1 | `java/text/DateFormat.numberFormat` | jackson-databind-2.16.1 |
| 1 | `java/time/LocalDate.parse(Ljava/lang/CharSequence;)Ljava/time/LocalDate;` | tomlj-1.0.0 |
| 1 | `java/time/LocalDate.withDayOfMonth(I)Ljava/time/LocalDate;` | tomlj-1.0.0 |
| 1 | `java/time/LocalDate.withMonth(I)Ljava/time/LocalDate;` | tomlj-1.0.0 |
| 1 | `java/time/LocalDate.withYear(I)Ljava/time/LocalDate;` | tomlj-1.0.0 |
| 1 | `java/time/LocalDateTime.of(Ljava/time/LocalDate;Ljava/time/LocalTime;)Ljava/time/LocalDateTime;` | tomlj-1.0.0 |
| 1 | `java/time/LocalTime.MAX` | commons-io-2.15.1 |
| 1 | `java/time/LocalTime.MIN` | tomlj-1.0.0 |
| 1 | `java/time/LocalTime.withHour(I)Ljava/time/LocalTime;` | tomlj-1.0.0 |
| 1 | `java/time/LocalTime.withMinute(I)Ljava/time/LocalTime;` | tomlj-1.0.0 |
| 1 | `java/time/LocalTime.withNano(I)Ljava/time/LocalTime;` | tomlj-1.0.0 |
| 1 | `java/time/LocalTime.withSecond(I)Ljava/time/LocalTime;` | tomlj-1.0.0 |
| 1 | `java/time/OffsetDateTime.of(Ljava/time/LocalDate;Ljava/time/LocalTime;Ljava/time/ZoneOffset;)Ljava/time/OffsetDateTime;` | tomlj-1.0.0 |
| 1 | `java/time/OffsetDateTime.toInstant()Ljava/time/Instant;` | commons-io-2.15.1 |
| 1 | `java/util/Collections.min(Ljava/util/Collection;)Ljava/lang/Object;` | antlr4-runtime-4.7.2 |
| 1 | `java/util/Date.toInstant()Ljava/time/Instant;` | commons-io-2.15.1 |
| 1 | `java/util/concurrent/ConcurrentHashMap.newKeySet()Ljava/util/concurrent/ConcurrentHashMap$KeySetView;` | guava-33.4.6-jre |
| 1 | `sun/misc/Unsafe.compareAndSwapObject(Ljava/lang/Object;JLjava/lang/Object;Ljava/lang/Object;)Z` | guava-33.4.6-jre |
| 1 | `sun/misc/Unsafe.getAndSetObject(Ljava/lang/Object;JLjava/lang/Object;)Ljava/lang/Object;` | guava-33.4.6-jre |
| 1 | `sun/misc/Unsafe.objectFieldOffset(Ljava/lang/reflect/Field;)J` | guava-33.4.6-jre |
| 1 | `sun/misc/Unsafe.putObject(Ljava/lang/Object;JLjava/lang/Object;)V` | guava-33.4.6-jre |

## Methods the library declares that the VM has no native of (90)

| Referring classes | Gap | Jars |
|---:|:---|:---|
| 31 | `java/io/ObjectInputStream.defaultReadObject()V` | commons-lang3-3.14.0, guava-33.4.6-jre |
| 26 | `java/io/ObjectOutputStream.defaultWriteObject()V` | guava-33.4.6-jre |
| 22 | `java/io/ObjectInputStream.readObject()Ljava/lang/Object;` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 21 | `java/io/ObjectOutputStream.writeObject(Ljava/lang/Object;)V` | commons-io-2.15.1, commons-lang3-3.14.0, guava-33.4.6-jre |
| 9 | `java/io/ObjectInputStream.readInt()I` | guava-33.4.6-jre |
| 7 | `java/io/ObjectOutputStream.writeInt(I)V` | guava-33.4.6-jre |
| 5 | `java/util/concurrent/ConcurrentMap.computeIfAbsent(Ljava/lang/Object;Ljava/util/function/Function;)Ljava/lang/Object;` | commons-lang3-3.14.0 |
| 4 | `java/io/ObjectInputStream.<init>(Ljava/io/InputStream;)V` | commons-io-2.15.1, commons-lang3-3.14.0 |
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
| 2 | `java/lang/InheritableThreadLocal.<init>()V` | commons-io-2.15.1 |
| 2 | `java/lang/System.getSecurityManager()Ljava/lang/SecurityManager;` | jackson-databind-2.16.1 |
| 2 | `java/lang/ref/ReferenceQueue.remove()Ljava/lang/ref/Reference;` | commons-io-2.15.1, guava-33.4.6-jre |
| 2 | `java/net/InetAddress.getByName(Ljava/lang/String;)Ljava/net/InetAddress;` | gson-2.10, jackson-databind-2.16.1 |
| 2 | `java/net/InetAddress.toString()Ljava/lang/String;` | jackson-databind-2.16.1 |
| 2 | `java/net/URLConnection.getContentType()Ljava/lang/String;` | commons-io-2.15.1 |
| 2 | `java/util/Currency.getInstance(Ljava/lang/String;)Ljava/util/Currency;` | gson-2.10, jackson-databind-2.16.1 |
| 2 | `java/util/concurrent/ArrayBlockingQueue.<init>(I)V` | guava-33.4.6-jre, jackson-core-2.16.1 |
| 1 | `java/io/File.<init>(Ljava/net/URI;)V` | guava-33.4.6-jre |
| 1 | `java/io/ObjectInputStream.close()V` | commons-lang3-3.14.0 |
| 1 | `java/io/ObjectInputStream.readUTF()Ljava/lang/String;` | jackson-core-2.16.1 |
| 1 | `java/io/ObjectInputStream.resolveProxyClass([Ljava/lang/String;)Ljava/lang/Class;` | commons-io-2.15.1 |
| 1 | `java/io/ObjectOutputStream.close()V` | commons-lang3-3.14.0 |
| 1 | `java/io/ObjectOutputStream.writeUTF(Ljava/lang/String;)V` | jackson-core-2.16.1 |
| 1 | `java/lang/Character.isUnicodeIdentifierPart(I)Z` | antlr4-runtime-4.7.2 |
| 1 | `java/lang/Character.isUnicodeIdentifierStart(I)Z` | antlr4-runtime-4.7.2 |
| 1 | `java/lang/Runtime.addShutdownHook(Ljava/lang/Thread;)V` | guava-33.4.6-jre |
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
| 1 | `java/nio/file/DirectoryIteratorException.getCause()Ljava/io/IOException;` | guava-33.4.6-jre |
| 1 | `java/util/AbstractQueue.remove()Ljava/lang/Object;` | guava-33.4.6-jre |
| 1 | `java/util/Arrays.compareUnsigned([B[B)I` | guava-33.4.6-jre |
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
