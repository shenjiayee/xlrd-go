package xlrd

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// BIFF8 的 PtgArray 只占位。实际常量按令牌顺序存放在表达式后的附加区。
// 只还原文本，不计算数组表达式。
func (c *formulaContext) arrayConstant() (string, error) {
	data := c.extra
	if len(data) < 3 {
		return "", io.ErrUnexpectedEOF
	}
	cols, rows := int(data[0])+1, int(le.Uint16(data[1:]))+1
	data = data[3:]
	var out strings.Builder
	out.WriteByte('{')
	for i := range rows * cols {
		if len(data) == 0 {
			return "", io.ErrUnexpectedEOF
		}
		if i > 0 {
			if i%cols == 0 {
				out.WriteByte(';')
			} else {
				out.WriteByte(',')
			}
		}
		kind := data[0]
		data = data[1:]
		if kind == 2 {
			reader := stringReader{data: data}
			value, err := reader.readString()
			if err != nil {
				return "", err
			}
			out.WriteByte('"')
			out.WriteString(strings.ReplaceAll(value, "\"", "\"\""))
			out.WriteByte('"')
			data = reader.data
			continue
		}
		if len(data) < 8 {
			return "", io.ErrUnexpectedEOF
		}
		switch kind {
		case 0:
		case 1:
			out.WriteString(strconv.FormatFloat(math.Float64frombits(le.Uint64(data)), 'g', -1, 64))
		case 4:
			if data[0] == 0 {
				out.WriteString("FALSE")
			} else {
				out.WriteString("TRUE")
			}
		case 16:
			value, ok := formulaErrors[data[0]]
			if !ok {
				return "", fmt.Errorf("invalid array error code %d", data[0])
			}
			out.WriteString(value)
		default:
			return "", fmt.Errorf("invalid array constant type %#x", kind)
		}
		data = data[8:]
	}
	out.WriteByte('}')
	c.extra = data
	return out.String(), nil
}
