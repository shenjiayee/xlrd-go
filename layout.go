package xlrd

import "io"

// RowInfo.Height is in twips. XFIndex is -1 if no row style is set.
type RowInfo struct {
	Height, XFIndex, OutlineLevel                                          int
	Hidden, Collapsed, DefaultHeight, CustomHeight, SpaceAbove, SpaceBelow bool
}

// ColInfo.Width is in units of 1/256 of the default character width.
type ColInfo struct {
	Width, XFIndex, OutlineLevel int
	Hidden, Collapsed            bool
}

// Pane contains the split positions, active pane and first visible cells.
// When Frozen is true X and Y count frozen columns and rows.
type Pane struct {
	Present, Frozen                  bool
	X, Y, FirstRow, FirstCol, Active int
}

func (s *Sheet) layout(id uint16, b []byte) error {
	if len(b) < 2 {
		return io.ErrUnexpectedEOF
	}
	first := int(le.Uint16(b))
	switch id {
	case 0x1a, 0x1b:
		return s.pageBreaks(id == 0x1b, b)
	case 0xa0:
		if len(b) < 4 {
			return io.ErrUnexpectedEOF
		}
		if denominator := int(le.Uint16(b[2:])); denominator != 0 {
			s.View.scale = first * 100 / denominator
		}
	case 0xab:
		if len(b) < 34 {
			return io.ErrUnexpectedEOF
		}
		copy(s.globalWidths[:], b[2:])
	case 0x24:
		if len(b) < 4 {
			return io.ErrUnexpectedEOF
		}
		for i := int(b[0]); i <= int(b[1]); i++ {
			info := s.ColInfo[i]
			info.Width = int(le.Uint16(b[2:]))
			s.ColInfo[i] = info
		}
	case 0x20:
		if len(b) < 4 {
			return io.ErrUnexpectedEOF
		}
		last := min(int(le.Uint16(b[2:])), 256)
		for i := first; i < last; i++ {
			offset := 4 + 3*(i-first)
			if len(b) < offset+3 {
				return io.ErrUnexpectedEOF
			}
			info := s.ColInfo[i]
			info.XFIndex = int(s.attrIndex(b[offset:]))
			s.ColInfo[i] = info
		}
	case 0x08:
		if len(b) < 11 {
			return io.ErrUnexpectedEOF
		}
		h := le.Uint16(b[6:])
		info := RowInfo{Height: int(h & 32767), DefaultHeight: h&32768 != 0, XFIndex: -1}
		if b[10]&1 != 0 {
			if len(b) < 16 {
				return io.ErrUnexpectedEOF
			}
			info.XFIndex = int(s.attrIndex(b[13:]))
			if len(b) == 18 {
				info.XFIndex = int(le.Uint16(b[16:]))
			}
		}
		s.RowInfo[first] = info
	case 0x208:
		if len(b) < 16 {
			return io.ErrUnexpectedEOF
		}
		h, flags := le.Uint16(b[6:]), le.Uint32(b[12:])
		info := RowInfo{Height: int(h & 32767), DefaultHeight: h&32768 != 0, OutlineLevel: int(flags & 7), Collapsed: flags&16 != 0, Hidden: flags&32 != 0, CustomHeight: flags&64 != 0, SpaceAbove: flags&(1<<28) != 0, SpaceBelow: flags&(1<<29) != 0, XFIndex: -1}
		if flags&128 != 0 {
			info.XFIndex = int(flags >> 16 & 4095)
		}
		s.RowInfo[first] = info
	case 0x7d:
		if len(b) < 10 {
			return io.ErrUnexpectedEOF
		}
		last, flags := int(le.Uint16(b[2:])), le.Uint16(b[8:])
		if last > 256 || last < first {
			return nil
		}
		info := ColInfo{Width: int(le.Uint16(b[4:])), XFIndex: int(le.Uint16(b[6:])), OutlineLevel: int(flags >> 8 & 7), Hidden: flags&1 != 0, Collapsed: flags&4096 != 0}
		for col := first; col <= min(255, last); col++ {
			s.ColInfo[col] = info
		}
	case 0x225:
		if len(b) >= 4 {
			s.DefaultRowHeight = int(le.Uint16(b[2:]))
			s.DefaultRowsHidden = first&2 != 0
		} else {
			s.DefaultRowHeight = first & 32767
		}
	case 0x55:
		s.hasDefaultWidth = true
		s.DefaultColWidth = first * 256
	case 0x99:
		s.hasStandardWidth = true
		s.StandardWidth = first
	case 0x23e:
		s.window(b, first)
	case 0x3e:
		if len(b) < 4 {
			return io.ErrUnexpectedEOF
		}
		s.Pane.Frozen = b[3] != 0
		if len(b) >= 10 {
			s.View.ShowFormulas = b[0] != 0
			s.View.ShowGridLines = b[1] != 0
			s.View.ShowHeaders = b[2] != 0
			s.View.ShowZeroValues = b[4] != 0
			s.View.FirstRow = int(le.Uint16(b[5:]))
			s.View.FirstCol = int(le.Uint16(b[7:]))
			s.View.AutomaticGridColor = b[9] != 0
		}
	case 0x41:
		if len(b) < 9 {
			return io.ErrUnexpectedEOF
		}
		s.Pane.Present = true
		s.Pane.X, s.Pane.Y = first, int(le.Uint16(b[2:]))
		s.Pane.FirstRow, s.Pane.FirstCol, s.Pane.Active = int(le.Uint16(b[4:])), int(le.Uint16(b[6:])), int(b[8])
	}
	return nil
}

// ColWidth returns the effective width in 1/256 character units.
func (s *Sheet) ColWidth(col int) int {
	if col < 0 || col > 255 {
		return -1
	}
	global := s.version >= 40 && s.version < 80 && s.globalWidths[col/8]&(1<<(col%8)) != 0
	if info, ok := s.ColInfo[col]; ok && !global {
		return info.Width
	}
	if (s.version >= 80 || global) && s.hasStandardWidth {
		return s.StandardWidth
	}
	if s.hasDefaultWidth {
		return s.DefaultColWidth
	}
	return 8 * 256
}
