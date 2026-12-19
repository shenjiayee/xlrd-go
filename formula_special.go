package xlrd

import (
	"fmt"
	"io"
	"strings"
)

// DataTable 描述 BIFF8 模拟运算表。单变量时 RowOriented 指示输入方向。
// 已删除或不适用的输入位置用 {-1,-1} 表示。读取时不执行模拟运算。
type DataTable struct {
	TwoVariable, RowOriented bool
	RowInput, ColumnInput    Position
}

// MS-XLS Table (0x0236)，调用方已检查 16 字节长度。
func parseTable(d []byte) (Range, *DataTable) {
	area := Range{int(le.Uint16(d)), int(le.Uint16(d[2:])) + 1, int(d[4]), int(d[5]) + 1}
	flags := d[6]
	absent := Position{-1, -1}
	t := DataTable{TwoVariable: flags&8 != 0, RowOriented: flags&12 == 4, RowInput: absent, ColumnInput: absent}
	if flags&16 == 0 {
		first := Position{int(le.Uint16(d[8:])), int(le.Uint16(d[10:]))}
		if t.TwoVariable || t.RowOriented {
			t.RowInput = first
		} else {
			t.ColumnInput = first
		}
	}
	if t.TwoVariable && flags&32 == 0 {
		t.ColumnInput = Position{int(le.Uint16(d[12:])), int(le.Uint16(d[14:]))}
	}
	if t.RowInput.Col > 255 || t.ColumnInput.Col > 255 || area.RowStart == 0 || area.ColStart == 0 {
		return Range{}, nil
	}
	return area, &t
}

// Go 扩展。xlrd 2.0.2 在 tExtended 处停止反编译。按 MS-XLS
// PtgElfRadical / PtgElfRadicalS，紧随标签的 PtgArea 才是实际操作数。
// 单独保存标签位置，避免把标签错误地压入公式栈或当作数据引用。
func (c *formulaContext) labelToken(d, following []byte) error {
	var locs []byte
	switch d[0] {
	case 0x01, 0x10: // PtgElfLel, PtgElfRadicalLel
		c.deletedLabels = append(c.deletedLabels, le.Uint16(d[1:]))
		return nil
	case 0x02, 0x03, 0x06, 0x07, 0x0a:
		locs = d[1:]
	case 0x0b, 0x0d, 0x0f:
		if len(c.extra) < 4 {
			return io.ErrUnexpectedEOF
		}
		count := int(le.Uint32(c.extra) & 0x3fffffff)
		c.extra = c.extra[4:]
		if count == 0 || count > len(c.extra)/4 {
			return fmt.Errorf("invalid PtgExtraElf count %d", count)
		}
		locs, c.extra = c.extra[:count*4], c.extra[count*4:]
	default:
		return fmt.Errorf("unsupported tExtended subtype %#x", d[0])
	}
	for len(locs) > 0 {
		col := int(le.Uint16(locs[2:]) & 0x3fff)
		if col > 255 {
			return fmt.Errorf("invalid label column %d", col)
		}
		c.labels = append(c.labels, Position{int(le.Uint16(locs)), col})
		locs = locs[4:]
	}
	if d[0] != 0x0a && d[0] != 0x0b {
		return nil
	}
	if len(following) == 0 || (following[0] != 0x25 && following[0] != 0x2b) {
		return fmt.Errorf("missing area after label")
	}
	return nil
}

// 对隐式标签只还原标签文字，不猜测数据区域。使用当前表的缓存，
// 不加载其他表，也不再次调用 FormulaAt。
func (c *formulaContext) labelText(labels []Position, budget int) (string, error) {
	if c.source == nil {
		return "", fmt.Errorf("label requires worksheet context")
	}
	var text strings.Builder
	for i, p := range labels {
		cell := c.source.Cell(p.Row, p.Col)
		value, ok := cell.Value.(string)
		if !ok || cell.Type != Text || value == "" {
			return "", fmt.Errorf("missing text label at %s", CellName(p.Row, p.Col, false))
		}
		if len(value)+strings.Count(value, "'")+3 > budget-text.Len() {
			return "", fmt.Errorf("formula expansion limit exceeded")
		}
		if i > 0 {
			text.WriteByte(' ')
		}
		text.WriteByte(39)
		text.WriteString(strings.ReplaceAll(value, "'", "''"))
		text.WriteByte(39)
	}
	return text.String(), nil
}
