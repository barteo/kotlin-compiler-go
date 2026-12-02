// Command fetchstdlib fetches kotlin-stdlib.jar of the Kotlin release kc
// follows (classfile.KotlinVersion) from Maven Central, checks it
// against the sha256 pinned here, and writes it, for internal/stdlib to
// embed (go generate ./internal/stdlib).
//
//	go run ./tools/fetchstdlib [-from local.jar] -o kotlin-stdlib.jar
//
// With -from, it copies a local jar (kotlinc's lib/kotlin-stdlib.jar is
// the same file), which must match the same sum.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// sums are the sha256 sums of kotlin-stdlib-<version>.jar on Maven
// Central. A new KotlinVersion needs its sum here.
var sums = map[string]string{
	"2.4.21": "bd8250210584cb659847dce9cda660f8e9906e5def7fbebcea93dc6dcb6a88a3",
}

func main() {
	out := flag.String("o", "kotlin-stdlib.jar", "the jar to write")
	from := flag.String("from", "", "a local kotlin-stdlib.jar to copy, in place of downloading it")
	flag.Parse()
	if err := fetch(*out, *from); err != nil {
		fmt.Fprintln(os.Stderr, "fetchstdlib:", err)
		os.Exit(1)
	}
}

func fetch(out, from string) error {
	v := classfile.KotlinVersion
	want, ok := sums[v]
	if !ok {
		return fmt.Errorf("no sha256 for kotlin-stdlib %s: add it to tools/fetchstdlib's sums", v)
	}
	// An existing jar that matches is kept.
	if data, err := os.ReadFile(out); err == nil && sum(data) == want {
		return nil
	}
	var data []byte
	var err error
	if from != "" {
		data, err = os.ReadFile(from)
	} else {
		data, err = download(fmt.Sprintf("https://repo1.maven.org/maven2/org/jetbrains/kotlin/kotlin-stdlib/%s/kotlin-stdlib-%s.jar", v, v))
	}
	if err != nil {
		return err
	}
	if got := sum(data); got != want {
		return fmt.Errorf("kotlin-stdlib %s has sha256 %s, want %s", v, got, want)
	}
	return os.WriteFile(out, data, 0o644)
}

// download gets url, retrying a few times when the server is busy.
func download(url string) ([]byte, error) {
	var err error
	for try := range 4 {
		if try > 0 {
			time.Sleep(time.Duration(try*2) * time.Second)
		}
		var data []byte
		var retry bool
		data, retry, err = get(url)
		if err == nil || !retry {
			return data, err
		}
	}
	return nil, err
}

func get(url string) (data []byte, retry bool, err error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", "kc-fetchstdlib")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		retry := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		return nil, retry, fmt.Errorf("%s: %s", url, resp.Status)
	}
	data, err = io.ReadAll(resp.Body)
	return data, true, err
}

func sum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}
