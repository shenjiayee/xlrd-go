package xlrd

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

type sheetLink struct{ book, first, last int }

type legacyLink struct {
	kind byte
	name string
}

// SupportingBook 保存 BIFF8 SUPBOOK 元数据。Location 是文件内编码的原始路径，
// 读取器不会访问该路径、建立 DDE 连接或运行加载项。
type SupportingBook struct {
	Kind          string // internal、external、addin 或 dde
	Location      string
	Sheets, Names []string
}

// FormulaErrorCode 表示定义名称中保存的错误常量，可用 ErrorText(int(code)) 查询文本。
type FormulaErrorCode byte

// DefinedName follows xlrd's scope convention: -1 workbook, >=0 worksheet,
// -2 non-worksheet, -3 invalid. Value is set for supported constant
// expressions only. Ranges contains resolved reference results.
type DefinedName struct {
	extra                                    []byte
	book                                     *Book
	Name                                     string
	Scope                                    int
	Hidden, Builtin, Macro, Function, Binary bool
	Tokens                                   []byte
	Text                                     string
	Value                                    any
	Ranges                                   []Reference
	Err                                      error
	state                                    byte
}

// Cell returns the saved value when the name resolves to one absolute
// cell on one local worksheet. It never evaluates the referenced formula.
func (n *DefinedName) Cell() (Cell, bool) {
	index, area, ok := n.Area()
	if !ok || n.book == nil || index >= len(n.book.Sheets) || area.RowEnd != area.RowStart+1 || area.ColEnd != area.ColStart+1 {
		return Cell{}, false
	}
	s, err := n.book.SheetByIndex(index)
	if err != nil {
		return Cell{}, false
	}
	return s.Cell(area.RowStart, area.ColStart), true
}

// LookupName checks the requested worksheet before workbook scope.
// Use -1 to search only workbook definitions.
func (b *Book) LookupName(name string, sheet int) (*DefinedName, bool) {
	if sheet < -1 || sheet >= len(b.Sheets) {
		return nil, false
	}
	var global *DefinedName
	for _, n := range b.Names {
		if !strings.EqualFold(n.Name, name) {
			continue
		}
		if n.Scope == sheet {
			return n, true
		}
		if n.Scope == -1 {
			global = n
		}
	}
	return global, global != nil
}

// Area returns a single absolute area on one local worksheet.
func (n *DefinedName) Area() (int, Range, bool) {
	if len(n.Ranges) != 1 || n.Err != nil {
		return 0, Range{}, false
	}
	ref := n.Ranges[0]
	if ref.External || ref.SheetRelative || ref.SheetStart < 0 || ref.SheetEnd != ref.SheetStart+1 || ref.Relative != [4]bool{} || !ref.Range.valid() {
		return 0, Range{}, false
	}
	return ref.SheetStart, ref.Range, true
}

// Area2D 对应 xlrd.Name.area2d。clipped 为真时将区域限定在工作表尺寸内，
// 完全超出范围的区域会得到零宽或零高的结果。按需模式下会加载目标表。
func (n *DefinedName) Area2D(clipped bool) (*Sheet, Range, error) {
	if n.Err != nil {
		return nil, Range{}, n.Err
	}
	index, area, ok := n.Area()
	if !ok || n.book == nil {
		return nil, Range{}, fmt.Errorf("name %q does not refer to a single absolute local area", n.Name)
	}
	s, err := n.book.SheetByIndex(index)
	if err != nil {
		return nil, Range{}, err
	}
	if clipped {
		area.RowStart = min(area.RowStart, s.NRows)
		area.RowEnd = min(area.RowEnd, s.NRows)
		area.ColStart = min(area.ColStart, s.NCols)
		area.ColEnd = min(area.ColEnd, s.NCols)
	}
	return s, area, nil
}

func (b *Book) tab(index int) int {
	if index < 0 || index >= len(b.tabs) {
		return -3
	}
	return b.tabs[index]
}

