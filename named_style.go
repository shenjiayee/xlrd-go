package xlrd

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

// NamedStyle 保存 STYLE 记录对应的 XF 索引。
type NamedStyle struct {
	Builtin bool
	XFIndex int
}

var styleNames = []string{"Normal", "RowLevel_", "ColLevel_", "Comma", "Currency", "Percent", "Comma [0]", "Currency [0]", "Hyperlink", "Followed Hyperlink"}

func (b *Book) readStyle(d []byte) error {
	if len(d) < 3 {
		return io.ErrUnexpectedEOF
	}
	flags := le.Uint16(d)
	value := NamedStyle{flags&0x8000 != 0, int(flags & 4095)}
	if b.NamedStyles == nil {
		b.NamedStyles = make(map[string]NamedStyle)
	}
	_, normal := b.NamedStyles["Normal"]
	var name string
	switch {
	case len(d) == 4 && le.Uint32(d) == 0 && !normal:
		name = "Normal"
		value.Builtin = true
	case value.Builtin:
		if len(d) < 4 {
			return io.ErrUnexpectedEOF
		}
		id := int(d[2])
		if id < len(styleNames) {
			name = styleNames[id]
		} else {
			name = fmt.Sprintf("Builtin_%d", id)
		}
		if id == 1 || id == 2 {
			name += strconv.Itoa(int(d[3]) + 1)
		}
	default:
		var err error
		if b.BIFFVersion >= 80 {
			r := stringReader{data: d[2:]}
			name, err = r.readString()
		} else {
			name, err = b.encoding().shortString(d[2:])
		}
		if err != nil {
			return err
		}
	}
	b.NamedStyles[name] = value
	return nil
}

// 有些写入器没有按照 BIFF8 规范编码 WRITEACCESS，保留可解码部分。
func (b *Book) writeAccess(data []byte) {
	var name string
	if b.BIFFVersion >= 80 && len(data) >= 3 {
		start := 3
		if data[2]&8 != 0 {
			start += 2
		}
		if data[2]&4 != 0 {
			start += 4
		}
		if start > len(data) {
			return
		}
		r := stringReader{data: data[start:]}
		n := min(int(le.Uint16(data)), len(r.data)/(1+int(data[2]&1)))
		name, _ = r.characters(n, data[2])
	} else if len(data) > 0 {
		name, _ = b.encoding().text(data[1 : 1+min(len(data)-1, int(data[0]))])
	}
	b.UserName = strings.TrimRight(name, " \x00\r\n\t")
}

// NearestColor 按 RGB 空间中的平方距离返回最近的调色板索引。
func (b *Book) NearestColor(rgb uint32) int {
	index, distance := -1, 3*256*256
	for i, c := range b.Palette {
		d := 0
		for shift := 0; shift <= 16; shift += 8 {
			delta := int(byte(c>>shift)) - int(byte(rgb>>shift))
			d += delta * delta
		}
		if d < distance || d == distance && int(i) < index {
			index, distance = int(i), d
		}
	}
	return index
}

// EffectiveStyleAt 在原始 XF 副本中应用父样式。StyleAt 仍返回原始记录。
// 样式 XF 的标志含义与单元格 XF 相反，只有双方都允许时才继承。
func (s *Sheet) EffectiveStyleAt(row, col int) (XF, bool) {
	x, ok := s.StyleAt(row, col)
	if !ok || x.IsStyle || int(x.Parent) >= len(s.styles) {
		return x, ok
	}
	p := s.styles[x.Parent]
	if !p.IsStyle {
		return x, true
	}
	blocked := x.Used | p.Used
	if blocked&1 == 0 {
		x.FormatID = p.FormatID
	}
	if blocked&2 == 0 {
		x.FontIndex = p.FontIndex
	}
	if blocked&4 == 0 {
		x.Alignment = p.Alignment
	}
	if blocked&8 == 0 {
		x.Border = p.Border
	}
	if blocked&16 == 0 {
		x.Fill = p.Fill
	}
	if blocked&32 == 0 {
		x.Locked, x.FormulaHidden = p.Locked, p.FormulaHidden
	}
	return x, true
}
