package xlrd

import (
	"math"
	"strconv"
	"strings"
)

// Only fold constants in NAME records. Never read a cell, run a macro,
// follow external links or overwrite a saved formula result.
func numeric(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		n, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return n, err == nil
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

// xlrd 使用 Python str(float) 输出令牌。普通十进制的指数范围为 [-4, 16)。
func formulaNumber(x float64) string {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		if math.IsNaN(x) {
			return "nan"
		}
		if x < 0 {
			return "-inf"
		}
		return "inf"
	}
	if a := math.Abs(x); a >= 1e16 || a != 0 && a < 1e-4 {
		return strconv.FormatFloat(x, 'e', -1, 64)
	}
	s := strconv.FormatFloat(x, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

func asText(v any) string {
	switch x := v.(type) {
	case float64:
		return strings.TrimSuffix(formulaNumber(x), ".0")
	case string:
		return x
	}
	return ""
}

func binaryValue(op byte, left, right any) any {
	// xlrd.formula.binop_rules 只接受数字和文本。布尔值和错误码
	// 可以作为 IF 分支返回，但不隐式转换成二元运算中的数字。
	valid := func(v any) bool {
		switch v.(type) {
		case float64, string:
			return true
		}
		return false
	}
	if !valid(left) || !valid(right) {
		return nil
	}
	if op == 8 {
		a, b := asText(left), asText(right)
		if len(a)+len(b) > 65535 {
			return nil
		}
		return a + b
	}
	if op >= 9 && op <= 14 {
		if op == 11 || op == 14 {
			return (left == right) == (op == 11)
		}
		if a, ok := left.(string); ok {
			if b, ok := right.(string); ok {
				return compareValue(op, a, b)
			}
		} else if b, ok := right.(float64); ok {
			return compareValue(op, left.(float64), b)
		}
		// Python 3 无法对混合类型排序，保留表达式并跳过求值。
		return nil
	}
	a, aok := numeric(left)
	b, bok := numeric(right)
	if !aok || !bok {
		return nil
	}
	var x float64
	switch op {
	case 3:
		x = a + b
	case 4:
		x = a - b
	case 5:
		x = a * b
	case 6:
		if b == 0 {
			return nil
		}
		x = a / b
	case 7:
		x = math.Pow(a, b)
	default:
		return nil
	}
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return nil
	}
	return x
}

func compareValue[T string | float64](op byte, a, b T) bool {
	switch op {
	case 9:
		return a < b
	case 10:
		return a <= b
	case 12:
		return a >= b
	default:
		return a > b
	}
}

func selectValue(fn string, args []operand) (any, []Reference) {
	if len(args) < 2 {
		return nil, nil
	}
	n, ok := numeric(args[0].value)
	if !ok || math.IsNaN(n) {
		return nil, nil
	}
	if _, isText := args[0].value.(string); isText {
		return nil, nil
	}
	var i int
	switch fn {
	case "IF":
		if n != 0 && n != 1 {
			return nil, nil
		}
		i = 1
		if n == 0 {
			if len(args) == 2 {
				return false, nil
			}
			i = 2
		}
	case "CHOOSE":
		if _, isNumber := args[0].value.(float64); !isNumber {
			return nil, nil
		}
		if n < 1 || n >= float64(len(args)) {
			return nil, nil
		}
		i = int(n)
	default:
		return nil, nil
	}
	if args[i].missing {
		return float64(0), nil
	}
	return args[i].value, args[i].areas
}

func combineAreas(op byte, a, b []Reference) []Reference {
	if len(a) == 0 || len(b) == 0 {
		return nil
	}
	if op == 16 {
		result := make([]Reference, 0, len(a)+len(b))
		return append(append(result, a...), b...)
	}
	if len(a) != 1 || len(b) != 1 || a[0].Relative != b[0].Relative {
		return nil
	}
	x, y := a[0], b[0]
	if x.External != y.External || x.BookIndex != y.BookIndex || x.LegacyExternSheet != y.LegacyExternSheet || x.SheetRelative != y.SheetRelative {
		return nil
	}
	low := func(i, j int) int { return min(i, j) }
	high := func(i, j int) int { return max(i, j) }
	if op == 15 {
		low, high = high, low
	}
	x.SheetStart, x.SheetEnd = low(x.SheetStart, y.SheetStart), high(x.SheetEnd, y.SheetEnd)
	x.RowStart, x.RowEnd = low(x.RowStart, y.RowStart), high(x.RowEnd, y.RowEnd)
	x.ColStart, x.ColEnd = low(x.ColStart, y.ColStart), high(x.ColEnd, y.ColEnd)
	if x.SheetStart >= x.SheetEnd || x.RowStart >= x.RowEnd || x.ColStart >= x.ColEnd {
		return nil
	}
	return []Reference{x}
}
