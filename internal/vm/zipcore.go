package vm

import (
	"bytes"
	"compress/flate"
	"errors"
	"fmt"
	"hash"
	"hash/adler32"
	"io"
)

// This file has the engines of java.util.zip's Inflater and Deflater, on
// compress/flate, with zlib's wrapper done here: Go's compress/zlib can't
// stop for a preset dictionary or say how much input it used.

// inflater is an Inflater's engine. Go's decompressor pulls its input
// and can't pause when the input runs out, as zlib can, so it runs in a
// goroutine that blocks for more input; inflate and the goroutine take
// turns, one waiting on a channel while the other works.
type inflater struct {
	nowrap bool
	in     []byte // input the decompressor hasn't taken
	pend   []byte // output made but not returned yet
	dict   []byte

	started, done bool // the goroutine started; it exited
	waitIn        bool // it waits for input
	needDict      bool // it waits for a dictionary
	eof           bool // the stream ended
	ended         bool // end() was called
	err           error
	req           int // the output the current request asks for
	cmd           chan int
	resp          chan infResp
	adler, dictID uint32
	read, written int64
}

type infResp struct {
	kind int
	data []byte
	eof  bool
	err  error
}

const (
	infData = iota
	infNeedInput
	infNeedDict
	infErr
)

var errInfEnded = errors.New("inflater ended")

func newInflater(nowrap bool) *inflater { return &inflater{nowrap: nowrap, adler: 1} }

// infSrc is the decompressor's input: an io.ByteReader, so flate takes
// only the bytes it needs and the rest stay for getRemaining.
type infSrc struct{ z *inflater }

// wait tells inflate the goroutine is blocked and waits for its next
// request; it reports false once the inflater is ended.
func (s infSrc) wait(kind int) bool {
	s.z.resp <- infResp{kind: kind}
	n, ok := <-s.z.cmd
	s.z.req = n
	return ok
}

func (s infSrc) ReadByte() (byte, error) {
	for len(s.z.in) == 0 {
		if !s.wait(infNeedInput) {
			return 0, errInfEnded
		}
	}
	b := s.z.in[0]
	s.z.in = s.z.in[1:]
	s.z.read++
	return b, nil
}

func (s infSrc) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for len(s.z.in) == 0 {
		if !s.wait(infNeedInput) {
			return 0, errInfEnded
		}
	}
	n := copy(p, s.z.in)
	s.z.in = s.z.in[n:]
	s.z.read += int64(n)
	return n, nil
}

// dataFormatError is the message of a DataFormatException.
type dataFormatError string

func (e dataFormatError) Error() string { return string(e) }

func (z *inflater) run() {
	src := infSrc{z}
	fail := func(err error) {
		if err == errInfEnded {
			return
		}
		var ce flate.CorruptInputError
		if errors.As(err, &ce) {
			err = dataFormatError(fmt.Sprintf("invalid compressed data at offset %d", int64(ce)))
		}
		z.resp <- infResp{kind: infErr, err: err}
	}
	var hdr [4]byte
	if !z.nowrap {
		if _, err := io.ReadFull(src, hdr[:2]); err != nil {
			fail(err)
			return
		}
		switch {
		case (uint16(hdr[0])<<8|uint16(hdr[1]))%31 != 0:
			fail(dataFormatError("incorrect header check"))
			return
		case hdr[0]&0x0F != 8:
			fail(dataFormatError("unknown compression method"))
			return
		case hdr[0]>>4 > 7:
			fail(dataFormatError("invalid window size"))
			return
		}
		if hdr[1]&0x20 != 0 {
			if _, err := io.ReadFull(src, hdr[:4]); err != nil {
				fail(err)
				return
			}
			z.dictID = uint32(hdr[0])<<24 | uint32(hdr[1])<<16 | uint32(hdr[2])<<8 | uint32(hdr[3])
			z.adler = z.dictID
			if !src.wait(infNeedDict) {
				return
			}
		}
	}
	fr := flate.NewReaderDict(src, z.dict)
	ad := adler32.New()
	for {
		buf := make([]byte, min(max(z.req, 1), 64<<10))
		k, err := fr.Read(buf)
		if err != nil && err != io.EOF {
			fail(err)
			return
		}
		ad.Write(buf[:k])
		z.adler = ad.Sum32()
		eof := err == io.EOF
		if eof && !z.nowrap {
			if _, err := io.ReadFull(src, hdr[:4]); err != nil {
				fail(err)
				return
			}
			if uint32(hdr[0])<<24|uint32(hdr[1])<<16|uint32(hdr[2])<<8|uint32(hdr[3]) != ad.Sum32() {
				fail(dataFormatError("incorrect data check"))
				return
			}
		}
		if k == 0 && !eof {
			continue
		}
		z.resp <- infResp{kind: infData, data: buf[:k], eof: eof}
		if eof {
			return
		}
		n, ok := <-z.cmd
		if !ok {
			return
		}
		z.req = n
	}
}

