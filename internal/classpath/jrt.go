package classpath

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// JRT is a JDK's module image seen as the jrt:/ file system sees it:
// /modules/<module>/<path> holds each resource of each module, and
// /packages/<package>/<module> each module of each package, with
// dots in the package's name.
type JRT struct {
	j       *jimage
	files   map[string]jrtFile  // by path
	dirs    map[string][]string // the names in each directory, sorted
	ModTime time.Time           // lib/modules's
}

type jrtFile struct {
	loc  uint64 // a jimageLoc
	size int64  // uncompressed
}

// OpenJRT opens the module image of the JDK at javaHome.
func OpenJRT(javaHome string) (*JRT, error) {
	path := filepath.Join(javaHome, "lib", "modules")
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	j, _, err := openJImage(path)
	if err != nil {
		if j != nil {
			j.close()
		}
		return nil, err
	}
	r := &JRT{j: j, files: map[string]jrtFile{}, dirs: map[string][]string{}, ModTime: fi.ModTime()}
	if err := r.index(); err != nil {
		j.close()
		return nil, err
	}
	return r, nil
}

// index reads every resource's location into the tree.
func (r *JRT) index() error {
	j := r.j
	const headerSize = 28
	var hb [headerSize]byte
	if _, err := j.f.ReadAt(hb[:], 0); err != nil {
		return err
	}
	tableLen := int64(binary.LittleEndian.Uint32(hb[16:]))
	locSize := int64(binary.LittleEndian.Uint32(hb[20:]))
	index := make([]byte, 8*tableLen+locSize)
	if _, err := j.f.ReadAt(index, headerSize); err != nil {
		return err
	}
	offsets, locs := index[4*tableLen:8*tableLen], index[8*tableLen:]
	seen := map[string]map[string]bool{}
	add := func(dir, name string) {
		for {
			if seen[dir] == nil {
				seen[dir] = map[string]bool{}
			}
			if seen[dir][name] {
				return
			}
			seen[dir][name] = true
			if dir == "/" {
				return
			}
			i := strings.LastIndexByte(dir, '/')
			parent := dir[:i]
			if parent == "" {
				parent = "/"
			}
			dir, name = parent, dir[i+1:]
		}
	}
	for i := range tableLen {
		loc := int(binary.LittleEndian.Uint32(offsets[4*i:]))
		var attrs [8]uint64
		for loc < len(locs) {
			b := locs[loc]
			kind := b >> 3
			if kind == attrEnd {
				break
			}
			n := int(b&7) + 1
			if loc+1+n > len(locs) {
				return fmt.Errorf("jrt: bad location")
			}
			var v uint64
			for _, c := range locs[loc+1 : loc+1+n] {
				v = v<<8 | uint64(c)
			}
			if kind < 8 {
				attrs[kind] = v
			}
			loc += 1 + n
		}
		var parts [4]string
		for k, a := range []int{attrModule, attrParent, attrBase, attrExtension} {
			s, err := j.str(attrs[a])
			if err != nil {
				return err
			}
			parts[k] = string(s)
		}
		module, parent, base, ext := parts[0], parts[1], parts[2], parts[3]
		if module == "" || module == "modules" || module == "packages" {
			continue // the image's own directory entries
		}
		name := base
		if ext != "" {
			name += "." + ext
		}
		dir := "/modules/" + module
		if parent != "" {
			dir += "/" + parent
		}
		size := attrs[attrUncompressed]
		at, ok := jimageLoc(attrs[attrOffset], attrs[attrUncompressed])
		if c := attrs[attrCompressed]; c != 0 {
			at, ok = jimageLoc(attrs[attrOffset], c)
		}
		if !ok {
			return fmt.Errorf("jrt: resource too large")
		}
		r.files[dir+"/"+name] = jrtFile{loc: at, size: int64(size)}
		add(dir, name)
		if parent != "" && ext == "class" {
			add("/packages/"+strings.ReplaceAll(parent, "/", "."), module)
		}
	}
	add("/", "modules")
	add("/", "packages")
	for d, names := range seen {
		ns := make([]string, 0, len(names))
		for n := range names {
			ns = append(ns, n)
		}
		sort.Strings(ns)
		r.dirs[d] = ns
	}
	return nil
}

// Stat reports whether a path is a directory or a file, and a file's
// size. A /packages/<package>/<module> link is a directory.
func (r *JRT) Stat(path string) (dir bool, size int64, ok bool) {
	if _, ok := r.dirs[path]; ok {
		return true, 0, true
	}
	if f, ok := r.files[path]; ok {
		return false, f.size, true
	}
	if strings.HasPrefix(path, "/packages/") && strings.Count(path, "/") == 3 {
		if _, ok := r.dirs["/modules/"+path[strings.LastIndexByte(path, '/')+1:]]; ok {
			return true, 0, true
		}
	}
	return false, 0, false
}

// List returns the names in a directory, sorted.
func (r *JRT) List(path string) ([]string, bool) {
	ns, ok := r.dirs[path]
	return ns, ok
}

// Read returns a file's bytes.
func (r *JRT) Read(path string) ([]byte, error) {
	f, ok := r.files[path]
	if !ok {
		return nil, os.ErrNotExist
	}
	e := r.j.entry(f.loc)
	return r.j.read(&e)
}

// Close closes the image.
func (r *JRT) Close() error { return r.j.close() }
