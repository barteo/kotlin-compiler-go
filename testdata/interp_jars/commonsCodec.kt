// JARS: commons-codec-1.16.1.jar
import org.apache.commons.codec.binary.Base64
import org.apache.commons.codec.binary.Hex
import org.apache.commons.codec.digest.DigestUtils
import org.apache.commons.codec.digest.HmacAlgorithms
import org.apache.commons.codec.digest.HmacUtils
import org.apache.commons.codec.net.URLCodec
import java.util.zip.CRC32

fun main() {
    val data = "Hello, kc run!".toByteArray()
    println(Hex.encodeHexString(data))
    println(String(Hex.decodeHex("6b63")))
    val b64 = Base64.encodeBase64String(data)
    println(b64)
    println(String(Base64.decodeBase64(b64)))
    println(Base64.encodeBase64URLSafeString(byteArrayOf(-1, -2, -3, 0, 1)))
    println(DigestUtils.md5Hex(data))
    println(DigestUtils.sha1Hex("abc"))
    println(DigestUtils.sha256Hex("abc"))
    println(DigestUtils.sha512Hex("abc"))
    println(DigestUtils.sha3_256Hex("abc"))
    println(HmacUtils(HmacAlgorithms.HMAC_SHA_256, "key").hmacHex("The quick brown fox"))
    println(URLCodec().encode("a b&c=d/é"))
    val crc = CRC32()
    crc.update(data)
    println(crc.value)
}
