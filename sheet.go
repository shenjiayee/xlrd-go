package xlrd

import (
	"fmt"
	"io"
	"iter"
	"math"
	"slices"
)

// Cell types follow xlrd's numeric codes.
const (
	Empty   = 0
	Text    = 1
	Number  = 2
	Date    = 3
	Boolean = 4
	Error   = 5
	Blank   = 6
)

// Cell holds a string, float64, or int (boolean 0/1 or error code).
type Cell struct {
	Type  int
	Value any
}

// Sheet holds sparse cells and metadata in zero-based coordinates.
type Sheet struct {
	formulaExtras                            map[Position][]byte
	rich                                     map[Position][]RichTextRun
	HorizontalPageBreaks, VerticalPageBreaks []PageBreak
	View                                     Window
	book                                     *Book
	index                                    int
	formulas                                 map[Position][]byte
	groups                                   map[Position]formulaGroup
	Name                                     string
	Visibility                               int // 0 visible, 1 hidden, 2 very hidden
	MergedCells                              []Range
	Hyperlinks                               []Hyperlink
	Notes                                    map[[2]int]Note
	noteRuns                                 map[Position][]RichTextRun
	NRows, NCols                             int
	encodingInfo
	styles                                           []XF
	attributes                                       map[[3]byte]uint16
	globalWidths                                     [32]byte
	hasStandardWidth, hasDefaultWidth                bool
	rows                                             map[uint16][]slot
	shared, inline                                   []string
	RowInfo                                          map[int]RowInfo
	ColInfo                                          map[int]ColInfo
	DefaultRowHeight, DefaultColWidth, StandardWidth int
	DefaultRowsHidden                                bool
	Pane                                             Pane
}

// Range uses exclusive upper bounds, as in xlrd and Go slices.
type Range struct {
	RowStart, RowEnd, ColStart, ColEnd int
}

// Position is a zero-based worksheet coordinate.
type Position struct{ Row, Col int }

// Cells iterates populated cells in row-major order. Formatted blanks
// are skipped. A formula returning an empty string is still a text cell.
func (s *Sheet) Cells() iter.Seq2[Position, Cell] {
	return func(yield func(Position, Cell) bool) {
		for row := 0; row < s.NRows; row++ {
			for _, c := range s.rows[uint16(row)] {
				if c.kind != Empty && c.kind != Blank && !yield(Position{row, int(c.col)}, s.unpack(c)) {
					return
				}
			}
		}
	}
}

// StyleAt resolves the applicable XF even for a formatted blank.
func (s *Sheet) StyleAt(row, col int) (XF, bool) {
	index := s.XFIndex(row, col)
	if index < 0 || index >= len(s.styles) {
		return XF{}, false
	}
	return s.styles[index], true
}

// Column returns a copy padded to NRows, or nil for an out-of-range index.
func (s *Sheet) Column(col int) []Cell {
	if col < 0 || col >= s.NCols {
		return nil
	}
	result := make([]Cell, s.NRows)
	for row := range result {
		result[row] = s.Cell(row, col)
	}
	return result
}

// Row returns a copy of length RowLen(row), or nil for an out-of-range index.
func (s *Sheet) Row(row int) []Cell {
	if row < 0 || row >= s.NRows {
		return nil
	}
	cells := make([]Cell, s.RowLen(row))
	for col := range cells {
		cells[col] = Cell{Empty, ""}
	}
	for _, c := range s.rows[uint16(row)] {
		if int(c.col) < len(cells) {
			cells[c.col] = s.unpack(c)
		}
	}
	return cells
}

func cellRange(b []byte) Range {
	return Range{int(le.Uint16(b)), int(le.Uint16(b[2:])) + 1, int(le.Uint16(b[4:])), int(le.Uint16(b[6:])) + 1}
}
func (a Range) valid() bool { return a.RowStart < a.RowEnd && a.ColStart < a.ColEnd && a.ColEnd <= 256 }

func (s *Sheet) readMerges(data []byte) error {
	if len(data) < 2 || len(data) != 2+8*int(le.Uint16(data)) {
		return fmt.Errorf("invalid MERGEDCELLS length")
	}
	for b := data[2:]; len(b) > 0; b = b[8:] {
		area := cellRange(b)
		if !area.valid() {
			return fmt.Errorf("invalid merged range %+v", area)
		}
		s.MergedCells = append(s.MergedCells, area)
		if s.book != nil && s.book.options.FormattingInfo {
			s.NRows = max(s.NRows, area.RowEnd)
			s.NCols = max(s.NCols, area.ColEnd)
		}
	}
	return nil
}

// Cell returns the zero-based cell, or an empty cell for missing coordinates.
// 公式单元格的取值行为原样移植自 Python xlrd 2.0.2，只读缓存，不重算。
// 缓存可能为空或过期。FormulaAt 是 Go 扩展接口，用于独立查询公式。
func (s *Sheet) Cell(row, col int) Cell {
	if c, ok := s.find(row, col); ok {
		return s.unpack(c)
	}
	return Cell{Empty, ""}
}

func rk(raw uint32) float64 {
	var value float64
	if raw&2 != 0 {
		value = float64(int32(raw) >> 2)
	} else {
		value = math.Float64frombits(uint64(raw&^3) << 32)
	}
	if raw&1 != 0 {
		value /= 100
	}
	return value
}

