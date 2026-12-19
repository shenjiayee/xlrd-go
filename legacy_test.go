package xlrd

import (
	"math"
	"testing"
)

func TestLegacyEncodings(t *testing.T) {
	for _, tc := range []struct {
		page      uint16
		raw, want string
	}{
		{936, "\xd6\xd0\xce\xc4", "中文"}, {950, "\xa4\xa4\xa4\xe5", "中文"},
		{932, "\x93\xfa\x96\x7b", "日本"}, {949, "\xc7\xd1\xb1\xdb", "한글"},
		{1251, "\xc4", "Д"}, {1252, "\x80", "€"}, {0, "\xe9", "é"}, {65001, "文本", "文本"},
	} {
		e := encodingInfo{page: tc.page}
		got, err := e.text([]byte(tc.raw))
		if err != nil || got != tc.want {
			t.Errorf("cp%d got %q err %v", tc.page, got, err)
		}
	}
	for _, cp := range []uint16{936, 950, 949, 65535, 65001} {
		if _, err := (encodingInfo{page: cp}).text([]byte{0xff}); err == nil {
			t.Errorf("accepted invalid cp%d", cp)
		}
	}
}

func TestBIFF2(t *testing.T) {
	data := record(9, 2, 0, 16, 0)
	data = append(data, record(0x42, 0xa8, 3)...)
	data = append(data, record(0x24, 0, 2, 0, 10)...)
	data = append(data, record(2, 0, 0, 0, 0, 64, 0, 0, 42, 0)...)
	data = append(data, record(4, 1, 0, 0, 0, 64, 0, 0, 4, 0xd6, 0xd0, 0xce, 0xc4)...)
	data = append(data, record(5, 2, 0, 0, 0, 64, 0, 0, 1, 0)...)
	data = append(data, record(3, le.AppendUint64([]byte{3, 0, 0, 0, 64, 0, 0}, math.Float64bits(1.25))...)...)
	data = append(data, record(6, 4, 0, 0, 0, 64, 0, 0, 0, 0, 0, 0, 0, 0, 255, 255, 0)...)
	data = append(data, record(7, 2, 'O', 'K')...)
	data = append(data, record(0x1c, 0, 0, 0, 0, 4, 0, 'a', 'b')...)
	data = append(data, record(0x1c, 255, 255, 0, 0, 2, 0, 'c', 'd')...)
	data = append(data, record(10)...)
	b, err := OpenBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	s := b.Sheets[0]
	if b.BIFFVersion != 20 || s.Name != "Sheet 1" || s.ColWidth(2) != 2560 || s.XFIndex(0, 0) != 16 {
		t.Fatal("BIFF2 metadata")
	}
	for row, want := range []Cell{{Number, 42.0}, {Text, "中文"}, {Boolean, 1}, {Number, 1.25}, {Text, "OK"}} {
		if got := s.Cell(row, 0); got != want {
			t.Errorf("row %d: %+v", row, got)
		}
	}
	if n, ok := s.NoteAt(0, 0); !ok || n.Text != "abcd" {
		t.Error("missing old note")
	}
}

func TestBIFF21(t *testing.T) {
	data := record(9, 2, 0, 16, 0)
	data = append(data, record(0x43, 0, 0, 64, 8)...)
	data = append(data, record(0x44, 0, 0)...)
	data = append(data, record(2, 0, 0, 0, 0, 63, 0, 0, 1, 0)...)
	data = append(data, record(10)...)
	b, err := OpenBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	if b.BIFFVersion != 21 || b.XFs[0].Border.Left.Style != 1 || b.Sheets[0].XFIndex(0, 0) != 0 {
		t.Fatal("BIFF2.1 XF")
	}
}

func TestBIFF3And4(t *testing.T) {
	for _, id := range []uint16{0x209, 0x409} {
		data := record(id, 0, 0, 16, 0)
		data = append(data, record(id+0x3a, make([]byte, 12)...)...)
		data = append(data, record(0x204, 0, 0, 0, 0, 0, 0, 1, 0, 0xe9)...)
		data = append(data, record(10)...)
		b, err := OpenBytes(data)
		if err != nil {
			t.Fatal(err)
		}
		if b.Sheets[0].Cell(0, 0) != (Cell{Text, "é"}) || len(b.XFs) != 1 {
			t.Fatal("early worksheet")
		}
		if id == 0x409 {
			globals := record(0x409, 0, 0, 0, 1)
			for _, name := range []byte{'A', 'B'} {
				hdr := append(le.AppendUint32(nil, uint32(len(data))), 1, name)
				globals = append(globals, record(0x8f, hdr...)...)
				globals = append(globals, data...)
			}
			globals = append(globals, record(10)...)
			wb, err := OpenBytes(globals)
			if err != nil || wb.BIFFVersion != 45 || len(wb.Sheets) != 2 || wb.Sheets[1].Name != "B" {
				t.Fatalf("BIFF4W %v", err)
			}
		}
	}
}

func TestBIFF5And7(t *testing.T) {
	for _, v := range []int{50, 70} {
		year := uint16(1993)
		if v == 70 {
			year = 1995
		}
		data := record(0x809, 0, 5, 5, 0, 0, 0, byte(year), byte(year>>8))
		data = append(data, record(0x42, 0xa8, 3)...)
		data = append(data, record(0xe0, make([]byte, 16)...)...)
		offset := len(data) + 4
		data = append(data, record(0x85, 0, 0, 0, 0, 0, 0, 4, 0xd6, 0xd0, 0xce, 0xc4)...)
		data = append(data, record(10)...)
		le.PutUint32(data[offset:], uint32(len(data)))
		data = append(data, record(0x809, 0, 5, 16, 0)...)
		data = append(data, record(0x204, 0, 0, 0, 0, 0, 0, 2, 0, 0xd6, 0xd0)...)
		data = append(data, record(10)...)
		b, err := OpenBytes(data)
		if err != nil {
			t.Fatal(err)
		}
		if b.BIFFVersion != v || b.Sheets[0].Name != "中文" || b.Sheets[0].Cell(0, 0).Value != "中" {
			t.Fatalf("BIFF%d failed", v)
		}
	}
}
