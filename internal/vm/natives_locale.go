package vm

import (
	"os"
	"strings"
)

// This file has java.util.Locale: a language, script, country and
// variant, without extensions. Display names are English and cover the
// common languages and countries; others display as their codes.

// locale is the payload of a Locale.
type locale struct{ lang, script, country, variant string }

// String is Locale.toString.
func (l locale) String() string {
	hasL, hasR, hasV, hasS := l.lang != "", l.country != "", l.variant != "", l.script != ""
	s := l.lang
	if hasR || hasL && (hasV || hasS) {
		s += "_" + l.country
	}
	if hasV && (hasL || hasR) {
		s += "_" + l.variant
	}
	if hasS && (hasL || hasR) {
		s += "_#" + l.script
	}
	return s
}

// tag is Locale.toLanguageTag.
func (l locale) tag() string {
	parts := []string{l.lang}
	if l.lang == "" {
		parts[0] = "und"
	}
	if l.script != "" {
		parts = append(parts, l.script)
	}
	if l.country != "" {
		parts = append(parts, l.country)
	}
	if l.variant != "" {
		vs := strings.FieldsFunc(l.variant, func(r rune) bool { return r == '_' || r == '-' })
		ok := true
		for _, v := range vs {
			if !validVariant(v) {
				ok = false
			}
		}
		if ok {
			parts = append(parts, vs...)
		} else {
			parts = append(parts, "x", "lvariant")
			parts = append(parts, vs...)
		}
	}
	return strings.Join(parts, "-")
}

func validVariant(v string) bool {
	if !isAlnum(v) {
		return false
	}
	return len(v) >= 5 && len(v) <= 8 || len(v) == 4 && v[0] >= '0' && v[0] <= '9'
}

