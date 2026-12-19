package xlrd

import (
	"testing"
	"unicode/utf16"
)

func TestStyleAndLayout(t *testing.T) {
	b, err := Open("testdata/styled.xls")
	if err != nil {
		t.Fatal(err)
	}
	s := b.Sheets[0]
	if !s.Pane.Present || !s.Pane.Frozen || s.Pane.X != 1 || s.Pane.Y != 2 {
		t.Fatalf("pane %+v", s.Pane)
	}
	if !s.RowInfo[1].Hidden || s.RowInfo[1].Height != 420 || !s.ColInfo[2].Hidden || s.ColWidth(1) != 4096 {
		t.Fatal("row/column overrides lost")
	}
	index := s.XFIndex(0, 0)
	if index != 17 || s.XFIndex(0, 1) != index || s.NCols != 1 || s.Cell(0, 1).Type != Empty {
		t.Fatal("formatted blank lost or changed dimensions")
	}
	x := b.XFs[index]
	f := b.Fonts[x.FontIndex]
	if f.Name != "Arial" || f.Height != 240 || !f.Bold || !f.Italic || f.Weight != 700 || b.Palette[f.Color] != 0x0a55aa {
		t.Fatalf("font %+v", f)
	}
	if x.Locked || !x.FormulaHidden || !x.Alignment.Wrapped || x.Alignment.Horizontal != 2 || x.Alignment.Vertical != 1 || x.Border.Bottom != (Edge{1, 10}) || x.Fill != (Fill{1, 13, 65}) {
		t.Fatalf("style %+v", x)
	}
	if pattern, ok := b.NumberFormat(x.FormatID); !ok || pattern != "0.000 \"kg\"" {
		t.Fatal(pattern)
	}
	if pattern, ok := b.NumberFormat(14); !ok || pattern != "m/d/yy" {
		t.Fatal(pattern)
	}
}

func record(id uint16, data ...byte) []byte {
	out := le.AppendUint16(nil, id)
	out = le.AppendUint16(out, uint16(len(data)))
	return append(out, data...)
}
func wide(value string) []byte {
	var result []byte
	for _, unit := range utf16.Encode([]rune(value)) {
		result = le.AppendUint16(result, unit)
	}
	return result
}
func field(value string) []byte {
	b := wide(value + "\x00")
	return append(le.AppendUint32(nil, uint32(len(b)/2)), b...)
}

func TestNotesAndLinks(t *testing.T) {
	data := record(0x809, 0, 6, 16, 0)
	obj := make([]byte, 22)
	obj[0], obj[2], obj[4], obj[6] = 0x15, 18, 25, 7
	txo := make([]byte, 18)
	txo[10], txo[12] = 3, 24
	data = append(data, record(0x5d, obj...)...)
	data = append(data, record(0x1b6, txo...)...)
	data = append(data, record(0x3c, 0, 'A')...)
	data = append(data, record(0x3c, append([]byte{1}, wide("中文")...)...)...)
	data = append(data, record(0x3c, 0, 0, 4, 0, 0, 0, 0, 0)...)
	data = append(data, record(0x3c, 1, 0, 6, 0, 0, 0, 0, 0, 3, 0, 0, 0, 0, 0, 0, 0)...)
	data = append(data, record(0x1c, 3, 0, 1, 0, 2, 0, 7, 0, 3, 0, 0, 'A', 'm', 'y')...)
	link := make([]byte, 32)
	link[2], link[6], link[28] = 5, 3, 0x18
	link = append(link, field("跳转")...)
	link = append(link, field("Sheet2!A1")...)
	data = append(data, record(0x1b8, link...)...)
	tip := append([]byte{0, 8}, link[:8]...)
	data = append(data, record(0x800, append(tip, wide("提示\x00")...)...)...)
	data = append(data, record(10)...)
	s := new(Sheet)
	if err := s.read(data, nil, nil); err != nil {
		t.Fatal(err)
	}
	n, ok := s.NoteAt(3, 1)
	runs := s.NoteRichText(3, 1)
	if len(runs) != 2 || runs[0] != (RichTextRun{0, 4}) || runs[1] != (RichTextRun{1, 6}) {
		t.Fatalf("note runs %v", runs)
	}
	runs[0].FontIndex = 8
	if s.NoteRichText(3, 1)[0].FontIndex != 4 {
		t.Fatal("shared note run storage")
	}
	if !ok || n.Text != "A中文" || !n.Visible || n.Author != "Amy" {
		t.Fatalf("note %+v", n)
	}
	h, ok := s.HyperlinkAt(5, 3)
	if !ok || h.Type != "workbook" || h.TextMark != "Sheet2!A1" || h.Description != "跳转" || h.QuickTip != "提示" {
		t.Fatalf("link %+v", h)
	}
	if _, ok := s.HyperlinkAt(6, 3); ok {
		t.Fatal("inclusive range end")
	}
	if s.NRows != 0 || s.NCols != 0 {
		t.Fatal("metadata expanded sheet")
	}
}

func TestLinkMonikers(t *testing.T) {
	h := make([]byte, 32)
	h[28] = 1
	url := append(h, 0xe0, 0xc9, 0xea, 0x79, 0xf9, 0xba, 0xce, 0x11, 0x8c, 0x82, 0, 0xaa, 0, 0x4b, 0xa9, 0xb)
	target := wide("https://example.org/\x00")
	url = le.AppendUint32(url, uint32(len(target)))
	url = append(url, target...)
	local := append(h, 3, 3, 0, 0, 0, 0, 0, 0, 0xc0, 0, 0, 0, 0, 0, 0, 0x46)
	local = append(local, 1, 0, 6, 0, 0, 0, 'a', '.', 'x', 'l', 's', 0)
	local = append(local, make([]byte, 28)...)
	unc := append(h, field("\\\\server\\file")...)
	unc[29] = 1
	for _, tc := range []struct {
		b    []byte
		want string
	}{{url, "https://example.org/"}, {local, "..\\a.xls"}, {unc, "\\\\server\\file"}} {
		got, err := parseLink(tc.b)
		if err != nil || got.URLOrPath != tc.want {
			t.Errorf("%+v: %v", got, err)
		}
		for i := range tc.b {
			if _, err := parseLink(tc.b[:i]); err == nil {
				t.Fatalf("accepted truncated %s at %d", tc.want, i)
			}
		}
	}
}

func TestSparseCells(t *testing.T) {
	s := &Sheet{rows: make(map[uint16][]slot)}
	for _, col := range []int{255, 0, 2, 1, 2} {
		s.put(65535, col, 3, Cell{Number, float64(col)})
	}
	if s.NRows != 65536 || s.NCols != 256 || len(s.rows) != 1 || len(s.rows[65535]) != 4 {
		t.Fatal("sparse layout")
	}
	for i, c := range s.Row(65535) {
		if c != s.Cell(65535, i) {
			t.Fatalf("row and cell differ at %d", i)
		}
	}
	if s.XFIndex(65535, 255) != 3 || s.XFIndex(1, 0) != 15 || s.XFIndex(-1, 0) != -1 {
		t.Fatal("bad XF lookup")
	}
	if _, ok := s.StyleAt(0, 0); ok {
		t.Fatal("nonexistent style")
	}
	column := s.Column(2)
	if len(column) != 65536 || column[65535].Value != 2.0 || column[0].Type != Empty || s.Column(256) != nil {
		t.Fatal("bad column")
	}
	s.blank(0, 0, 1)
	for pos := range s.Cells() {
		if pos != (Position{65535, 0}) {
			t.Fatal(pos)
		}
		break
	}
}
