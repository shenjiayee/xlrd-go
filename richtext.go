package xlrd

import (
	"io"
	"slices"
)

// RichTextRun 表示从 Offset 开始使用指定字体。BIFF8 的偏移量按 UTF-16 码元计数。
type RichTextRun struct{ Offset, FontIndex int }

// RichText 返回字符级字体列表的副本，未指定的部分沿用单元格字体。
func (s *Sheet) RichText(row, col int) []RichTextRun {
	c, ok := s.find(row, col)
	if !ok || c.kind != Text {
		return nil
	}
	if c.bits&inlineText == 0 && s.book != nil {
		return slices.Clone(s.book.richStrings[uint32(c.bits)])
	}
	return slices.Clone(s.rich[Position{row, col}])
}

// Formatting runs can cross CONTINUE boundaries without an encoding byte.
func (r *stringReader) readBytes(dst []byte) error {
	for len(dst) > 0 {
		if len(r.data) == 0 {
			if err := r.advance(); err != nil {
				return err
			}
		}
		n := copy(dst, r.data)
		dst, r.data = dst[n:], r.data[n:]
	}
	return nil
}

func (s *Sheet) inlineLabel(records *records, data []byte, rstring bool, pos Position) (string, error) {
	if len(data) < 2 {
		return "", io.ErrUnexpectedEOF
	}
	more, err := records.continuations()
	if err != nil {
		return "", err
	}
	reader := stringReader{data, more}
	var text string
	var runs []RichTextRun
	size := 2
	if s.version >= 80 {
		text, err = reader.readRich(&runs)
	} else {
		size = 1
		raw := make([]byte, int(le.Uint16(data)))
		reader.data = data[2:]
		if err = reader.readBytes(raw); err == nil {
			text, err = s.text(raw)
		}
	}
	if err != nil {
		return "", err
	}
	if rstring {
		read := func() (int, error) {
			var buf [2]byte
			err := reader.readBytes(buf[:size])
			return int(le.Uint16(buf[:])), err
		}
		count, err := read()
		if err != nil {
			return "", err
		}
		for range count {
			start, err := read()
			if err != nil {
				return "", err
			}
			font, err := read()
			if err != nil {
				return "", err
			}
			runs = append(runs, RichTextRun{start, font})
		}
	}
	if len(runs) > 0 {
		if s.rich == nil {
			s.rich = make(map[Position][]RichTextRun)
		}
		s.rich[pos] = runs
	}
	return text, nil
}