// inflate fills b with output, as Inflater.inflate; 0 means it needs
// input or a dictionary, or the stream ended.
func (z *inflater) inflate(b []byte) (int, error) {
	if len(z.pend) > 0 {
		n := copy(b, z.pend)
		z.pend = z.pend[n:]
		z.written += int64(n)
		return n, nil
	}
	if z.err != nil {
		return 0, z.err
	}
	if z.eof || z.needDict || len(b) == 0 || (z.waitIn && len(z.in) == 0) {
		return 0, nil
	}
	z.req = len(b)
	if !z.started {
		z.started = true
		z.cmd = make(chan int)
		z.resp = make(chan infResp)
		go z.run()
	} else {
		z.cmd <- len(b)
	}
	r := <-z.resp
	z.waitIn = false
	switch r.kind {
	case infNeedInput:
		z.waitIn = true
	case infNeedDict:
		z.needDict = true
	case infErr:
		z.err, z.done = r.err, true
		return 0, r.err
	case infData:
		n := copy(b, r.data)
		z.pend = r.data[n:]
		z.written += int64(n)
		if r.eof {
			z.eof, z.done = true, true
		}
		return n, nil
	}
	return 0, nil
}

func (z *inflater) setInput(b []byte) { z.in = bytes.Clone(b) }

func (z *inflater) finished() bool { return z.eof && len(z.pend) == 0 }

func (z *inflater) needsInput() bool { return len(z.in) == 0 }

// setDictionary gives the dictionary; it reports false if it's not the
// one the stream asks for.
func (z *inflater) setDictionary(d []byte) bool {
	if z.needDict {
		if adler32.Checksum(d) != z.dictID {
			return false
		}
		z.needDict = false
		z.dict = bytes.Clone(d)
		return true
	}
	if z.started && !z.nowrap {
		return false
	}
	z.dict = bytes.Clone(d)
	return true
}

// stop ends the goroutine, which waits on cmd whenever this runs.
func (z *inflater) stop() {
	if z.started && !z.done {
		close(z.cmd)
	}
	z.done = true
}

func (z *inflater) end() {
	z.stop()
	z.ended = true
}

func (z *inflater) reset() {
	z.stop()
	*z = inflater{nowrap: z.nowrap, adler: 1}
}

// deflater is a Deflater's engine: a flate.Writer writing into a buffer
// that deflate empties.
type deflater struct {
	level, strategy int
	nowrap          bool
	in              []byte
	out             bytes.Buffer
	w               *flate.Writer
	dict            []byte
	finishReq       bool // finish() was called
	closed          bool // the stream's end is written
	ended           bool
	ad              hash.Hash32
	read, written   int64
}

func newDeflater(level int, nowrap bool) *deflater {
	return &deflater{level: level, nowrap: nowrap, ad: adler32.New()}
}

func (d *deflater) writer() *flate.Writer {
	if d.w != nil {
		return d.w
	}
	level := d.level
	if d.strategy == 2 { // HUFFMAN_ONLY
		level = flate.HuffmanOnly
	}
	if !d.nowrap {
		// zlib's header: the level's FLEVEL, and FDICT.
		flevel := byte(2)
		switch {
		case d.level == 0 || d.level == 1:
			flevel = 0
		case d.level >= 2 && d.level <= 5:
			flevel = 1
		case d.level >= 7:
			flevel = 3
		}
		cmf, flg := byte(0x78), flevel<<6
		if d.dict != nil {
			flg |= 0x20
		}
		flg += 31 - byte((uint16(cmf)<<8|uint16(flg))%31)
		d.out.Write([]byte{cmf, flg})
		if d.dict != nil {
			id := adler32.Checksum(d.dict)
			d.out.Write([]byte{byte(id >> 24), byte(id >> 16), byte(id >> 8), byte(id)})
		}
	}
	d.w, _ = flate.NewWriterDict(&d.out, level, d.dict)
	return d.w
}

// deflate compresses the input and fills b with output, as
// Deflater.deflate with a flush mode.
func (d *deflater) deflate(b []byte, flush int) int {
	if !d.closed {
		w := d.writer()
		if len(d.in) > 0 {
			w.Write(d.in)
			d.ad.Write(d.in)
			d.read += int64(len(d.in))
			d.in = nil
		}
		switch {
		case d.finishReq:
			w.Close()
			if !d.nowrap {
				s := d.ad.Sum32()
				d.out.Write([]byte{byte(s >> 24), byte(s >> 16), byte(s >> 8), byte(s)})
			}
			d.closed = true
		case flush == 2 || flush == 3: // SYNC_FLUSH, FULL_FLUSH
			w.Flush()
		}
	}
	n := copy(b, d.out.Bytes())
	d.out.Next(n)
	d.written += int64(n)
	return n
}

func (d *deflater) setInput(b []byte) { d.in = bytes.Clone(b) }

func (d *deflater) finished() bool { return d.closed && d.out.Len() == 0 }

func (d *deflater) needsInput() bool { return len(d.in) == 0 }

func (d *deflater) adler() uint32 {
	if d.dict != nil && d.read == 0 {
		return adler32.Checksum(d.dict)
	}
	return d.ad.Sum32()
}

func (d *deflater) reset() {
	*d = deflater{level: d.level, strategy: d.strategy, nowrap: d.nowrap, ad: adler32.New()}
}
