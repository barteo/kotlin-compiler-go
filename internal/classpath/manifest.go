package classpath

import (
	"archive/zip"
	"io"
	"net/url"
	"path/filepath"
	"strings"
)

// ReadManifest reads the main section of a jar's META-INF/MANIFEST.MF:
// its attributes by name, with continuation lines joined. A jar with no
// manifest has none.
func ReadManifest(jar string) (map[string]string, error) {
	zr, err := zip.OpenReader(jar)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if !strings.EqualFold(f.Name, "META-INF/MANIFEST.MF") {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			return nil, err
		}
		return ParseManifest(string(data)), nil
	}
	return map[string]string{}, nil
}

// ParseManifest parses a manifest's main section, which ends at its
// first empty line. A line that starts with a space continues the line
// before it.
func ParseManifest(s string) map[string]string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	attrs := map[string]string{}
	var last string
	for _, line := range strings.Split(s, "\n") {
		if line == "" {
			break
		}
		if line[0] == ' ' {
			if last != "" {
				attrs[last] += line[1:]
			}
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			last = ""
			continue
		}
		last = name
		attrs[name] = strings.TrimPrefix(value, " ")
	}
	return attrs
}

// ManifestClassPath resolves a jar manifest's Class-Path, relative URLs
// separated by spaces, against the jar's directory, as java does. URLs
// of schemes other than file are left out.
func ManifestClassPath(jar, classPath string) []string {
	var paths []string
	dir := filepath.Dir(jar)
	for _, ref := range strings.Fields(classPath) {
		u, err := url.Parse(ref)
		if err != nil {
			continue
		}
		if u.Scheme != "" && u.Scheme != "file" {
			continue
		}
		p := filepath.FromSlash(u.Path)
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		paths = append(paths, p)
	}
	return paths
}