func isAlnum(s string) bool {
	for _, c := range []byte(s) {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return s != ""
}

func isAlpha(s string) bool {
	for _, c := range []byte(s) {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return s != ""
}

func isDigits(s string) bool {
	for _, c := range []byte(s) {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

// newLocaleOf normalizes a Locale's parts as its constructors do.
func newLocaleOf(lang, country, variant string) locale {
	lang = strings.ToLower(lang)
	switch lang {
	case "iw":
		lang = "he"
	case "ji":
		lang = "yi"
	case "in":
		lang = "id"
	}
	return locale{lang: lang, country: strings.ToUpper(country), variant: variant}
}

// parseLanguageTag is Locale.forLanguageTag, without extensions.
func parseLanguageTag(s string) locale {
	var l locale
	parts := strings.Split(s, "-")
	i := 0
	if i < len(parts) && isAlpha(parts[i]) && len(parts[i]) >= 2 && len(parts[i]) <= 8 {
		l.lang = strings.ToLower(parts[i])
		i++
	} else {
		return l
	}
	if l.lang == "und" {
		l.lang = ""
	}
	for n := 0; n < 3 && i < len(parts) && len(parts[i]) == 3 && isAlpha(parts[i]); n++ {
		i++ // extended language subtags
	}
	if i < len(parts) && len(parts[i]) == 4 && isAlpha(parts[i]) {
		l.script = strings.ToUpper(parts[i][:1]) + strings.ToLower(parts[i][1:])
		i++
	}
	if i < len(parts) && (len(parts[i]) == 2 && isAlpha(parts[i]) || len(parts[i]) == 3 && isDigits(parts[i])) {
		l.country = strings.ToUpper(parts[i])
		i++
	}
	var vs []string
	for ; i < len(parts) && validVariant(parts[i]); i++ {
		vs = append(vs, parts[i])
	}
	l.variant = strings.Join(vs, "_")
	for ; i < len(parts); i++ {
		if strings.EqualFold(parts[i], "x") && i+2 < len(parts) && strings.EqualFold(parts[i+1], "lvariant") {
			lv := strings.Join(parts[i+2:], "_")
			if l.variant != "" {
				l.variant += "_" + lv
			} else {
				l.variant = lv
			}
			break
		}
	}
	return l
}

// systemLocale is the locale the environment names, as the JDK reads
// it on Unix: C and POSIX are "en", and no setting is en_US.
func systemLocale() locale {
	v := os.Getenv("LC_ALL")
	if v == "" {
		v = os.Getenv("LANG")
	}
	if v == "" {
		return locale{lang: "en", country: "US"}
	}
	if i := strings.IndexAny(v, ".@"); i >= 0 {
		v = v[:i]
	}
	if v == "C" || v == "POSIX" {
		return locale{lang: "en"}
	}
	lang, country, _ := strings.Cut(v, "_")
	if !isAlpha(lang) {
		return locale{lang: "en", country: "US"}
	}
	return newLocaleOf(lang, country, "")
}

var languageNames = map[string][2]string{
	"ar": {"Arabic", "ara"}, "bg": {"Bulgarian", "bul"}, "ca": {"Catalan", "cat"}, "cs": {"Czech", "ces"},
	"da": {"Danish", "dan"}, "de": {"German", "deu"}, "el": {"Greek", "ell"}, "en": {"English", "eng"},
	"es": {"Spanish", "spa"}, "et": {"Estonian", "est"}, "fi": {"Finnish", "fin"}, "fr": {"French", "fra"},
	"ga": {"Irish", "gle"}, "he": {"Hebrew", "heb"}, "hi": {"Hindi", "hin"}, "hr": {"Croatian", "hrv"},
	"hu": {"Hungarian", "hun"}, "id": {"Indonesian", "ind"}, "is": {"Icelandic", "isl"}, "it": {"Italian", "ita"},
	"ja": {"Japanese", "jpn"}, "ko": {"Korean", "kor"}, "lt": {"Lithuanian", "lit"}, "lv": {"Latvian", "lav"},
	"ms": {"Malay", "msa"}, "nb": {"Norwegian Bokmål", "nob"}, "nl": {"Dutch", "nld"}, "no": {"Norwegian", "nor"},
	"pl": {"Polish", "pol"}, "pt": {"Portuguese", "por"}, "ro": {"Romanian", "ron"}, "ru": {"Russian", "rus"},
	"sk": {"Slovak", "slk"}, "sl": {"Slovenian", "slv"}, "sr": {"Serbian", "srp"}, "sv": {"Swedish", "swe"},
	"th": {"Thai", "tha"}, "tr": {"Turkish", "tur"}, "uk": {"Ukrainian", "ukr"}, "vi": {"Vietnamese", "vie"},
	"yi": {"Yiddish", "yid"}, "zh": {"Chinese", "zho"},
}

var countryNames = map[string][2]string{
	"AR": {"Argentina", "ARG"}, "AT": {"Austria", "AUT"}, "AU": {"Australia", "AUS"}, "BE": {"Belgium", "BEL"},
	"BR": {"Brazil", "BRA"}, "CA": {"Canada", "CAN"}, "CH": {"Switzerland", "CHE"}, "CN": {"China", "CHN"},
	"CZ": {"Czechia", "CZE"}, "DE": {"Germany", "DEU"}, "DK": {"Denmark", "DNK"}, "ES": {"Spain", "ESP"},
	"FI": {"Finland", "FIN"}, "FR": {"France", "FRA"}, "GB": {"United Kingdom", "GBR"}, "GR": {"Greece", "GRC"},
	"HK": {"Hong Kong SAR China", "HKG"}, "HU": {"Hungary", "HUN"}, "IE": {"Ireland", "IRL"}, "IL": {"Israel", "ISR"},
	"IN": {"India", "IND"}, "IT": {"Italy", "ITA"}, "JP": {"Japan", "JPN"}, "KR": {"South Korea", "KOR"},
	"MX": {"Mexico", "MEX"}, "NL": {"Netherlands", "NLD"}, "NO": {"Norway", "NOR"}, "NZ": {"New Zealand", "NZL"},
	"PL": {"Poland", "POL"}, "PT": {"Portugal", "PRT"}, "RU": {"Russia", "RUS"}, "SE": {"Sweden", "SWE"},
	"SK": {"Slovakia", "SVK"}, "TR": {"Türkiye", "TUR"}, "TW": {"Taiwan", "TWN"}, "UA": {"Ukraine", "UKR"},
	"US": {"United States", "USA"}, "ZA": {"South Africa", "ZAF"},
}

var scriptNames = map[string]string{
	"Latn": "Latin", "Cyrl": "Cyrillic", "Arab": "Arabic", "Hans": "Simplified", "Hant": "Traditional",
	"Grek": "Greek", "Hebr": "Hebrew", "Jpan": "Japanese", "Kore": "Korean",
}

// displayName is Locale.getDisplayName in English.
func (l locale) displayName() string {
	name := l.lang
	if n, ok := languageNames[l.lang]; ok {
		name = n[0]
	}
	var qual []string
	if l.script != "" {
		if n, ok := scriptNames[l.script]; ok {
			qual = append(qual, n)
		} else {
			qual = append(qual, l.script)
		}
	}
	if l.country != "" {
		if n, ok := countryNames[l.country]; ok {
			qual = append(qual, n[0])
		} else {
			qual = append(qual, l.country)
		}
	}
	if l.variant != "" {
		qual = append(qual, l.variant)
	}
	if name == "" {
		if len(qual) == 0 {
			return ""
		}
		name, qual = qual[0], qual[1:]
	}
	if len(qual) > 0 {
		name += " (" + strings.Join(qual, ", ") + ")"
	}
	return name
}

// standardLocales are Locale's constants.
var standardLocales = []struct {
	name string
	l    locale
}{
	{"ENGLISH", locale{lang: "en"}}, {"FRENCH", locale{lang: "fr"}}, {"GERMAN", locale{lang: "de"}},
	{"ITALIAN", locale{lang: "it"}}, {"JAPANESE", locale{lang: "ja"}}, {"KOREAN", locale{lang: "ko"}},
	{"CHINESE", locale{lang: "zh"}}, {"SIMPLIFIED_CHINESE", locale{lang: "zh", country: "CN"}},
	{"TRADITIONAL_CHINESE", locale{lang: "zh", country: "TW"}}, {"FRANCE", locale{lang: "fr", country: "FR"}},
	{"GERMANY", locale{lang: "de", country: "DE"}}, {"ITALY", locale{lang: "it", country: "IT"}},
	{"JAPAN", locale{lang: "ja", country: "JP"}}, {"KOREA", locale{lang: "ko", country: "KR"}},
	{"UK", locale{lang: "en", country: "GB"}}, {"US", locale{lang: "en", country: "US"}},
	{"CANADA", locale{lang: "en", country: "CA"}}, {"CANADA_FRENCH", locale{lang: "fr", country: "CA"}},
	{"ROOT", locale{}}, {"CHINA", locale{lang: "zh", country: "CN"}}, {"PRC", locale{lang: "zh", country: "CN"}},
	{"TAIWAN", locale{lang: "zh", country: "TW"}},
}

// newLocale makes a Locale object.
func (t *Thread) newLocale(l locale) *Object {
	o := t.vm.alloc(t.vm.mustLoad("java/util/Locale"))
	o.native = &l
	return o
}

// localeOf returns a Locale argument's payload, or the default locale's
// for null.
func (t *Thread) localeOf(o *Object) locale {
	if o == nil {
		return t.defaultLocale()
	}
	if l, ok := o.native.(*locale); ok {
		return *l
	}
	return locale{}
}

func (t *Thread) defaultLocaleObj() *Object {
	vm := t.vm
	vm.libMu.Lock()
	defer vm.libMu.Unlock()
	if vm.locale == nil {
		vm.locale = t.newLocale(systemLocale())
	}
	return vm.locale
}

func (t *Thread) defaultLocale() locale { return *t.defaultLocaleObj().native.(*locale) }

func init() {
	const loc = "java/util/Locale"
	const s = "Ljava/lang/String;"
	clinits[loc] = func(t *Thread, c *Class) *Object {
		for _, k := range standardLocales {
			setStatic(c, k.name, Ref(t.newLocale(k.l)))
		}
		return nil
	}
	l := func(a []Value) *locale { return a[0].R.native.(*locale) }
	strArg := func(t *Thread, v Value) (string, *Object) {
		if v.R == nil {
			return "", t.npe("")
		}
		return GoString(v.R), nil
	}
	ctor := func(n int) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			var p [3]string
			for i := 0; i < n; i++ {
				v, exc := strArg(t, a[i+1])
				if exc != nil {
					return void, exc
				}
				p[i] = v
			}
			x := newLocaleOf(p[0], p[1], p[2])
			a[0].R.native = &x
			return void, nil
		})
	}
	of := func(n int) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			var p [3]string
			for i := 0; i < n; i++ {
				v, exc := strArg(t, a[i])
				if exc != nil {
					return Value{}, exc
				}
				p[i] = v
			}
			return Ref(t.newLocale(newLocaleOf(p[0], p[1], p[2]))), nil
		})
	}
	str := func(f func(l locale) string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(f(*l(a))), nil })
	}
	strIn := func(f func(l locale) string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			return t.str(f(*l(a))), nil
		})
	}
	dispLang := func(l locale) string {
		if n, ok := languageNames[l.lang]; ok {
			return n[0]
		}
		return l.lang
	}
	dispCountry := func(l locale) string {
		if n, ok := countryNames[l.country]; ok {
			return n[0]
		}
		return l.country
	}
	dispScript := func(l locale) string {
		if n, ok := scriptNames[l.script]; ok {
			return n
		}
		return l.script
	}
	reg(loc,
		"<init>("+s+s+s+")V", ctor(3),
		"<init>("+s+s+")V", ctor(2),
		"<init>("+s+")V", ctor(1),
		"of("+s+s+s+")Ljava/util/Locale;", of(3),
		"of("+s+s+")Ljava/util/Locale;", of(2),
		"of("+s+")Ljava/util/Locale;", of(1),
		"getDefault()Ljava/util/Locale;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.defaultLocaleObj()), nil }),
		"setDefault(Ljava/util/Locale;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("Can't set default locale to NULL")
			}
			t.vm.libMu.Lock()
			t.vm.locale = a[0].R
			t.vm.libMu.Unlock()
			return void, nil
		}),
		"getAvailableLocales()[Ljava/util/Locale;", nat(func(t *Thread, a []Value) (Value, *Object) {
			var out []*Object
			out = append(out, t.newLocale(locale{}))
			for _, k := range standardLocales {
				if k.name != "ROOT" && k.name != "PRC" && k.name != "CHINA" {
					out = append(out, t.newLocale(k.l))
				}
			}
			return Ref(t.vm.NewObjectArray(loc, out)), nil
		}),
		"getLanguage()"+s, str(func(l locale) string { return l.lang }),
		"getScript()"+s, str(func(l locale) string { return l.script }),
		"getCountry()"+s, str(func(l locale) string { return l.country }),
		"getVariant()"+s, str(func(l locale) string { return l.variant }),
		"hasExtensions()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"stripExtensions()Ljava/util/Locale;", nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
		"getExtension(C)"+s, nat(func(t *Thread, a []Value) (Value, *Object) { return Value{}, nil }),
		"getUnicodeLocaleType("+s+")"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			return Value{}, nil
		}),
		"toString()"+s, str(func(l locale) string { return l.String() }),
		"toLanguageTag()"+s, str(func(l locale) string { return l.tag() }),
		"forLanguageTag("+s+")Ljava/util/Locale;", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := strArg(t, a[0])
			if exc != nil {
				return Value{}, exc
			}
			return Ref(t.newLocale(parseLanguageTag(v))), nil
		}),
		"caseFoldLanguageTag("+s+")"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := strArg(t, a[0])
			if exc != nil {
				return Value{}, exc
			}
			parts := strings.Split(v, "-")
			for i, p := range parts {
				switch {
				case i > 0 && len(p) == 4 && isAlpha(p):
					parts[i] = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
				case i > 0 && len(p) == 2 && isAlpha(p):
					parts[i] = strings.ToUpper(p)
				default:
					parts[i] = strings.ToLower(p)
				}
			}
			return t.str(strings.Join(parts, "-")), nil
		}),
		"getISO3Language()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			x := l(a)
			if len(x.lang) == 3 || x.lang == "" {
				return t.str(x.lang), nil
			}
			if n, ok := languageNames[x.lang]; ok {
				return t.str(n[1]), nil
			}
			return Value{}, t.throwNew("java/util/MissingResourceException", "Couldn't find 3-letter language code for "+x.lang)
		}),
		"getISO3Country()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			x := l(a)
			if len(x.country) == 3 || x.country == "" {
				return t.str(x.country), nil
			}
			if n, ok := countryNames[x.country]; ok {
				return t.str(n[1]), nil
			}
			return Value{}, t.throwNew("java/util/MissingResourceException", "Couldn't find 3-letter country code for "+x.country)
		}),
		"getDisplayLanguage()"+s, str(dispLang),
		"getDisplayLanguage(Ljava/util/Locale;)"+s, strIn(dispLang),
		"getDisplayScript()"+s, str(dispScript),
		"getDisplayScript(Ljava/util/Locale;)"+s, strIn(dispScript),
		"getDisplayCountry()"+s, str(dispCountry),
		"getDisplayCountry(Ljava/util/Locale;)"+s, strIn(dispCountry),
		"getDisplayVariant()"+s, str(func(l locale) string { return l.variant }),
		"getDisplayVariant(Ljava/util/Locale;)"+s, strIn(func(l locale) string { return l.variant }),
		"getDisplayName()"+s, str(func(l locale) string { return l.displayName() }),
		"getDisplayName(Ljava/util/Locale;)"+s, strIn(func(l locale) string { return l.displayName() }),
		"clone()Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.newLocale(*l(a))), nil }),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			x := l(a)
			h := int32(17)
			for _, p := range []string{x.lang, x.script, x.country, x.variant} {
				h = 31*h + javaStringHash(p)
			}
			return Int(h), nil
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Bool(false), nil
			}
			o, ok := a[1].R.native.(*locale)
			return Bool(ok && *o == *l(a)), nil
		}),
	)
}
