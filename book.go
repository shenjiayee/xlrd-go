package xlrd

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"slices"
)

// Book lists worksheets in workbook order.
type Book struct {
	options         Options
	lazy            *lazyData
	richStrings     map[uint32][]RichTextRun
	NamedStyles     map[string]NamedStyle
	Countries       [2]uint16
	UserName        string
	Names           []*DefinedName
	tabs            []int
	SupportingBooks []SupportingBook
	links           []sheetLink
	legacyLinks     []legacyLink
	Sheets          []*Sheet // OnDemand 模式下未加载的槽位为 nil，请使用 SheetByIndex。
	BIFFVersion     int
	CodePage        uint16
	Fonts           []Font
	XFs             []XF
	Formats         map[uint16]string
	Palette         map[uint16]uint32 // RGB as 0xRRGGBB
	DateMode        int               // 0 for 1900, 1 for 1904
}

// SheetByName returns a worksheet by exact name.
func (b *Book) SheetByName(name string) (*Sheet, bool) {
	for i := range b.Sheets {
		if b.sheetName(i) == name {
			s, err := b.SheetByIndex(i)
			return s, err == nil
		}
	}
	return nil, false
}

// Open reads an unencrypted BIFF workbook.
func Open(path string) (*Book, error) {
	return OpenWithOptions(path, Options{})
}

func OpenWithOptions(path string, opts Options) (*Book, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	book, err := openData(data, opts)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return book, nil
}

// OpenBytes reads a complete XLS file without retaining its input buffer.
func OpenBytes(data []byte) (*Book, error) {
	return OpenBytesWithOptions(data, Options{})
}

func OpenBytesWithOptions(data []byte, opts Options) (*Book, error) {
	if opts.OnDemand {
		data = slices.Clone(data)
	}
	return openData(data, opts)
}
func openData(data []byte, opts Options) (*Book, error) {
	if len(data) >= 2 && data[0] == 9 {
		return parseWithOptions(data, opts)
	}
	if len(data) >= 4 && string(data[:4]) == "PK\x03\x04" {
		format, err := InspectFormat(data)
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedFormat, format)
	}
	stream, err := readWorkbookStream(data, opts.IgnoreWorkbookCorruption)
	if err != nil {
		return nil, err
	}
	return parseWithOptions(stream, opts)
}

type records []byte

func (r *records) next() (uint16, []byte, error) {
	b := *r
	if len(b) < 4 {
		return 0, nil, io.ErrUnexpectedEOF
	}
	end := 4 + int(le.Uint16(b[2:]))
	if end > len(b) {
		return 0, nil, io.ErrUnexpectedEOF
	}
	*r = b[end:]
	return le.Uint16(b), b[4:end], nil
}

func (b *Book) encoding() encodingInfo { return encodingInfo{b.BIFFVersion, b.CodePage} }

func parseBook(data []byte) (*Book, error) {
	return parseWithOptions(data, Options{})
}
func parseWithOptions(data []byte, opts Options) (*Book, error) {
	r := records(data)
	v, kind, err := r.bof()
	if err != nil {
		return nil, err
	}
	book := &Book{BIFFVersion: v, Formats: make(map[uint16]string), Palette: defaultPalette(v)}
	book.options = opts
	if v <= 40 && kind == 0x10 {
		if err := book.oldSheet("Sheet 1", data); err != nil {
			return nil, err
		}
		return book, nil
	}
	if kind != 5 && v != 45 {
		return nil, fmt.Errorf("expected workbook, got stream %#x", kind)
	}
	var offsets []int
	var strings []string
	for {
		id, b, err := r.next()
		if err != nil {
			return nil, err
		}
		switch id {
		case 0x18, 0x17, 0x1ae, 0x23:
			if v >= 50 {
				if err := book.nameRecord(id, b, &r); err != nil {
					return nil, fmt.Errorf("record %#x: %w", id, err)
				}
			}
		case 0x8f: // BIFF4W SHEETHDR
			if v != 45 {
				continue
			}
			if len(b) < 5 || uint64(le.Uint32(b)) > uint64(len(r)) {
				return nil, io.ErrUnexpectedEOF
			}
			name, err := book.encoding().shortString(b[4:])
			if err != nil {
				return nil, err
			}
			n := le.Uint32(b)
			child := &Book{BIFFVersion: 40, CodePage: book.CodePage, Formats: make(map[uint16]string), Palette: defaultPalette(40)}
			child.options = opts
			if err := child.oldSheet(name, r[:n]); err != nil {
				return nil, err
			}
			book.Sheets = append(book.Sheets, child.Sheets...)
			book.DateMode = child.DateMode
			book.Fonts, book.XFs, book.Formats, book.Palette = child.Fonts, child.XFs, child.Formats, child.Palette
			r = r[n:]
		case 0x85:
			if v == 45 {
				continue
			}
			if len(b) < 7 {
				return nil, io.ErrUnexpectedEOF
			}
			if b[5] != 0 {
				book.tabs = append(book.tabs, -2)
				continue
			}
			book.tabs = append(book.tabs, len(book.Sheets))
			name, err := book.encoding().shortString(b[6:])
			if err != nil {
				return nil, err
			}
			offsets = append(offsets, int(le.Uint32(b)))
			book.Sheets = append(book.Sheets, &Sheet{Name: name, Visibility: int(b[4] & 3)})
		case 0xfc:
			more, err := r.continuations()
			if err != nil {
				return nil, err
			}
			book.richStrings = make(map[uint32][]RichTextRun)
			strings, err = parseStrings(b, more, book.richStrings)
			if err != nil {
				return nil, fmt.Errorf("SST: %w", err)
			}
		case 0xa:
			book.resolveNames()
			styles := book.dateStyles()
			if opts.OnDemand && v >= 50 {
				book.lazy = &lazyData{sources: make([]sheetSource, len(offsets)), strings: strings, styles: styles}
			}
			// Tab order need not match physical order. Limit each reader to
			// its own stream even if the sheet's EOF record is missing.
			order := make([]int, len(offsets))
			for i := range order {
				order[i] = i
			}
			slices.SortFunc(order, func(i, j int) int { return cmp.Compare(offsets[i], offsets[j]) })
			end := len(data)
			for _, i := range slices.Backward(order) {
				s := book.Sheets[i]
				s.book, s.index = book, i
				s.encodingInfo = book.encoding()
				s.styles = book.XFs
				off := offsets[i]
				if off < len(data)-len(r) || off >= end {
					return nil, fmt.Errorf("invalid offset for %q", s.Name)
				}
				if book.lazy != nil {
					book.lazy.sources[i] = sheetSource{s.Name, s.Visibility, data[off:end]}
					book.Sheets[i] = nil
				} else if err := s.read(data[off:end], strings, styles); err != nil {
					return nil, fmt.Errorf("sheet %q: %w", s.Name, err)
				}
				end = off
			}

			return book, nil
		default:
			if err := book.global(id, b, &r); err != nil {
				return nil, fmt.Errorf("record %#x: %w", id, err)
			}
		}
	}
}
