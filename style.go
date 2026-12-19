package xlrd

import (
	"fmt"
	"io"
)

// Font height is measured in twentieths of a point (twips).
type Font struct {
	Name                                                 string
	Height, Color, Weight, Escapement                    uint16
	Underline, Family, Charset                           byte
	Bold, Italic, Underlined, Strikeout, Outline, Shadow bool
}

// Edge stores the BIFF line style and palette index.
type Edge struct{ Style, Color byte }
type Border struct {
	Left, Right, Top, Bottom, Diagonal Edge
	DiagonalUp, DiagonalDown           bool
}
type Fill struct{ Pattern, Foreground, Background byte }
type Alignment struct {
	Horizontal, Vertical, Rotation, Indent, Direction byte
	Wrapped, ShrinkToFit                              bool
}

// XF is a raw extended format. Used contains the six attribute flags
// (number, font, alignment, border, fill, protection) in bits 0 through 5.
type XF struct {
	FontIndex, FormatID, Parent                 uint16
	Locked, FormulaHidden, IsStyle, LotusPrefix bool
	Used                                        byte
	Alignment                                   Alignment
	Border                                      Border
	Fill                                        Fill
}

func parseXF(v int, b []byte) (XF, error) {
	var x XF
	if len(b) < 4 {
		return x, io.ErrUnexpectedEOF
	}
	if v < 30 {
		x.Used = 63
		x.Fill.Foreground, x.Fill.Background = 8, 9
		x.FontIndex = uint16(b[0])
		x.FormatID = uint16(b[2] & 63)
		x.Locked = b[2]&64 != 0
		x.FormulaHidden = b[2]&128 != 0
		x.Alignment.Horizontal = b[3] & 7
		x.Alignment.Vertical = 2
		for i, edge := range []*Edge{&x.Border.Left, &x.Border.Right, &x.Border.Top, &x.Border.Bottom} {
			if b[3]&(8<<i) != 0 {
				*edge = Edge{1, 8}
			}
		}
		if b[3]&128 != 0 {
			x.Fill.Pattern = 17
		}
		return x, nil
	}
	if len(b) < 12 {
		return x, io.ErrUnexpectedEOF
	}
	flags := le.Uint16(b[2:])
	align, used := b[4], b[5]
	x.FontIndex, x.FormatID = uint16(b[0]), uint16(b[1])
	if v == 30 {
		flags = uint16(b[2]&15) | le.Uint16(b[4:])&0xfff0
		used = b[3]
	}
	if v >= 50 {
		if len(b) < 16 {
			return x, io.ErrUnexpectedEOF
		}
		x.FontIndex, x.FormatID, flags = le.Uint16(b), le.Uint16(b[2:]), le.Uint16(b[4:])
		align, used = b[6], b[7]
	}
	x.Locked, x.FormulaHidden, x.IsStyle, x.LotusPrefix = flags&1 != 0, flags&2 != 0, flags&4 != 0, flags&8 != 0
	x.Parent = flags >> 4
	a := &x.Alignment
	a.Horizontal, a.Wrapped, a.Vertical = align&7, align&8 != 0, (align>>4)&7
	rotation := [4]byte{0, 255, 90, 180}
	edge := func(style, color uint32) Edge { return Edge{byte(style & 15), byte(color & 127)} }
	switch {
	case v >= 80:
		if len(b) < 20 {
			return x, io.ErrUnexpectedEOF
		}
		a.Rotation, a.Indent, a.ShrinkToFit, a.Direction = b[7], b[8]&15, b[8]&16 != 0, b[8]>>6
		used = b[9]
		l, h, f := le.Uint32(b[10:]), le.Uint32(b[14:]), le.Uint16(b[18:])
		x.Border = Border{edge(l, l>>16), edge(l>>4, l>>23), edge(l>>8, h), edge(l>>12, h>>7), edge(h>>21, h>>14), l>>31 != 0, l&(1<<30) != 0}
		x.Fill = Fill{byte(h >> 26), byte(f & 127), byte(f >> 7 & 127)}
	case v >= 50:
		a.Rotation = rotation[used&3]
		f, h := le.Uint32(b[8:]), le.Uint32(b[12:])
		x.Fill = Fill{byte(f >> 16 & 63), byte(f & 127), byte(f >> 7 & 127)}
		x.Border.Left = edge(h>>3&7, h>>16)
		x.Border.Right = edge(h>>6&7, h>>23)
		x.Border.Top = edge(h&7, h>>9)
		x.Border.Bottom = edge(f>>22&7, f>>25)
	default:
		a.Vertical &= 3
		if v == 30 {
			a.Vertical = 2
		} else {
			a.Rotation = rotation[align>>6]
		}
		f := le.Uint16(b[6:])
		x.Fill = Fill{byte(f & 63), byte(f >> 6 & 31), byte(f >> 11)}
		old := func(n byte) Edge { return Edge{n & 7, n >> 3} }
		x.Border.Top, x.Border.Left, x.Border.Bottom, x.Border.Right = old(b[8]), old(b[9]), old(b[10]), old(b[11])
	}
	x.Used = used >> 2
	return x, nil
}

