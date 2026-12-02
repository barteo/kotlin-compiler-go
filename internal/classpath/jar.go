package classpath

import (
	"archive/zip"
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// jar is a jar's entries, from a file or from memory (closer is nil).
type jar struct {
	r      *zip.Reader
	closer io.Closer
}

func (j *jar) read(e *entry) ([]byte, error) {
	f := e.file.(*zip.File)
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	if f.UncompressedSize64 > 1<<30 {
		return io.ReadAll(rc)
	}
	// The entry's size is known: read it into a buffer of that size, not
	// one ReadAll grows and copies. The reader checks the CRC at its end,
	// which the last read reaches.
	data := make([]byte, f.UncompressedSize64)
	if _, err := io.ReadFull(rc, data); err != nil {
		return nil, err
	}
	var b [1]byte
	if n, err := rc.Read(b[:]); n != 0 || err != io.EOF {
		if err == nil || err == io.EOF {
			err = zip.ErrFormat
		}
		return nil, err
	}
	return data, nil
}

func (j *jar) close() error {
	if j.closer == nil {
		return nil
	}
	return j.closer.Close()
}

// addJar indexes a jar. Opening it reads only the central directory.
func (p *Path) addJar(path string, friend bool) error {
	r, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	p.addZip(&jar{r: &r.Reader, closer: r}, friend)
	return nil
}

// addJarBytes indexes a jar held in memory.
func (p *Path) addJarBytes(data []byte, friend bool) error {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	p.addZip(&jar{r: r}, friend)
	return nil
}

func (p *Path) addZip(j *jar, friend bool) {
	p.sources = append(p.sources, j)
	for _, f := range j.r.File {
		if isResource(f.Name) {
			p.addResource(f.Name, entry{src: j, file: f})
			continue
		}
		name, ok := strings.CutSuffix(f.Name, ".class")
		if !ok && !strings.HasSuffix(f.Name, "/") {
			p.addFile(f.Name, entry{src: j, file: f})
		}
		// Multi-release variants under META-INF/versions are ignored.
		if !ok || strings.HasPrefix(name, "META-INF/") || strings.HasSuffix(name, "module-info") {
			continue
		}
		p.add(name, entry{src: j, file: f, friend: friend})
	}
}

// EmbeddedPrefix starts a class path entry that names a jar held in
// memory, which RegisterEmbedded registered: embedded:kotlin-stdlib.jar.
const EmbeddedPrefix = "embedded:"

var (
	embeddedMu sync.Mutex
	embedded   = map[string][]byte{}
)

// RegisterEmbedded registers a jar held in memory, which the class path
// entry EmbeddedPrefix+name then names.
func RegisterEmbedded(name string, data []byte) {
	embeddedMu.Lock()
	defer embeddedMu.Unlock()
	embedded[name] = data
}

// Embedded returns the jar registered as name.
func Embedded(name string) ([]byte, bool) {
	embeddedMu.Lock()
	defer embeddedMu.Unlock()
	data, ok := embedded[name]
	return data, ok
}

type dir struct{}

func (dir) read(e *entry) ([]byte, error) { return os.ReadFile(e.file.(string)) }
func (dir) close() error                  { return nil }

func (p *Path) addDir(root string, friend bool) error {
	src := dir{}
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel := filepath.ToSlash(rel); isResource(rel) {
			p.addResource(rel, entry{src: src, file: path})
			return nil
		}
		if !strings.HasSuffix(path, ".class") {
			p.addFile(filepath.ToSlash(rel), entry{src: src, file: path})
			return nil
		}
		p.add(filepath.ToSlash(strings.TrimSuffix(rel, ".class")), entry{src: src, file: path, friend: friend})
		return nil
	})
}

// mem is a source of class files held in memory, such as those of kc's
// runtime library.
type mem struct{}

func (mem) read(e *entry) ([]byte, error) { return e.file.([]byte), nil }
func (mem) close() error                  { return nil }

// OpenBase is Open with the class files of base, by internal name, in
// place of a JDK: kc's runtime library, after the entries.
func OpenBase(base map[string][]byte, entries []string, friends ...string) (*Path, error) {
	p, err := Open("", entries, friends...)
	if err != nil {
		return nil, err
	}
	for name, data := range base {
		if _, dup := p.classes[name]; dup {
			if p.dups == nil {
				p.dups = map[string]bool{}
			}
			p.dups[name] = true
			continue
		}
		p.add(name, entry{src: mem{}, file: data})
	}
	return p, nil
}
