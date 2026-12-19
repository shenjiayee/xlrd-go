package xlrd

import (
	"fmt"
	"slices"
)

// Formula is a decoded expression, never a recalculated cell value.
// Text excludes the leading equals sign. Tokens holds the cell's own
// token stream, including the anchor pointer for shared and array cells.
// References contains explicit cell/range tokens. NameIndexes indexes
// Book.Names for name operands, in token order.
type Formula struct {
	Text          string
	Tokens        []byte
	References    []Reference
	Labels        []Position // BIFF8 自然语言公式中的标签单元格，按令牌顺序排列。
	DeletedLabels []uint16   // 已删除标签的原始 Ilel 索引。
	Table         *DataTable // BIFF8 模拟运算表，区域见 Group，不生成普通公式文本。
	NameIndexes   []int
	Shared, Array bool
	Group         Range
	GroupTokens   []byte
	Err           error
}

type formulaGroup struct {
	area   Range
	array  bool
	table  *DataTable
	tokens []byte
	extra  []byte
}

// Read the adjacent definition before cached() consumes it for a STRING result.
func (s *Sheet) captureFormula(b []byte, following records) {
	p := Position{int(le.Uint16(b)), int(le.Uint16(b[2:]))}
	if s.formulas == nil {
		s.formulas = make(map[Position][]byte)
	}
	s.formulas[p] = nil
	delete(s.formulaExtras, p)
	delete(s.groups, p)
	offset := 20
	if s.version < 50 {
		offset = 16
	}
	if len(b) <= offset {
		return
	}
	n := int(b[offset])
	offset++
	if s.version >= 30 {
		if len(b) <= offset {
			return
		}
		n += int(b[offset]) << 8
		offset++
	}
	if n > len(b)-offset {
		return
	}
	s.formulas[p] = slices.Clone(b[offset : offset+n])
	if offset+n < len(b) {
		if s.formulaExtras == nil {
			s.formulaExtras = make(map[Position][]byte)
		}
		s.formulaExtras[p] = slices.Clone(b[offset+n:])
	}
	id, d, err := following.next()
	if err != nil || (id != 0x4bc && id != 0x221 && id != 0x236) {
		return
	}
	var group formulaGroup
	if id == 0x236 {
		if s.version != 80 || len(d) != 16 || n != 5 || b[offset] != 2 ||
			int(le.Uint16(b[offset+1:])) != p.Row || int(le.Uint16(b[offset+3:])) != p.Col {
			return
		}
		group.area, group.table = parseTable(d)
		if group.table == nil || group.area.RowStart != p.Row || group.area.ColStart != p.Col {
			return
		}
	} else {
		header := 10
		group.array = id == 0x221
		if group.array {
			header = 14
		}
		if len(d) < header {
			return
		}
		n = int(le.Uint16(d[header-2:]))
		if n > len(d)-header {
			return
		}
		group.area = Range{int(le.Uint16(d)), int(le.Uint16(d[2:])) + 1, int(d[4]), int(d[5]) + 1}
		group.tokens = slices.Clone(d[header : header+n])
		group.extra = slices.Clone(d[header+n:])
	}
	if !group.area.valid() {
		return
	}
	if s.groups == nil {
		s.groups = make(map[Position]formulaGroup)
	}
	s.groups[p] = group
}

// FormulaAt reports whether the cell contains a formula. On an unsupported
// token, Err explains why Text is unavailable. Cell still returns the cache.
func (s *Sheet) FormulaAt(row, col int) (Formula, bool) {
	p := Position{row, col}
	data, ok := s.formulas[p]
	if !ok {
		return Formula{}, false
	}
	f := Formula{Tokens: slices.Clone(data)}
	ctx := formulaContext{book: s.book, encodingInfo: s.encodingInfo, sheet: s.index, base: p}
	ctx.extra = s.formulaExtras[p]
	ctx.source = s
	if len(data) == 5 && (data[0] == 1 || data[0] == 2) {
		anchor := Position{int(le.Uint16(data[1:])), int(le.Uint16(data[3:]))}
		group, ok := s.groups[anchor]
		a := group.area
		if !ok || (data[0] == 2) != (group.table != nil) || row < a.RowStart || row >= a.RowEnd || col < a.ColStart || col >= a.ColEnd {
			f.Err = fmt.Errorf("missing formula group at %v", anchor)
			return f, true
		}
		if group.table != nil {
			table := *group.table
			f.Group, f.Table = a, &table
			return f, true
		}
		f.Array, f.Shared, f.Group = group.array, !group.array, a
		data = group.tokens
		ctx.extra = group.extra
		f.GroupTokens = slices.Clone(data)
		if f.Array {
			ctx.base = anchor
		}
		ctx.shared = f.Shared
	}
	result, err := ctx.decode(data)
	f.Text, f.Err, f.References = result.text, err, ctx.references
	f.NameIndexes = ctx.nameIndexes
	f.Labels = ctx.labels
	f.DeletedLabels = ctx.deletedLabels
	return f, true
}
