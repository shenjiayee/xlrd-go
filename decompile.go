package xlrd

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// BIFF expressions use a postfix stack. Token sizes and function metadata
// come from xlrd 2.0.2 formula.py. Only NAME expressions fold constants.
type formulaContext struct {
	extra []byte
	encodingInfo
	book           *Book
	sheet, depth   int
	base           Position
	named, shared  bool
	references     []Reference
	labels         []Position
	deletedLabels  []uint16
	source         *Sheet
	legacyExternal bool
	nameIndexes    []int
}

type operand struct {
	missing bool
	text    string
	rank    int
	value   any
	areas   []Reference
}

var operators = [...]string{3: "+", "-", "*", "/", "^", "&", "<", "<=", "=", ">=", ">", "<>", " ", ",", ":"}
var precedence = [...]int{3: 3, 3, 4, 4, 5, 2, 1, 1, 1, 1, 1, 1, 9, 8, 10}
var formulaErrors = map[byte]string{0: "#NULL!", 7: "#DIV/0!", 15: "#VALUE!", 23: "#REF!", 29: "#NAME?", 36: "#NUM!", 42: "#N/A", 43: "#GETTING_DATA"}

func (a operand) wrap(rank int, right bool) string {
	if a.rank > 0 && (a.rank < rank || right && a.rank == rank) {
		return "(" + a.text + ")"
	}
	return a.text
}

func (c *formulaContext) nameOperand(op byte, d []byte) (operand, error) {
	if op == 0x39 {
		if c.version >= 80 {
			ref := int(le.Uint16(d))
			link, err := c.link(ref)
			if err != nil {
				return operand{}, err
			}
			d = d[2:]
			src := c.book.SupportingBooks[link.book]
			index := int(le.Uint16(d)) - 1
			if src.Kind == "addin" && index >= 0 && index < len(src.Names) {
				name := src.Names[index]
				return operand{text: "\"" + strings.ReplaceAll(name, "\"", "\"\"") + "\"", value: name}, nil
			}
			if src.Kind != "internal" {
				return operand{text: fmt.Sprintf("<<Name #%d in external(?) file #%d>>", index, ref)}, nil
			}
		} else {
			// BIFF5/7 tNameX 的有符号索引从 1 开始。只有负索引且
			// EXTERNSHEET 类型为 4 时，xlrd 才在本工作簿中查找名称。
			ref := int(int16(le.Uint16(d)))
			d = d[10:]
			i := -ref - 1
			if i < 0 || c.book == nil || i >= len(c.book.legacyLinks) || c.book.legacyLinks[i].kind != 4 {
				return operand{text: fmt.Sprintf("<<Name #%d in external(?) file #%d>>", int(le.Uint16(d))-1, ref)}, nil
			}
		}
	}
	index := int(le.Uint16(d)) - 1
	if c.book == nil || index < 0 || index >= len(c.book.Names) {
		return operand{}, fmt.Errorf("invalid NAME index %d", index+1)
	}
	n := c.book.Names[index]
	c.nameIndexes = append(c.nameIndexes, index)
	a := operand{text: n.Name}
	if n.Scope >= 0 && n.Scope < len(c.book.Sheets) {
		a.text = sheetLabel(c.book.sheetName(n.Scope)) + "!" + a.text
	}
	if c.named {
		if err := c.book.resolveName(n, c.depth+1); err != nil {
			return operand{}, err
		}
		a.value, a.areas = n.Value, n.Ranges
	}
	return a, nil
}