func (b *Book) nameRecord(id uint16, d []byte, r *records) error {
	if len(d) < 2 {
		return io.ErrUnexpectedEOF
	}
	switch id {
	case 0x23: // EXTERNNAME
		if b.BIFFVersion >= 80 && len(b.SupportingBooks) > 0 && len(d) >= 8 {
			name, err := b.encoding().shortString(d[6:])
			if err != nil {
				return err
			}
			src := &b.SupportingBooks[len(b.SupportingBooks)-1]
			src.Names = append(src.Names, name)
		}
	case 0x1ae: // SUPBOOK
		if len(d) < 4 {
			return io.ErrUnexpectedEOF
		}
		src := SupportingBook{}
		count := int(le.Uint16(d))
		switch {
		case le.Uint16(d[2:]) == 0x401:
			src.Kind = "internal"
		case count == 1 && le.Uint16(d[2:]) == 0x3a01:
			src.Kind = "addin"
		default:
			src.Kind = "external"
			if count == 0 {
				src.Kind = "dde"
			}
			more, err := r.continuations()
			if err != nil {
				return err
			}
			sr := stringReader{d[2:], more}
			src.Location, err = sr.readString()
			if err != nil {
				return err
			}
			for range count {
				name, err := sr.readString()
				if err != nil {
					return err
				}
				src.Sheets = append(src.Sheets, name)
			}
		}
		b.SupportingBooks = append(b.SupportingBooks, src)
	case 0x17: // EXTERNSHEET
		if b.BIFFVersion < 80 {
			var name string
			if d[1] == 3 {
				end := 2 + int(d[0])
				if end > len(d) {
					return io.ErrUnexpectedEOF
				}
				var err error
				name, err = b.encoding().text(d[2:end])
				if err != nil {
					return err
				}
			}
			b.legacyLinks = append(b.legacyLinks, legacyLink{d[1], name})
			return nil
		}
		count := int(le.Uint16(d))
		need := 2 + 6*count
		if len(d) < need {
			buf := make([]byte, len(d), need)
			copy(buf, d)
			for len(buf) < need {
				code, part, err := r.next()
				if err != nil || code != 0x3c {
					return io.ErrUnexpectedEOF
				}
				buf = append(buf, part...)
			}
			d = buf
		}
		for i := range count {
			x := d[2+i*6:]
			b.links = append(b.links, sheetLink{int(le.Uint16(x)), int(le.Uint16(x[2:])), int(le.Uint16(x[4:]))})
		}
	case 0x18: // NAME
		if len(d) < 14 {
			return io.ErrUnexpectedEOF
		}
		flags := le.Uint16(d)
		n := &DefinedName{Scope: int(le.Uint16(d[8:])), Hidden: flags&1 != 0, Function: flags&2 != 0, Macro: flags&12 != 0, Builtin: flags&32 != 0, Binary: flags&4096 != 0}
		size, length := int(d[3]), int(le.Uint16(d[4:]))
		data := d[14:]
		var err error
		if b.BIFFVersion >= 80 {
			if len(data) < 1 {
				return io.ErrUnexpectedEOF
			}
			sr := stringReader{data: data[1:]}
			n.Name, err = sr.characters(size, data[0])
			data = sr.data
		} else {
			n.Scope = int(le.Uint16(d[6:]))
			if size > len(data) {
				return io.ErrUnexpectedEOF
			}
			n.Name, err = b.encoding().text(data[:size])
			data = data[size:]
		}
		if err != nil {
			return err
		}
		if n.Builtin {
			if builtin, ok := builtInNames[n.Name]; ok {
				n.Name = builtin
			} else {
				n.Name = "??Unknown??"
			}
		}
		if length > len(data) {
			n.Err = io.ErrUnexpectedEOF
			length = len(data)
		}
		n.Tokens = slices.Clone(data[:length])
		n.extra = slices.Clone(data[length:])
		b.Names = append(b.Names, n)
	}
	return nil
}

func (b *Book) resolveNames() {
	for _, n := range b.Names {
		n.book = b
		index := n.Scope - 1
		switch {
		case index < 0:
			n.Scope = -1
		case b.BIFFVersion >= 80:
			n.Scope = b.tab(index)
		case index >= len(b.legacyLinks) || b.legacyLinks[index].kind != 3:
			n.Scope = -3
		default:
			n.Scope = -2
			for i, s := range b.Sheets {
				if s.Name == b.legacyLinks[index].name {
					n.Scope = i
					break
				}
			}
		}
	}
	for _, n := range b.Names {
		b.resolveName(n, 0)
	}
}

func (b *Book) resolveName(n *DefinedName, depth int) error {
	if n.state == 2 || n.Err != nil {
		return n.Err
	}
	if n.state == 1 || depth > 64 {
		return fmt.Errorf("cyclic or excessively nested name %q", n.Name)
	}
	if n.Macro || n.Binary || len(n.Tokens) == 0 {
		return nil
	}
	n.state = 1
	ctx := formulaContext{book: b, encodingInfo: b.encoding(), sheet: n.Scope, named: true, depth: depth}
	ctx.extra = n.extra
	result, err := ctx.decode(n.Tokens)
	n.state = 2
	n.Text, n.Err = result.text, err
	if err == nil {
		n.Value, n.Ranges = result.value, result.areas
	}
	return err
}
