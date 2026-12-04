package ic

import (
	"encoding/binary"
	"hash"
	"hash/fnv"
	"math"
	"reflect"
	"slices"
)

// hasher hashes values deeply and deterministically: the values pointers
// point to, maps in key order, and no addresses.
type hasher struct {
	h   hash.Hash64
	buf [8]byte
}

func newHasher() *hasher { return &hasher{h: fnv.New64a()} }

func (h *hasher) sum() uint64 { return h.h.Sum64() }

func (h *hasher) uint(n uint64) {
	binary.LittleEndian.PutUint64(h.buf[:], n)
	h.h.Write(h.buf[:])
}

func (h *hasher) str(s string) {
	h.uint(uint64(len(s)))
	h.h.Write([]byte(s))
}

func (h *hasher) bytes(b []byte) {
	h.uint(uint64(len(b)))
	h.h.Write(b)
}

// value hashes v, of any type, deeply.
func (h *hasher) value(v any) { h.rv(reflect.ValueOf(v), 0) }

func (h *hasher) rv(v reflect.Value, depth int) {
	if depth > 64 {
		h.str("<deep>")
		return
	}
	if !v.IsValid() {
		h.str("<nil>")
		return
	}
	switch v.Kind() {
	case reflect.Bool:
		if v.Bool() {
			h.uint(1)
		} else {
			h.uint(0)
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		h.uint(uint64(v.Int()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		h.uint(v.Uint())
	case reflect.Float32, reflect.Float64:
		h.uint(math.Float64bits(v.Float()))
	case reflect.String:
		h.str(v.String())
	case reflect.Slice, reflect.Array:
		if v.Kind() == reflect.Slice && v.Type().Elem().Kind() == reflect.Uint8 {
			h.bytes(v.Bytes())
			return
		}
		h.uint(uint64(v.Len()))
		for i := range v.Len() {
			h.rv(v.Index(i), depth+1)
		}
	case reflect.Map:
		keys := v.MapKeys()
		type kv struct {
			k uint64
			v reflect.Value
		}
		sorted := make([]kv, len(keys))
		for i, k := range keys {
			kh := newHasher()
			kh.rv(k, depth+1)
			sorted[i] = kv{kh.sum(), k}
		}
		slices.SortFunc(sorted, func(a, b kv) int {
			switch {
			case a.k < b.k:
				return -1
			case a.k > b.k:
				return 1
			}
			return 0
		})
		h.uint(uint64(len(sorted)))
		for _, e := range sorted {
			h.uint(e.k)
			h.rv(v.MapIndex(e.v), depth+1)
		}
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			h.str("<nil>")
			return
		}
		if v.Kind() == reflect.Interface {
			h.str(v.Elem().Type().String())
		}
		h.rv(v.Elem(), depth+1)
	case reflect.Struct:
		for i := range v.NumField() {
			h.rv(v.Field(i), depth+1)
		}
	default:
		// Functions, channels: not part of what is hashed.
		h.str(v.Kind().String())
	}
}