func (c *formulaContext) decode(data []byte) (operand, error) {
	sizes, ok := tokenSizes[c.version]
	if !ok {
		return operand{}, fmt.Errorf("unknown BIFF version %d", c.version)
	}
	var stack []operand
	sheetDepth := -1
	var zero operand
	// Cap cumulative intermediate output for pathological chains of operations.
	budget := 8 << 20
	for len(data) > 0 {
		raw := data[0]
		op := raw
		if raw >= 0x80 {
			return zero, fmt.Errorf("invalid token %#x", raw)
		}
		if raw >= 0x20 {
			op = 0x20 | raw&31
		}
		size := int(sizes[op])
		if op == 0x18 && c.version == 80 {
			size = 6
		}
		if op == 0x20 && c.version >= 80 {
			size = 8
		}
		if op == 0x17 {
			if len(data) < 2 {
				return zero, io.ErrUnexpectedEOF
			}
			size = 2 + int(data[1])
			if c.version >= 80 {
				if len(data) < 3 {
					return zero, io.ErrUnexpectedEOF
				}
				size = 3 + int(data[1])*(1+int(data[2]&1))
			}
		}
		if op == 0x19 {
			size = 4
			if len(data) >= 4 && data[1]&4 != 0 {
				size += 2 * (1 + int(le.Uint16(data[2:])))
			}
		}
		if size <= 0 {
			return zero, fmt.Errorf("unsupported token %#x", raw)
		}
		if size > len(data) {
			return zero, io.ErrUnexpectedEOF
		}
		d := data[1:size]
		data = data[size:]
		n := len(stack)
		var result operand
		var err error
		switch {
		case op >= 3 && op <= 17:
			if n < 2 {
				return zero, fmt.Errorf("missing operand for %s", operators[op])
			}
			a, b := stack[n-2], stack[n-1]
			stack = stack[:n-2]
			result.rank = precedence[op]
			result.text = a.wrap(result.rank, false) + operators[op] + b.wrap(result.rank, true)
			if c.named {
				if op >= 15 {
					result.areas = combineAreas(op, a.areas, b.areas)
				} else {
					result.value = binaryValue(op, a.value, b.value)
				}
			}
		case op >= 18 && op <= 21:
			if n == 0 {
				return zero, fmt.Errorf("missing unary operand")
			}
			a := stack[n-1]
			stack = stack[:n-1]
			if op == 21 {
				result = a
				result.text = "(" + a.text + ")"
				result.rank = 0
				break
			}
			if op == 20 {
				result.rank = 6
				result.text = a.wrap(6, false) + "%"
			} else {
				result.rank = 7
				result.text = map[byte]string{18: "+", 19: "-"}[op] + a.wrap(7, false)
			}
			if c.named {
				if x, ok := numeric(a.value); ok {
					if op == 19 {
						x = -x
					} else if op == 20 {
						x /= 100
					}
					result.value = x
				}
			}
		case op == 22: // omitted argument
			result.missing = true
		case op == 23:
			value, e := c.shortString(d)
			if e != nil {
				return zero, e
			}
			result.text = "\"" + strings.ReplaceAll(value, "\"", "\"\"") + "\""
			result.value = value
		case op == 0x18:
			start := len(c.labels)
			if err := c.labelToken(d, data); err != nil {
				return zero, err
			}
			switch d[0] {
			case 0x0a, 0x0b:
				continue // the following area supplies the operand
			case 0x01, 0x10:
				result.text = "#REF!"
			default:
				result.text, err = c.labelText(c.labels[start:], budget)
			}
		case op == 0x1a: // BIFF2–4 tSheet
			if sheetDepth >= 0 {
				return zero, fmt.Errorf("nested tSheet")
			}
			sheetDepth, c.legacyExternal = n, true
			continue
		case op == 0x1b: // tEndSheet
			if sheetDepth < 0 || n != sheetDepth+1 || len(stack[n-1].areas) == 0 {
				return zero, fmt.Errorf("unmatched tEndSheet or missing reference")
			}
			sheetDepth, c.legacyExternal = -1, false
			continue
		case op == 25: // Attr: control-flow offsets, whitespace or optimized SUM
			if d[0]&16 == 0 {
				continue
			}
			if n == 0 {
				return zero, fmt.Errorf("missing SUM argument")
			}
			result.text = "SUM(" + stack[n-1].text + ")"
			stack = stack[:n-1]
		case op == 28:
			result.text = formulaErrors[d[0]]
			if result.text == "" {
				return zero, fmt.Errorf("invalid error literal %d", d[0])
			}
			result.text = `"` + result.text + `"`
			if c.named {
				result.value = FormulaErrorCode(d[0])
			}
		case op == 29:
			result.value = d[0] != 0
			result.text = strings.ToUpper(strconv.FormatBool(d[0] != 0))
		case op == 30 || op == 31:
			x := float64(le.Uint16(d))
			if op == 31 {
				x = math.Float64frombits(le.Uint64(d))
			}
			result.value = x
			result.text = formulaNumber(x)
		case op == 0x20 && c.version >= 80:
			result.text, err = c.arrayConstant()
		case op == 0x21 || op == 0x22:
			arity := -1
			if op == 0x22 {
				arity = int(d[0] & 127)
				d = d[1:]
			}
			code := uint16(d[0])
			if len(d) > 1 {
				code = le.Uint16(d)
			}
			if op == 0x22 {
				code &= 0x7fff
			}
			fn, ok := functions[code]
			if code == 255 && op == 0x22 {
				fn.name, fn.min, fn.max, ok = "CALL_ADDIN", 1, 30, true
			}
			if !ok {
				return zero, fmt.Errorf("unknown function %d", code)
			}
			if arity < 0 {
				arity = fn.min
			}
			if arity < fn.min || arity > fn.max {
				return zero, fmt.Errorf("invalid argument count %d for %s", arity, fn.name)
			}
			if arity > n {
				return zero, fmt.Errorf("missing arguments for %s", fn.name)
			}
			args := stack[n-arity:]
			parts := make([]string, arity)
			for i, arg := range args {
				parts[i] = arg.text
				if arg.rank == 8 {
					parts[i] = "(" + arg.text + ")"
				}
			}
			result.text = fn.name + "(" + strings.Join(parts, ",") + ")"
			if c.named {
				result.value, result.areas = selectValue(fn.name, args)
			}
			stack = stack[:n-arity]
		case op == 0x23 || op == 0x39:
			result, err = c.nameOperand(op, d)
		case op == 0x24 || op == 0x25 || op == 0x2c || op == 0x2d || op == 0x3a || op == 0x3b:
			result, err = c.reference(op, d)
		case op == 0x26 && c.version >= 80 && len(c.extra) > 0:
			if len(c.extra) < 2 {
				return zero, io.ErrUnexpectedEOF
			}
			end := 2 + 8*int(le.Uint16(c.extra))
			if end > len(c.extra) {
				return zero, io.ErrUnexpectedEOF
			}
			c.extra = c.extra[end:]
			continue
		case op >= 0x26 && op <= 0x29 || op == 0x2e || op == 0x2f:
			continue
		case op == 0x2a || op == 0x2b || op == 0x3c || op == 0x3d:
			result.text = "#REF!"
		default:
			return zero, fmt.Errorf("unsupported formula token %#x", raw)
		}
		if err != nil {
			return zero, err
		}
		budget -= len(result.text) + len(result.areas)*64
		if budget < 0 {
			return zero, fmt.Errorf("formula expansion limit exceeded")
		}
		stack = append(stack, result)
	}
	if sheetDepth >= 0 {
		return zero, fmt.Errorf("missing tEndSheet")
	}
	if len(stack) != 1 {
		return zero, fmt.Errorf("formula leaves %d operands", len(stack))
	}
	return stack[0], nil
}
