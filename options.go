package xlrd

import (
	"errors"
	"fmt"
)

// Options 的零值保持 Open 的默认行为。按需模式的加载、卸载与关闭需由调用方串行执行。
type Options struct {
	OnDemand                 bool // BIFF5 及以后延迟解析工作表，仍在内存保留源数据。
	RaggedRows               bool // Row 省略行尾空单元格。
	FormattingInfo           bool // 保留 Blank 类型，并将格式空格、合并区域计入尺寸。
	IgnoreWorkbookCorruption bool // 仅允许普通 Workbook 流与根迷你流扇区重叠。
}

var (
	ErrSheetIndex        = errors.New("xlrd: worksheet index out of range")
	ErrReleased          = errors.New("xlrd: workbook data released")
	ErrNotOnDemand       = errors.New("xlrd: on-demand loading unavailable")
	ErrUnsupportedFormat = errors.New("xlrd: unsupported file format")
	ErrEncrypted         = errors.New("xlrd: encrypted workbooks unsupported")
)

type sheetSource struct {
	name       string
	visibility int
	data       records
}
type lazyData struct {
	sources []sheetSource
	strings []string
	styles  dateStyles
}

func (b *Book) sheetName(i int) string {
	if b.lazy != nil {
		return b.lazy.sources[i].name
	}
	return b.Sheets[i].Name
}

// SheetNames 返回标签顺序中的名称，不触发加载。
func (b *Book) SheetNames() []string {
	result := make([]string, len(b.Sheets))
	for i := range result {
		result[i] = b.sheetName(i)
	}
	return result
}

func (b *Book) SheetLoaded(i int) bool { return i >= 0 && i < len(b.Sheets) && b.Sheets[i] != nil }

// SheetByIndex 返回已加载的工作表，首次访问时解析并缓存。解析失败不会留下半张表。
func (b *Book) SheetByIndex(i int) (*Sheet, error) {
	if i < 0 || i >= len(b.Sheets) {
		return nil, fmt.Errorf("%w: %d", ErrSheetIndex, i)
	}
	if s := b.Sheets[i]; s != nil {
		return s, nil
	}
	if b.lazy == nil || b.lazy.sources[i].data == nil {
		return nil, ErrReleased
	}
	src := b.lazy.sources[i]
	s := &Sheet{Name: src.name, Visibility: src.visibility, index: i, book: b, encodingInfo: b.encoding(), styles: b.XFs}
	if err := s.read(src.data, b.lazy.strings, b.lazy.styles); err != nil {
		return nil, fmt.Errorf("sheet %q: %w", s.Name, err)
	}
	b.Sheets[i] = s
	return s, nil
}

// UnloadSheet 释放工作簿持有的工作表引用，已返回的指针仍可读取。
func (b *Book) UnloadSheet(i int) error {
	if i < 0 || i >= len(b.Sheets) {
		return ErrSheetIndex
	}
	if b.lazy == nil {
		return ErrNotOnDemand
	}
	if b.lazy.sources[i].data == nil {
		return ErrReleased
	}
	b.Sheets[i] = nil
	return nil
}

// Close 释放按需解析使用的缓冲区。可重复调用，已加载的工作表不受影响。
func (b *Book) Close() error {
	if b.lazy != nil {
		b.lazy.strings = nil
		b.lazy.styles = nil
		for i := range b.lazy.sources {
			b.lazy.sources[i].data = nil
		}
	}
	return nil
}

// RowLen 返回该行实际输出长度，越界返回 0。
func (s *Sheet) RowLen(row int) int {
	if row < 0 || row >= s.NRows {
		return 0
	}
	if s.book == nil || !s.book.options.RaggedRows {
		return s.NCols
	}
	cells := s.rows[uint16(row)]
	for i := len(cells) - 1; i >= 0; i-- {
		if cells[i].kind != Empty {
			return int(cells[i].col) + 1
		}
	}
	// xlrd.tidy_dimensions 在合并区域扩展出的最后一行放入一个 Empty。
	if s.book.options.FormattingInfo && row == s.NRows-1 && len(s.MergedCells) > 0 {
		return 1
	}
	return 0
}