func (s *Sheet) read(r records, sst []string, styles dateStyles) error {
	v, kind, err := r.bof()
	if err != nil {
		return err
	}
	if kind != 0x10 {
		return fmt.Errorf("invalid worksheet stream %#x", kind)
	}
	s.version = v
	s.View = windowOptions(0xb6)
	s.rows = make(map[uint16][]slot)
	s.shared = sst
	s.inline = nil
	s.RowInfo = make(map[int]RowInfo)
	s.ColInfo = make(map[int]ColInfo)
	var obj objects
	ixfe := uint16(65535)
	depth := 0
	for {
		id, b, err := r.next()
		if err != nil {
			return err
		}
		if id == 0x809 || id == 0x409 || id == 0x209 || id == 9 {
			depth++
			continue
		}
		if id == 0xa {
			if depth == 0 {
				s.View.finish()
				return nil
			}
			depth--
			continue
		}
		if depth > 0 {
			continue
		}
		if v < 30 && id >= 1 && id <= 6 {
			if id == 6 && len(b) >= 16 {
				s.captureFormula(b, r)
			}
			if err := s.biff2(id, b, &r, styles, ixfe); err != nil {
				return err
			}
			continue
		}
		switch id {
		case 0x1b8, 0x800, 0x5d, 0x1b6, 0x1c:
			if err := s.annotation(id, b, &r, &obj); err != nil {
				return fmt.Errorf("annotation %#x: %w", id, err)
			}
			continue
		case 0x44:
			if len(b) < 2 {
				return io.ErrUnexpectedEOF
			}
			ixfe = le.Uint16(b)
			continue
		case 0x2f:
			return ErrEncrypted
		case 0x1a, 0x1b, 0xa0, 0x208, 0x7d, 0x225, 0x55, 0x99, 0x23e, 0x3e, 0x41, 0xab, 0x24, 0x08, 0x20:
			if err := s.layout(id, b); err != nil {
				return err
			}
			continue
		case 0x201, 0xbe:
			if len(b) < 6 {
				return io.ErrUnexpectedEOF
			}
			row, col := int(le.Uint16(b)), int(le.Uint16(b[2:]))
			if col > 255 {
				return fmt.Errorf("invalid blank column")
			}
			if id == 0x201 {
				s.blank(row, col, le.Uint16(b[4:]))
				continue
			}
			last := int(le.Uint16(b[len(b)-2:]))
			if last < col || last > 255 || len(b) != 6+2*(last-col+1) {
				return fmt.Errorf("invalid MULBLANK")
			}
			for i := col; i <= last; i++ {
				s.blank(row, i, le.Uint16(b[4+2*(i-col):]))
			}
			continue
		case 0xe5:
			if err := s.readMerges(b); err != nil {
				return err
			}
			continue
		case 0xfd, 0x203, 0x27e, 0xbd, 0x205, 0x6, 0x206, 0x406, 0x204, 0xd6:
		default:
			continue
		}
		if len(b) < 8 {
			return io.ErrUnexpectedEOF
		}
		row, col := int(le.Uint16(b)), int(le.Uint16(b[2:]))
		if col > 255 {
			return fmt.Errorf("invalid column %d", col)
		}
		var cell Cell
		xf := le.Uint16(b[4:])
		switch id {
		case 0x6, 0x206, 0x406:
			s.captureFormula(b, r)
			cell, err = r.formula(b, styles, s.encodingInfo)
			if err != nil {
				return fmt.Errorf("FORMULA (%d,%d): %w", row, col, err)
			}
		case 0x204, 0xd6: // LABEL, RSTRING
			str, err := s.inlineLabel(&r, b[6:], id == 0xd6, Position{row, col})
			if err != nil {
				return err
			}
			cell = Cell{Text, str}
		case 0xfd: // LABELSST
			if len(b) < 10 {
				return io.ErrUnexpectedEOF
			}
			idx := le.Uint32(b[6:])
			if uint64(idx) >= uint64(len(sst)) {
				return fmt.Errorf("invalid SST index %d", idx)
			}
			s.store(row, col, xf, Text, uint64(idx))
			continue
		case 0x203: // NUMBER
			if len(b) < 14 {
				return io.ErrUnexpectedEOF
			}
			s.number(row, col, xf, styles, math.Float64frombits(le.Uint64(b[6:])))
			continue
		case 0x27e: // RK
			if len(b) < 10 {
				return io.ErrUnexpectedEOF
			}
			s.number(row, col, xf, styles, rk(le.Uint32(b[6:])))
			continue
		case 0xbd: // MULRK
			last := int(le.Uint16(b[len(b)-2:]))
			if last < col || last > 255 || len(b) != 6+6*(last-col+1) {
				return fmt.Errorf("invalid MULRK")
			}
			// One map update for the entire run of adjacent numeric cells.
			cells := slices.Grow(s.rows[uint16(row)], last-col+1)
			for i := col; i <= last; i++ {
				entry := b[4+6*(i-col):]
				xf := le.Uint16(entry)
				bits := math.Float64bits(rk(le.Uint32(entry[2:])))
				cells = insertSlot(cells, slot{bits, xf, byte(i), styles.kind(xf)})
			}
			s.rows[uint16(row)] = cells
			s.NRows = max(s.NRows, row+1)
			s.NCols = max(s.NCols, last+1)
			continue
		case 0x205: // BOOLERR
			cell = Cell{Boolean, int(b[6])}
			if b[7] != 0 {
				cell.Type = Error
			}
		}
		s.put(row, col, xf, cell)
	}
}
