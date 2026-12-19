package xlrd

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf16"
)

// Hyperlink records a target without following or opening it.
type Hyperlink struct {
	Range
	Type, URLOrPath, Description, Target, TextMark, QuickTip string
}

// HyperlinkAt returns the last link covering the given coordinate.
func (s *Sheet) HyperlinkAt(row, col int) (Hyperlink, bool) {
	for i := len(s.Hyperlinks) - 1; i >= 0; i-- {
		h := s.Hyperlinks[i]
		if row >= h.RowStart && row < h.RowEnd && col >= h.ColStart && col < h.ColEnd {
			return h, true
		}
	}
	return Hyperlink{}, false
}

type Note struct {
	Row, Col                      int
	Text, Author                  string
	Visible, RowHidden, ColHidden bool
}

func (s *Sheet) NoteAt(row, col int) (Note, bool) {
	n, ok := s.Notes[[2]int{row, col}]
	return n, ok
}

// NoteRichText 返回批注的字体分段副本。BIFF8 偏移量按 UTF-16 码元计数。
func (s *Sheet) NoteRichText(row, col int) []RichTextRun {
	return slices.Clone(s.noteRuns[Position{row, col}])
}

type noteText struct {
	text string
	runs []RichTextRun
}

type objects struct {
	id    uint16
	texts map[uint16]noteText
}

func (s *Sheet) annotation(id uint16, b []byte, r *records, o *objects) error {
	switch id {
	case 0x1b8: // HLINK
		h, err := parseLink(b)
		if err != nil {
			return err
		}
		s.Hyperlinks = append(s.Hyperlinks, h)
	case 0x800: // QUICKTIP
		if len(b) < 10 || len(s.Hyperlinks) == 0 {
			return nil
		}
		h := &s.Hyperlinks[len(s.Hyperlinks)-1]
		if h.Range == cellRange(b[2:]) {
			tip, err := wideText(b[10:])
			if err != nil {
				return err
			}
			h.QuickTip = tip
		}
	case 0x5d: // OBJ, first subrecord is ftCmo
		o.id = 0
		if s.version >= 80 && len(b) >= 8 && le.Uint16(b) == 0x15 && le.Uint16(b[4:]) == 25 {
			o.id = le.Uint16(b[6:])
		}
	case 0x1b6: // TXO
		if o.id == 0 {
			return nil
		}
		if len(b) < 14 {
			return io.ErrUnexpectedEOF
		}
		more, err := r.continuations()
		if err != nil {
			return err
		}
		reader := stringReader{more: more}
		length, size := int(le.Uint16(b[10:])), int(le.Uint16(b[12:]))
		text, err := reader.characters(length, 0)
		if err != nil {
			return err
		}
		if size%8 != 0 {
			return fmt.Errorf("invalid TXO run byte count %d", size)
		}
		var runs []RichTextRun
		for ; size > 0; size -= 8 {
			var raw [8]byte
			if err := reader.readBytes(raw[:]); err != nil {
				return err
			}
			runs = append(runs, RichTextRun{int(le.Uint16(raw[:])), int(le.Uint16(raw[2:]))})
		}
		// 与 xlrd.handle_txo 一致，去掉所有指向文本末尾的终止项。
		for len(runs) > 0 && runs[len(runs)-1].Offset == length {
			runs = runs[:len(runs)-1]
		}
		if o.texts == nil {
			o.texts = make(map[uint16]noteText)
		}
		o.texts[o.id] = noteText{text, runs}
		o.id = 0
	case 0x1c: // NOTE
		if len(b) < 6 {
			return io.ErrUnexpectedEOF
		}
		n := Note{Row: int(le.Uint16(b)), Col: int(le.Uint16(b[2:]))}
		flags := le.Uint16(b[4:])
		var runs []RichTextRun
		if s.version < 80 {
			text := append([]byte(nil), b[6:]...)
			for len(text) < int(flags) {
				code, part, err := r.next()
				if err != nil {
					return err
				}
				if code != 0x1c || len(part) < 7 || le.Uint16(part) != 65535 || int(le.Uint16(part[4:])) != len(part)-6 {
					return fmt.Errorf("invalid NOTE continuation")
				}
				text = append(text, part[6:]...)
			}
			if len(text) != int(flags) {
				return fmt.Errorf("invalid NOTE length")
			}
			value, err := s.text(text)
			if err != nil {
				return err
			}
			n.Text = value
			runs = []RichTextRun{{0, 0}}
		} else {
			if len(b) < 10 {
				return io.ErrUnexpectedEOF
			}
			n.Visible, n.RowHidden, n.ColHidden = flags&2 != 0, flags&128 != 0, flags&256 != 0
			obj, ok := o.texts[le.Uint16(b[6:])]
			if !ok {
				return nil
			}
			n.Text, runs = obj.text, obj.runs
			if le.Uint16(b[8:]) != 0 {
				reader := stringReader{data: b[8:]}
				author, err := reader.readString()
				if err != nil {
					return err
				}
				n.Author = author
			}
		}
		if s.Notes == nil {
			s.Notes = make(map[[2]int]Note)
		}
		pos := Position{n.Row, n.Col}
		if len(runs) > 0 {
			if s.noteRuns == nil {
				s.noteRuns = make(map[Position][]RichTextRun)
			}
			s.noteRuns[pos] = runs
		} else {
			delete(s.noteRuns, pos)
		}
		s.Notes[[2]int{n.Row, n.Col}] = n
	}
	return nil
}

