package xlrd

import (
	"fmt"
	"io"
	"math"
)

// 公式缓存读取行为原样移植自 Python xlrd 2.0.2 的 sheet.py
// （Sheet.read 中的 XL_FORMULA_OPCODES 分支，第 929–1004 行）。
// 单元格只返回文件保存的公式缓存值，不重算公式。
// 缓存可能过期或为空。空字符串缓存仍是 Text，不是 Empty。
// 公式令牌的反编译独立于缓存读取，不能用反编译结果替换缓存值。
func (r *records) formula(b []byte, styles dateStyles, e encodingInfo) (Cell, error) {
	if len(b) < 16 {
		return Cell{}, io.ErrUnexpectedEOF
	}
	return r.cached(b[6:14], le.Uint16(b[4:]), styles, e)
}

func (r *records) cached(cache []byte, xf uint16, styles dateStyles, e encodingInfo) (Cell, error) {
	if le.Uint16(cache[6:]) != 0xffff {
		return styles.number(xf, math.Float64frombits(le.Uint64(cache))), nil
	}
	switch cache[0] {
	case 0:
		id, data, err := r.next()
		if err != nil {
			return Cell{}, err
		}
		switch id {
		case 0x221, 0x4bc, 0x236, 0x37, 0x36: // ARRAY, SHRFMLA or TABLE
			id, data, err = r.next()
			if err != nil {
				return Cell{}, err
			}
		}
		if id != 0x207 && id != 0x7 {
			return Cell{}, fmt.Errorf("expected STRING after FORMULA, got %#x", id)
		}
		if e.version < 30 {
			str, err := e.shortString(data)
			return Cell{Text, str}, err
		}
		value, err := e.label(r, data)
		return Cell{Text, value}, err
	case 1:
		return Cell{Boolean, int(cache[2])}, nil
	case 2:
		return Cell{Error, int(cache[2])}, nil
	case 3:
		return Cell{Text, ""}, nil
	default:
		return Cell{}, fmt.Errorf("unknown formula cache type %d", cache[0])
	}
}
