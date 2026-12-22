package esp

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"strings"

	"soulgem/internal/binread"
)

const (
	headerSize = 24

	flagDeleted    = 0x20
	flagDisabled   = 0x800
	flagCompressed = 0x40000
	flagLocalized  = 0x80 // TES4 only: FULL and friends are string-table ids

	groupTop          = 0
	groupCellBlock    = 2
	groupCellSubBlock = 3
	groupCellChildren = 6
)

// entry is one record or GRUP header. Both are 24 bytes and share their first
// four words; what the third and fourth mean depends on which it is.
type entry struct {
	sig  string
	off  int // start of the header
	size uint32
	// word1 is a record's flags or a group's label; word2 is a record's formID
	// or a group's type.
	word1, word2 uint32
}

func (e entry) isGroup() bool     { return e.sig == "GRUP" }
func (e entry) flags() uint32     { return e.word1 }
func (e entry) rawID() uint32     { return e.word2 }
func (e entry) label() uint32     { return e.word1 }
func (e entry) groupType() uint32 { return e.word2 }
func (e entry) body() int         { return e.off + headerSize }

// end is where the next sibling starts. A group's size covers its own header;
// a record's covers only its data.
func (e entry) end() int {
	if e.isGroup() {
		return e.off + int(e.size)
	}
	return e.body() + int(e.size)
}

func (e entry) labelSig() string {
	return string([]byte{byte(e.word1), byte(e.word1 >> 8), byte(e.word1 >> 16), byte(e.word1 >> 24)})
}

func readEntry(c *binread.Cursor) entry {
	e := entry{off: c.Off(), sig: string(c.Bytes(4))}
	e.size, e.word1, e.word2 = c.U32(), c.U32(), c.U32()
	c.Skip(8) // timestamp, version-control info, form version
	if e.isGroup() && e.size < headerSize {
		c.Fail("GRUP size %d is smaller than its header", e.size)
	}
	return e
}

// walk calls fn for every record or group directly inside [start, end),
// skipping over each one's contents.
func walk(c *binread.Cursor, start, end int, fn func(entry) error) error {
	c.Seek(start)
	for c.Off() < end && !c.Failed() {
		e := readEntry(c)
		if e.end() > end {
			c.Fail("%s at %d runs past its parent's end %d", e.sig, e.off, end)
		}
		if c.Failed() {
			break
		}
		if err := fn(e); err != nil {
			return err
		}
		c.Seek(e.end())
	}
	return c.Err()
}

// recordData returns a record's field bytes, inflating compressed records.
func recordData(data []byte, e entry) ([]byte, error) {
	raw := data[e.body():e.end()]
	if e.flags()&flagCompressed == 0 {
		return raw, nil
	}
	if len(raw) < 4 {
		return nil, fmt.Errorf("compressed %s %08X is only %d bytes", e.sig, e.rawID(), len(raw))
	}
	c := binread.New(e.sig, raw)
	size := int(c.U32())
	z, err := zlib.NewReader(bytes.NewReader(raw[4:]))
	if err != nil {
		return nil, fmt.Errorf("%s %08X: %w", e.sig, e.rawID(), err)
	}
	out := make([]byte, size)
	if _, err := io.ReadFull(z, out); err != nil {
		return nil, fmt.Errorf("%s %08X inflating %d bytes: %w", e.sig, e.rawID(), size, err)
	}
	return out, nil
}

type field struct {
	sig  string
	data []byte
}

// fields splits record data into subrecords. An XXXX field carries the real
// size of the one after it, whose own 16-bit size is then zero.
func fields(name string, data []byte) ([]field, error) {
	c := binread.New(name, data)
	var out []field
	var extended int
	for c.Remaining() > 0 && !c.Failed() {
		sig := string(c.Bytes(4))
		size := int(c.U16())
		if extended != 0 {
			size, extended = extended, 0
		}
		body := c.Bytes(size)
		if sig == "XXXX" {
			extended = int(binread.New(name, body).U32())
			continue
		}
		out = append(out, field{sig, body})
	}
	return out, c.Err()
}

func zstring(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

func lower(s string) string { return strings.ToLower(s) }