func wideText(b []byte) (string, error) {
	if len(b)%2 != 0 {
		return "", io.ErrUnexpectedEOF
	}
	units := make([]uint16, 0, len(b)/2)
	for len(b) > 0 {
		c := le.Uint16(b)
		if c == 0 {
			break
		}
		units = append(units, c)
		b = b[2:]
	}
	return string(utf16.Decode(units)), nil
}

// Link fields have a mixture of character and byte length prefixes.
type linkReader struct {
	data []byte
	err  error
}

func (r *linkReader) take(n uint64) []byte {
	if r.err != nil || n > uint64(len(r.data)) {
		r.err = io.ErrUnexpectedEOF
		return nil
	}
	b := r.data[:n]
	r.data = r.data[n:]
	return b
}
func (r *linkReader) length() uint64 {
	b := r.take(4)
	if b == nil {
		return 0
	}
	return uint64(le.Uint32(b))
}
func (r *linkReader) wide(size uint64) string {
	b := r.take(size)
	if r.err != nil {
		return ""
	}
	value, err := wideText(b)
	r.err = err
	return value
}
func (r *linkReader) field() string { return r.wide(2 * r.length()) }

func parseLink(b []byte) (Hyperlink, error) {
	if len(b) < 32 {
		return Hyperlink{}, io.ErrUnexpectedEOF
	}
	h := Hyperlink{Range: cellRange(b), Type: "unknown"}
	if !h.Range.valid() {
		return h, fmt.Errorf("invalid hyperlink range")
	}
	flags := le.Uint32(b[28:])
	r := linkReader{data: b[32:]}
	if flags&0x14 != 0 {
		h.Description = r.field()
	}
	if flags&0x80 != 0 {
		h.Target = r.field()
	}
	switch {
	case flags&1 != 0 && flags&0x100 == 0:
		guid := r.take(16)
		switch {
		case bytes.Equal(guid, []byte{0xe0, 0xc9, 0xea, 0x79, 0xf9, 0xba, 0xce, 0x11, 0x8c, 0x82, 0, 0xaa, 0, 0x4b, 0xa9, 0xb}):
			h.Type = "url"
			h.URLOrPath = r.wide(r.length())
		case bytes.Equal(guid, []byte{3, 3, 0, 0, 0, 0, 0, 0, 0xc0, 0, 0, 0, 0, 0, 0, 0x46}):
			h.Type = "local file"
			levels := r.take(2)
			if levels == nil {
				return h, r.err
			}
			path := r.take(r.length())
			r.take(24)
			if r.length() != 0 {
				n := r.length()
				r.take(2)
				h.URLOrPath = r.wide(n)
			} else if r.err == nil {
				h.URLOrPath = strings.Repeat("..\\", int(le.Uint16(levels))) + strings.TrimSuffix(string(path), "\x00")
			}
		default:
			return h, r.err
		}
	case flags&0x101 == 0x101:
		h.Type = "unc"
		h.URLOrPath = r.field()
	case flags&8 != 0:
		h.Type = "workbook"
	}
	if flags&8 != 0 {
		h.TextMark = r.field()
	}
	return h, r.err
}
