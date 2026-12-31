package driver

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// parcelizeHeader starts each decl case of TestParcelizeErrorNames: a
// Parceler object, P, and an abstract one, Q, then @Parcelize.
const parcelizeHeader = `import android.os.Parcel
import android.os.Parcelable
import kotlinx.parcelize.Parcelize

object P : kotlinx.parcelize.Parceler<Int> {
    override fun create(parcel: Parcel) = parcel.readInt()
    override fun Int.write(parcel: Parcel, flags: Int) = parcel.writeInt(this)
}

abstract class Q : kotlinx.parcelize.Parceler<Int>

@Parcelize
`

// TestParcelizeErrorNames checks the parcelize plugin's diagnostics, as
// kotlinc 2.5 with the plugin reports them for each source, at the same
// lines and columns; where kotlinc reports an error, it reports no
// warnings, so only the errors are compared. kc's own limit on a type it
// can't write, the other module's data class, is an error with no name,
// which isn't compared.
func TestParcelizeErrorNames(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	runtimeJar := filepath.Join(filepath.Dir(lib), "parcelize-runtime.jar")
	if _, err := os.Stat(runtimeJar); err != nil {
		t.Skip("parcelize-runtime.jar not found next to kotlin-stdlib.jar")
	}
	javac, err := exec.LookPath("javac")
	if err != nil {
		t.Skip("javac not found on PATH")
	}
	javaOut := t.TempDir()
	var javas []string
	filepath.WalkDir("../../testdata/parcelize/java", func(p string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(p, ".java") {
			javas = append(javas, p)
		}
		return err
	})
	if out, err := exec.Command(javac, append([]string{"-d", javaOut}, javas...)...).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
	cp := []string{lib, runtimeJar, javaOut}
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"annot", `import android.os.Parcel
import android.os.Parcelable
import kotlinx.parcelize.*

@Parcelize
annotation class An
`, []string{"6:18 error ANNOTATION_CLASS_MEMBER", "6:18 error PARCELABLE_CANT_BE_ANNOTATION_CLASS"}},
		{"companionparc", `import android.os.Parcel
import android.os.Parcelable
import kotlinx.parcelize.*

@Parcelize
class A(val x: Int) : Parcelable {
    companion object : Parceler<A> {
        override fun create(parcel: Parcel) = A(parcel.readInt())
        override fun A.write(parcel: Parcel, flags: Int) = parcel.writeInt(x)
        override fun newArray(size: Int): Array<A> = TODO()
    }
}
`, []string{}},
		{"creator", `import android.os.Parcel
import android.os.Parcelable
import kotlinx.parcelize.*

@Parcelize
class A(val x: Int) : Parcelable {
    companion object {
        @JvmField val CREATOR = object : Parcelable.Creator<A> {
            override fun createFromParcel(p: Parcel) = A(0)
            override fun newArray(n: Int) = arrayOfNulls<A>(n)
        }
    }
}
`, []string{"8:23 error CREATOR_DEFINITION_IS_NOT_ALLOWED"}},
		{"delegate", `import android.os.Parcel
import android.os.Parcelable
import kotlinx.parcelize.*

interface X : Parcelable
@Parcelize
class A(val x: X) : Parcelable by x
`, []string{"7:32 error PARCELABLE_DELEGATE_IS_NOT_ALLOWED"}},
		{"deprann", `import android.os.Parcel
import android.os.Parcelable
import kotlinx.parcelize.*

@kotlinx.android.parcel.Parcelize
class A(val x: Int) : Parcelable
`, []string{"5:1 warning DEPRECATED_ANNOTATION"}},
		{"emptyctor", `import android.os.Parcel
import android.os.Parcelable
import kotlinx.parcelize.*

@Parcelize
class A() : Parcelable
`, []string{"6:7 warning PARCELABLE_PRIMARY_CONSTRUCTOR_IS_EMPTY"}},
		{"enumc", `import android.os.Parcel
import android.os.Parcelable
import kotlinx.parcelize.*

@Parcelize
enum class E : Parcelable { X }
`, []string{}},
		{"iface", `import android.os.Parcel
import android.os.Parcelable
import kotlinx.parcelize.*

@Parcelize
interface I : Parcelable
`, []string{"6:11 error PARCELABLE_CANT_BE_NON_SEALED_INTERFACE"}},
		{"ignored", `import android.os.Parcel
import android.os.Parcelable
import kotlinx.parcelize.*

class N(@IgnoredOnParcel val x: Int) {
    @IgnoredOnParcel val y = 1
}
@Parcelize
class A(@IgnoredOnParcel val x: Int = 1) : Parcelable
`, []string{}},
		{"local", `import android.os.Parcel
import android.os.Parcelable
import kotlinx.parcelize.*

fun f() { @Parcelize class L(val x: Int) : Parcelable }
`, []string{"5:28 error PARCELABLE_CANT_BE_LOCAL_CLASS"}},
		{"nosuper", `import android.os.Parcel
import android.os.Parcelable
import kotlinx.parcelize.*

@Parcelize
class A(val x: Int)
`, []string{"6:7 error NO_PARCELABLE_SUPERTYPE"}},
		{"objexpr", `import android.os.Parcel
import android.os.Parcelable
import kotlinx.parcelize.*

fun f() = @Parcelize object : Parcelable {}
`, []string{"5:22 error ABSTRACT_MEMBER_NOT_IMPLEMENTED", "5:22 error PARCELABLE_CANT_BE_ANONYMOUS_OBJECT"}},
		{"redundant", `import android.os.Parcel
import android.os.Parcelable
import kotlinx.parcelize.*

object P : Parceler<Int> {
    override fun create(parcel: Parcel) = parcel.readInt()
    override fun Int.write(parcel: Parcel, flags: Int) = parcel.writeInt(this)
}
@Parcelize
@TypeParceler<Int, P>()
class A(@TypeParceler<Int, P>() val x: Int) : Parcelable
`, []string{"11:10 warning REDUNDANT_TYPE_PARCELER"}},
		{"sealedabs", `import android.os.Parcel
import android.os.Parcelable
import kotlinx.parcelize.*

@Parcelize
sealed class S : Parcelable
abstract class T : S()
open class U : S()
`, []string{"7:1 error PARCELABLE_SHOULD_BE_INSTANTIABLE"}},
		{"shouldparc", `import android.os.Parcel
import android.os.Parcelable
import kotlinx.parcelize.*

object P : Parceler<Int> {
    override fun create(parcel: Parcel) = parcel.readInt()
    override fun Int.write(parcel: Parcel, flags: Int) = parcel.writeInt(this)
}
@TypeParceler<Int, P>()
class A(val x: Int)
class B(val x: @WriteWith<P> Int)
class C(@TypeParceler<Int, P> val x: Int)
`, []string{"9:2 error CLASS_SHOULD_BE_PARCELIZE", "11:17 error CLASS_SHOULD_BE_PARCELIZE", "12:10 error CLASS_SHOULD_BE_PARCELIZE"}},
		{"valuse", `import android.os.Parcel
import android.os.Parcelable
import kotlinx.parcelize.*

@Parcelize
class A(val x: Int, y: Int) : Parcelable {
    val z = y
}
`, []string{"6:21 error PARCELABLE_CONSTRUCTOR_PARAMETER_SHOULD_BE_VAL_OR_VAR"}},
		{"wontser", `import android.os.Parcel
import android.os.Parcelable
import kotlinx.parcelize.*

@Parcelize
class A(val x: Int) : Parcelable {
    val y: Int = 0
    var z: Int = 0
    val w get() = 1
    lateinit var q: String
}
`, []string{"7:9 warning PROPERTY_WONT_BE_SERIALIZED", "8:9 warning PROPERTY_WONT_BE_SERIALIZED", "10:18 warning PROPERTY_WONT_BE_SERIALIZED"}},
		{"writeto", `import android.os.Parcel
import android.os.Parcelable
import kotlinx.parcelize.*

@Parcelize
class A(val x: Int) : Parcelable {
    override fun writeToParcel(dest: Parcel, flags: Int) {}
}
`, []string{"7:5 error OVERRIDING_WRITE_TO_PARCEL_IS_NOT_ALLOWED"}},
		{"value class", parcelizeHeader + `class A(val x: V) : Parcelable

@JvmInline
value class V(val n: Int)
`, []string{"13:16 error PARCELABLE_TYPE_NOT_SUPPORTED"}},
		{"hidden data class constructor", parcelizeHeader + `class A(val x: @kotlinx.parcelize.DataClass D) : Parcelable

data class D private constructor(val n: Int)
`, []string{"13:16 error PARCELABLE_TYPE_NOT_SUPPORTED", "13:17 error OPT_IN_USAGE_ERROR"}},
		{"Any", parcelizeHeader + `class A(val x: Any) : Parcelable
`, []string{"13:16 error PARCELABLE_TYPE_NOT_SUPPORTED"}},
		{"List of Any", parcelizeHeader + `class A(val x: List<Any>) : Parcelable
`, []string{"13:16 error PARCELABLE_TYPE_CONTAINS_NOT_SUPPORTED"}},
		{"Map of Iterable", parcelizeHeader + `class A(val x: Map<String, Iterable<Int>>) : Parcelable
`, []string{"13:16 error PARCELABLE_TYPE_CONTAINS_NOT_SUPPORTED"}},
		{"other module data class", parcelizeHeader + `class A(val x: List<@kotlinx.parcelize.DataClass Pair<Int, Int>>) : Parcelable
`, []string{"13:22 error OPT_IN_USAGE_ERROR"}},
		{"type parameter", parcelizeHeader + `class A<T>(val x: T) : Parcelable
`, []string{"13:19 error PARCELABLE_TYPE_NOT_SUPPORTED"}},
		{"WriteWith of another type", parcelizeHeader + `class A(val x: @kotlinx.parcelize.WriteWith<P> String) : Parcelable
`, []string{"13:45 error PARCELER_TYPE_INCOMPATIBLE"}},
		{"WriteWith of a class", parcelizeHeader + `class A(val x: @kotlinx.parcelize.WriteWith<Q> Int) : Parcelable
`, []string{"13:45 error PARCELER_SHOULD_BE_OBJECT"}},
		{"duplicate TypeParceler", parcelizeHeader + `@kotlinx.parcelize.TypeParceler<Int, P>()
@kotlinx.parcelize.TypeParceler<Int, P>()
class A(val x: Int) : Parcelable
`, []string{"13:33 error DUPLICATING_TYPE_PARCELERS", "14:33 error DUPLICATING_TYPE_PARCELERS"}},
		{"parameter not a property", parcelizeHeader + `class A(val x: Int, y: Int) : Parcelable
`, []string{"13:21 error PARCELABLE_CONSTRUCTOR_PARAMETER_SHOULD_BE_VAL_OR_VAR"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "a.kt")
			if err := os.WriteFile(src, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			var got []string
			warnings, err := CompileWarnings([]string{src}, Options{OutDir: t.TempDir(), Jobs: 1, ClassPath: cp, Parcelize: true})
			for _, w := range warnings {
				got = append(got, fmt.Sprintf("%d:%d warning %s", w.Pos.Line, w.Pos.Col, w.Name))
			}
			var errs []error
			if j, ok := err.(interface{ Unwrap() []error }); ok {
				errs = j.Unwrap()
			} else if err != nil {
				errs = []error{err}
			}
			if len(errs) > 0 {
				got = nil
			}
			for _, e := range errs {
				var se *syntax.Error
				if !errors.As(e, &se) {
					t.Fatalf("not a diagnostic: %v", e)
				}
				if se.Name != "" {
					got = append(got, fmt.Sprintf("%d:%d error %s", se.Pos.Line, se.Pos.Col, se.Name))
				}
			}
			slices.Sort(got)
			got = slices.Compact(got)
			want := slices.Clone(tc.want)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("got\n\t%s\nwant\n\t%s", strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
			}
		})
	}
}
