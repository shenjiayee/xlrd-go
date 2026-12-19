package xlrd

import "iter"

// Rows 按行号迭代，包含中间的空行。
func (s *Sheet) Rows() iter.Seq2[int, []Cell] {
	return func(yield func(int, []Cell) bool) {
		for i := 0; i < s.NRows; i++ {
			if !yield(i, s.Row(i)) {
				return
			}
		}
	}
}

// CellAt 允许从末尾用负索引访问。越界时返回 false，与 Cell 的空值回退区分。
func (s *Sheet) CellAt(row, col int) (Cell, bool) {
	if row < 0 {
		row += s.NRows
	}
	n := s.RowLen(row)
	if col < 0 {
		col += n
	}
	if col < 0 || col >= n {
		return Cell{}, false
	}
	return s.Cell(row, col), true
}

func bounds(start, end, length int) (int, int) {
	if start < 0 {
		start += length
	}
	if end < 0 {
		end += length
	}
	start = min(length, max(0, start))
	return start, min(length, max(start, end))
}

// RowSlice 返回 [start,end) 范围内的单元格，负边界从末尾计数。
func (s *Sheet) RowSlice(row, start, end int) []Cell {
	if row < 0 {
		row += s.NRows
	}
	if row < 0 || row >= s.NRows {
		return nil
	}
	start, end = bounds(start, end, s.RowLen(row))
	result := make([]Cell, end-start)
	for i := range result {
		result[i] = s.Cell(row, start+i)
	}
	return result
}

// ColSlice 返回 [start,end) 范围内的列片段。
func (s *Sheet) ColSlice(col, start, end int) []Cell {
	if col < 0 {
		col += s.NCols
	}
	if col < 0 || col >= s.NCols {
		return nil
	}
	start, end = bounds(start, end, s.NRows)
	result := make([]Cell, end-start)
	for i := range result {
		result[i] = s.Cell(start+i, col)
	}
	return result
}

func values(cells []Cell) []any {
	if cells == nil {
		return nil
	}
	result := make([]any, len(cells))
	for i, c := range cells {
		result[i] = c.Value
	}
	return result
}
func types(cells []Cell) []int {
	if cells == nil {
		return nil
	}
	result := make([]int, len(cells))
	for i, c := range cells {
		result[i] = c.Type
	}
	return result
}

func (s *Sheet) RowValues(row, start, end int) []any { return values(s.RowSlice(row, start, end)) }
func (s *Sheet) ColValues(col, start, end int) []any { return values(s.ColSlice(col, start, end)) }
func (s *Sheet) RowTypes(row, start, end int) []int  { return types(s.RowSlice(row, start, end)) }
func (s *Sheet) ColTypes(col, start, end int) []int  { return types(s.ColSlice(col, start, end)) }

// ColName 将零基列号转换为 Excel 列名，负数返回空字符串。
func ColName(col int) string {
	name := ""
	for col >= 0 {
		name = string(rune('A'+col%26)) + name
		col = col/26 - 1
	}
	return name
}

// CellName 返回 A1 坐标，absolute 控制是否使用绝对引用。
func CellName(row, col int, absolute bool) string {
	if row < 0 || row >= 65536 || col < 0 || col >= 256 {
		return ""
	}
	return (address{row, col, !absolute, !absolute}).format(false)
}

// ErrorText 返回 Excel 错误码的显示文本。
func ErrorText(code int) (string, bool) {
	if code < 0 || code > 255 {
		return "", false
	}
	text, ok := formulaErrors[byte(code)]
	return text, ok
}