func (e encodingInfo) font(b []byte) (Font, error) {
	var f Font
	if len(b) < 4 {
		return f, io.ErrUnexpectedEOF
	}
	f.Height = le.Uint16(b)
	flags := b[2]
	f.Bold, f.Italic, f.Underlined, f.Strikeout, f.Outline, f.Shadow = flags&1 != 0, flags&2 != 0, flags&4 != 0, flags&8 != 0, flags&16 != 0, flags&32 != 0
	f.Weight, f.Charset, f.Color = 400, 1, 0x7fff
	if f.Bold {
		f.Weight = 700
	}
	if f.Underlined {
		f.Underline = 1
	}
	pos := 4
	if e.version >= 30 {
		if len(b) < 6 {
			return f, io.ErrUnexpectedEOF
		}
		f.Color = le.Uint16(b[4:])
		pos = 6
	}
	if e.version >= 50 {
		if len(b) < 14 {
			return f, io.ErrUnexpectedEOF
		}
		f.Weight, f.Escapement = le.Uint16(b[6:]), le.Uint16(b[8:])
		f.Underline, f.Family, f.Charset = b[10], b[11], b[12]
		pos = 14
	}
	name, err := e.shortString(b[pos:])
	f.Name = name
	return f, err
}

func (book *Book) global(id uint16, b []byte, r *records) error {
	switch id {
	case 0x293:
		return book.readStyle(b)
	case 0x8c:
		if len(b) < 4 {
			return io.ErrUnexpectedEOF
		}
		book.Countries = [2]uint16{le.Uint16(b), le.Uint16(b[2:])}
	case 0x5c:
		book.writeAccess(b)
	case 0x45:
		if book.BIFFVersion < 30 && len(book.Fonts) > 0 && len(b) >= 2 {
			book.Fonts[len(book.Fonts)-1].Color = le.Uint16(b)
		}
	case 0x2f:
		return ErrEncrypted
	case 0x22:
		if len(b) < 2 || le.Uint16(b) > 1 {
			return fmt.Errorf("invalid DATEMODE")
		}
		book.DateMode = int(le.Uint16(b))
	case 0x42:
		if len(b) < 2 {
			return io.ErrUnexpectedEOF
		}
		book.CodePage = le.Uint16(b)
	case 0x31, 0x231:
		f, err := book.encoding().font(b)
		if err != nil {
			return err
		}
		if len(book.Fonts) == 4 {
			book.Fonts = append(book.Fonts, Font{Name: "Dummy Font"})
		}
		book.Fonts = append(book.Fonts, f)
	case 0x92:
		if len(b) < 2 || int(le.Uint16(b))*4 > len(b)-2 {
			return io.ErrUnexpectedEOF
		}
		for i := range int(le.Uint16(b)) {
			rgb := b[2+i*4:]
			book.Palette[uint16(i+8)] = uint32(rgb[0])<<16 | uint32(rgb[1])<<8 | uint32(rgb[2])
		}
	case 0x43, 0x243, 0x443, 0xe0:
		x, err := parseXF(book.BIFFVersion, b)
		if err != nil {
			return err
		}
		book.XFs = append(book.XFs, x)
	case 0x1e, 0x41e:
		key := uint16(len(book.Formats))
		if book.BIFFVersion >= 40 {
			if len(b) < 2 {
				return io.ErrUnexpectedEOF
			}
			if book.BIFFVersion >= 50 {
				key = le.Uint16(b)
			}
			b = b[2:]
		}
		var value string
		var err error
		if book.BIFFVersion >= 80 {
			value, err = r.unicodeString(b)
		} else {
			value, err = book.encoding().shortString(b)
		}
		if err != nil {
			return err
		}
		book.Formats[key] = value
	}
	return nil
}

func (b *Book) dateStyles() dateStyles {
	styles := make(dateStyles, len(b.XFs))
	for i, x := range b.XFs {
		if f, ok := b.Formats[x.FormatID]; ok {
			styles[i] = dateFormat(f)
		} else if b.BIFFVersion < 50 {
			// Old sheets can reference formats missing from their FORMAT table.
			b.XFs[i].FormatID = 0
		} else {
			styles[i] = builtinDate(x.FormatID)
		}
	}
	return styles
}
