package io.github.barteo.kc;

import java.io.File;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.nio.file.AtomicMoveNotSupportedException;
import java.nio.file.FileAlreadyExistsException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.Paths;
import java.nio.file.StandardCopyOption;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.HexFormat;
import java.util.Locale;

/**
 * Finds libkc on the class path: the jar of the Maven artifact {@code
 * io.github.barteo.kc:libkc:<version>:natives-<os>-<arch>} holds it as the resource {@link
 * #resource()}, with its SHA-256 in hex next to it ({@code .sha256}). A JVM can't load a library
 * out of a jar, so it is copied to {@code <cache>/libkc/<sha256>/<name>} once and loaded from
 * there: the cache directory is the system property {@code kc.cache.dir}, or else the user's
 * cache directory's {@code kc}. A copy is written to a temporary file and moved into place, and
 * one that is there is never written again, since a JVM may have it loaded (on Windows, it is
 * locked), so JVMs and class loaders that load the same library load the same file.
 */
final class KcLibrary {
  /** The library's file and its SHA-256 in hex. */
  record Found(Path path, String sha256) {}

  private KcLibrary() {}

  /** The host's platform as the natives classifiers name it, such as {@code linux-x86_64}. */
  static String platform() {
    String os = System.getProperty("os.name", "").toLowerCase(Locale.ROOT);
    String arch = System.getProperty("os.arch", "").toLowerCase(Locale.ROOT);
    if (os.startsWith("linux")) {
      os = "linux";
    } else if (os.startsWith("mac") || os.startsWith("darwin")) {
      os = "macos";
    } else if (os.startsWith("windows")) {
      os = "windows";
    }
    switch (arch) {
      case "amd64", "x86_64", "x64" -> arch = "x86_64";
      case "aarch64", "arm64" -> arch = "aarch64";
      default -> {}
    }
    return os + "-" + arch;
  }

  /** The library's resource name, such as {@code io/github/barteo/kc/natives/linux-x86_64/libkc.so}. */
  static String resource() {
    return "io/github/barteo/kc/natives/" + platform() + "/" + System.mapLibraryName("kc");
  }

  /**
   * Returns the library {@code loader} has for this platform, copied to the cache, or null if
   * it has none.
   */
  static Found find(ClassLoader loader) throws IOException {
    String name = resource();
    URL lib = loader == null ? ClassLoader.getSystemResource(name) : loader.getResource(name);
    if (lib == null) {
      return null;
    }
    URL sum = loader == null ? ClassLoader.getSystemResource(name + ".sha256") : loader.getResource(name + ".sha256");
    String sha256 = null;
    if (sum != null) {
      try (InputStream in = sum.openStream()) {
        sha256 = new String(in.readAllBytes(), StandardCharsets.US_ASCII).trim().split("\\s+")[0].toLowerCase(Locale.ROOT);
      }
      if (!sha256.matches("[0-9a-f]{64}")) {
        throw new IOException(sum + " isn't a SHA-256");
      }
    }
    Path root = cacheDir().resolve("libkc");
    String file = System.mapLibraryName("kc");
    if (sha256 != null) {
      Path target = root.resolve(sha256).resolve(file);
      if (Files.isRegularFile(target)) {
        return new Found(target, sha256);
      }
    }
    // Copy it, computing its hash, next to where it goes, and move it into place.
    Files.createDirectories(root);
    Path tmp = Files.createTempFile(root, "libkc", ".tmp");
    try {
      MessageDigest md = sha256Digest();
      try (InputStream in = lib.openStream(); OutputStream out = Files.newOutputStream(tmp)) {
        byte[] buf = new byte[1 << 16];
        for (int n; (n = in.read(buf)) > 0; ) {
          md.update(buf, 0, n);
          out.write(buf, 0, n);
        }
      }
      String got = HexFormat.of().formatHex(md.digest());
      if (sha256 != null && !sha256.equals(got)) {
        throw new IOException(lib + " has SHA-256 " + got + ", but " + sum + " says " + sha256);
      }
      Path target = root.resolve(got).resolve(file);
      if (!Files.isRegularFile(target)) {
        Files.createDirectories(target.getParent());
        tmp.toFile().setExecutable(true, false);
        try {
          Files.move(tmp, target, StandardCopyOption.ATOMIC_MOVE);
        } catch (AtomicMoveNotSupportedException e) {
          try {
            Files.move(tmp, target);
          } catch (FileAlreadyExistsException ignored) {
            // Another JVM or class loader put it there first.
          }
        } catch (FileAlreadyExistsException ignored) {
          // Another JVM or class loader put it there first.
        }
      }
      return new Found(target, got);
    } finally {
      Files.deleteIfExists(tmp);
    }
  }

  /**
   * {@code kc.cache.dir}, or else the user's cache directory's {@code kc}, as an absolute path:
   * {@link System#load} takes no other, and {@code kc.cache.dir} may be relative.
   */
  static Path cacheDir() {
    String dir = System.getProperty("kc.cache.dir");
    if (dir != null && !dir.isEmpty()) {
      return Paths.get(dir).toAbsolutePath();
    }
    String home = System.getProperty("user.home", ".");
    String os = System.getProperty("os.name", "").toLowerCase(Locale.ROOT);
    String base;
    if (os.startsWith("windows")) {
      base = System.getenv("LOCALAPPDATA");
      if (base == null || base.isEmpty()) {
        base = home + File.separator + "AppData" + File.separator + "Local";
      }
    } else if (os.startsWith("mac")) {
      base = home + "/Library/Caches";
    } else {
      base = System.getenv("XDG_CACHE_HOME");
      if (base == null || base.isEmpty()) {
        base = home + "/.cache";
      }
    }
    return Paths.get(base, "kc").toAbsolutePath();
  }

  private static MessageDigest sha256Digest() {
    try {
      return MessageDigest.getInstance("SHA-256");
    } catch (NoSuchAlgorithmException e) {
      throw new AssertionError(e);
    }
  }
}
