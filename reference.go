package xlrd

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// Reference describes a half-open range across a half-open span of sheets.
// Relative flags are ordered row start, row end, column start, column end.
// In a defined name, relative coordinates are offsets without a cell base.
type Reference struct {
	Range
	External             bool
	BookIndex            int  // BIFF8 外部引用指向 Book.SupportingBooks，旧版外部引用为 -1。
	LegacyExternSheet    int  // BIFF5/7 外部引用的 EXTERNSHEET 序号，从 1 开始。
	SheetRelative        bool // 定义名称中的二维引用相对于使用该名称的工作表。
	SheetStart, SheetEnd int
	Relative             [4]bool
}

func sheetLabel(name string) string {
	if strings.IndexFunc(name, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '.' && r != ':'
	}) >= 0 {
		return "'" + strings.ReplaceAll(name, "'", "''") + "'"
	}
	return name
}

func (c *formulaContext) sheetSpan(first, last int) (int, int, string, error) {
	// xlrd.formula.quotedsheetname 为特殊工作表保留负索引。
	if first == last {
		switch first {
		case 0xffff:
			return -2, -1, "'internal; deleted sheet'!", nil
		case 0xfffe:
			if c.version >= 80 {
				return -1, 0, "'?internal; any sheet?'!", nil
			}
		}
	}
	if c.book == nil {
		return 0, 0, "", fmt.Errorf("missing workbook context")
	}
	start, end := c.book.tab(first), c.book.tab(last)
	if start < 0 || end < start || end >= len(c.book.Sheets) {
		return 0, 0, "", fmt.Errorf("invalid sheet span %d:%d", first, last)
	}
	name := sheetLabel(c.book.sheetName(start))
	if start != end {
		name += ":" + sheetLabel(c.book.sheetName(end))
	}
	return start, end + 1, name + "!", nil
}

func (c *formulaContext) link(i int) (sheetLink, error) {
	if c.book == nil || i >= len(c.book.links) {
		return sheetLink{}, fmt.Errorf("invalid EXTERNSHEET index %d", i)
	}
	link := c.book.links[i]
	if link.book >= len(c.book.SupportingBooks) {
		return sheetLink{}, fmt.Errorf("invalid SUPBOOK reference %d", i)
	}
	return link, nil
}

type address struct {
	row, col int
	rr, cr   bool
}

func (c *formulaContext) address(r, k uint16, offset bool) address {
	flags := k
	mask := 65535
	if c.version < 80 {
		flags = r
		mask = 16383
	}
	a := address{int(r) & mask, int(k & 255), flags&0x8000 != 0, flags&0x4000 != 0}
	if offset {
		if a.rr {
			if c.named {
				if a.row > mask/2 {
					a.row -= mask + 1
				}
			} else {
				a.row = (a.row + c.base.Row) & mask
			}
		}
		if a.cr {
			if c.named {
				a.col = int(int8(a.col))
			} else {
				a.col = (a.col + c.base.Col) & 255
			}
		}
	}
	return a
}

func (a address) format(rc bool) string {
	if rc {
		part := func(v int, rel bool) string {
			if !rel {
				return strconv.Itoa(v + 1)
			}
			if v == 0 {
				return ""
			}
			return "[" + strconv.Itoa(v) + "]"
		}
		return "R" + part(a.row, a.rr) + "C" + part(a.col, a.cr)
	}
	col := ColName(a.col)
	if !a.cr {
		col = "$" + col
	}
	if !a.rr {
		col += "$"
	}
	return col + strconv.Itoa(a.row+1)
}

func (c *formulaContext) reference(op byte, d []byte) (operand, error) {
	ref := Reference{SheetStart: c.sheet, SheetEnd: c.sheet + 1}
	prefix := ""
	if op == 0x3a || op == 0x3b {
		var first, last int
		if c.version >= 80 {
			link, err := c.link(int(le.Uint16(d)))
			if err != nil {
				return operand{}, err
			}
			first, last = link.first, link.last
			if c.book.SupportingBooks[link.book].Kind != "internal" {
				ref.External = true
				ref.BookIndex = link.book
			}
			d = d[2:]
		} else {
			if ext := int(int16(le.Uint16(d))); ext > 0 {
				ref.External, ref.BookIndex, ref.LegacyExternSheet = true, -1, ext
			}
			first, last = int(le.Uint16(d[10:])), int(le.Uint16(d[12:]))
			d = d[14:]
		}
		if ref.External {
			ref.SheetStart, ref.SheetEnd = first, last+1
			if c.version < 80 {
				// xlrd.get_externsheet_local_range_b57 对外部表返回 -4。
				ref.SheetStart, ref.SheetEnd = -4, -3
			}
			prefix = "<<external>>!"
		} else {
			var err error
			ref.SheetStart, ref.SheetEnd, prefix, err = c.sheetSpan(first, last)
			if err != nil {
				return operand{}, err
			}
		}
	} else if c.legacyExternal {
		// BIFF2–4 的外部表边界不提供可直接索引的 SUPBOOK。
		ref.External, ref.BookIndex = true, -1
		ref.SheetStart, ref.SheetEnd = -4, -3
		prefix = "<<external>>!"
	} else if c.named {
		ref.SheetRelative = true
		ref.SheetStart, ref.SheetEnd = 0, 1
	}
	area := op == 0x25 || op == 0x2d || op == 0x3b
	offset := c.named || c.shared || op == 0x2c || op == 0x2d
	width := 2
	if c.version < 80 {
		width = 1
	}
	column := func(data []byte) uint16 {
		if width == 1 {
			return uint16(data[0])
		}
		return le.Uint16(data)
	}
	pos := 2
	if area {
		pos = 4
	}
	a := c.address(le.Uint16(d), column(d[pos:]), offset)
	z := a
	if area {
		z = c.address(le.Uint16(d[2:]), column(d[pos+width:]), offset)
	}
	ref.Range = Range{a.row, z.row + 1, a.col, z.col + 1}
	ref.Relative = [4]bool{a.rr, z.rr, a.cr, z.cr}
	rc := c.named && ref.Relative != [4]bool{}
	text := prefix + a.format(rc)
	// xlrd's rangename3drel renders a relative single-cell 3D
	// reference as a one-cell range (Sheet!B2:B2).
	if area || op == 0x3a && (a.rr || a.cr) {
		text += ":" + z.format(rc)
	}
	c.references = append(c.references, ref)
	return operand{text: text, areas: []Reference{ref}}, nil
}
