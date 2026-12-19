package xlrd

import (
	"math"
	"slices"
	"sort"
)

// Keep rows sparse and ordered. Numeric values use their IEEE bits so the
// reader doesn't allocate an interface box per number. Text indexes refer
// either to the shared string table or to inline strings owned by the sheet.
type slot struct {
	bits      uint64
	xf        uint16
	col, kind byte
}

const inlineText = 1 << 63

func lookup(row []slot, col int) int {
	if col < len(row) && int(row[col].col) == col {
		return col
	}
	return sort.Search(len(row), func(i int) bool { return int(row[i].col) >= col })
}

func (s *Sheet) find(row, col int) (slot, bool) {
	if row < 0 || row > 65535 || col < 0 || col > 255 {
		return slot{}, false
	}
	cells := s.rows[uint16(row)]
	i := lookup(cells, col)
	if i < len(cells) && int(cells[i].col) == col {
		return cells[i], true
	}
	return slot{}, false
}

func (s *Sheet) unpack(c slot) Cell {
	switch c.kind {
	case Blank:
		return Cell{Blank, ""}
	case Number, Date:
		return Cell{int(c.kind), math.Float64frombits(c.bits)}
	case Boolean, Error:
		return Cell{int(c.kind), int(c.bits)}
	case Text:
		if c.bits&inlineText != 0 {
			return Cell{Text, s.inline[c.bits&^inlineText]}
		}
		return Cell{Text, s.shared[c.bits]}
	}
	return Cell{Empty, ""}
}

func insertSlot(cells []slot, c slot) []slot {
	if len(cells) == 0 || cells[len(cells)-1].col < c.col {
		return append(cells, c)
	}
	i := lookup(cells, int(c.col))
	if i < len(cells) && cells[i].col == c.col {
		cells[i] = c
		return cells
	}
	return slices.Insert(cells, i, c)
}

func (s *Sheet) store(row, col int, xf uint16, kind byte, bits uint64) {
	s.rows[uint16(row)] = insertSlot(s.rows[uint16(row)], slot{bits, xf, byte(col), kind})
	if kind != Empty {
		s.NRows = max(s.NRows, row+1)
		s.NCols = max(s.NCols, col+1)
	}
}

func (s *Sheet) blank(row, col int, xf uint16) {
	kind := byte(Empty)
	if s.book != nil && s.book.options.FormattingInfo {
		kind = Blank
	}
	s.store(row, col, xf, kind, 0)
}

func (s *Sheet) number(row, col int, xf uint16, styles dateStyles, value float64) {
	s.store(row, col, xf, styles.kind(xf), math.Float64bits(value))
}

func (s *Sheet) put(row, col int, xf uint16, c Cell) {
	var bits uint64
	switch value := c.Value.(type) {
	case float64:
		bits = math.Float64bits(value)
	case int:
		bits = uint64(value)
	case string:
		bits = inlineText | uint64(len(s.inline))
		s.inline = append(s.inline, value)
	}
	s.store(row, col, xf, byte(c.Type), bits)
}

// XFIndex returns the cell, row or column format, falling back to Excel's
// default cell XF (15). Explicitly formatted blanks keep their own XF.
func (s *Sheet) XFIndex(row, col int) int {
	if row < 0 || row > 65535 || col < 0 || col > 255 {
		return -1
	}
	if c, ok := s.find(row, col); ok {
		return int(c.xf)
	}
	if info, ok := s.RowInfo[row]; ok && info.XFIndex >= 0 {
		return info.XFIndex
	}
	if info, ok := s.ColInfo[col]; ok {
		return info.XFIndex
	}
	return 15
}
