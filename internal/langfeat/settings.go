package langfeat

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// SettingsFile is the file of a checkout of JetBrains/kotlin that declares
// the language features (enum class LanguageFeature) and the latest stable
// language version, relative to the checkout.
const SettingsFile = "core/language.version-settings/src/org/jetbrains/kotlin/config/LanguageVersionSettings.kt"

var (
	featureRE      = regexp.MustCompile(`(?m)^    ([A-Z]\w*)\(\s*(?:sinceVersion\s*=\s*)?(?:KOTLIN_(\d+)_(\d+)|(null))\b`)
	latestStableRE = regexp.MustCompile(`val LATEST_STABLE\s*=\s*KOTLIN_(\d+)_(\d+)`)
)

// ParseSettings parses the source of SettingsFile: for each language
// feature, whether it is on by default, its sinceVersion being the latest
// stable language version or earlier.
func ParseSettings(src string) (map[string]bool, error) {
	m := latestStableRE.FindStringSubmatch(src)
	if m == nil {
		return nil, fmt.Errorf("%s: no LATEST_STABLE", SettingsFile)
	}
	latest := version(m[1], m[2])
	// The features are the enum's entries, before its first ;.
	start := strings.Index(src, "enum class LanguageFeature(")
	if start < 0 {
		return nil, fmt.Errorf("%s: no enum class LanguageFeature", SettingsFile)
	}
	src = src[start:]
	if end := strings.Index(src, "\n    ;"); end >= 0 {
		src = src[:end]
	}
	on := map[string]bool{}
	for _, m := range featureRE.FindAllStringSubmatch(src, -1) {
		on[m[1]] = m[4] == "" && version(m[2], m[3]) <= latest
	}
	if len(on) == 0 {
		return nil, fmt.Errorf("%s: no language features", SettingsFile)
	}
	return on, nil
}

func version(major, minor string) int {
	a, _ := strconv.Atoi(major)
	b, _ := strconv.Atoi(minor)
	return a*100 + b
}
