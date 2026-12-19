package xlrd

import (
	"math"
	"os"
	"testing"
	"time"
)

func TestOpenBytes(t *testing.T) {
	data, err := os.ReadFile("testdata/dates.xls")
	if err != nil {
		t.Fatal(err)
	}
	book, err := OpenBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	clear(data)
	s, ok := book.SheetByName("日期与公式")
	if !ok {
		t.Fatal("sheet missing")
	}
	if _, ok := book.SheetByName("missing"); ok {
		t.Fatal("found missing sheet")
	}
	row := s.Row(0)
	if len(row) != 6 || row[0].Type != Date || row[1].Type != Empty {
		t.Fatalf("unexpected row %v", row)
	}
	dt, err := book.DateTime(row[0].Value.(float64))
	if err != nil || dt.Format(time.RFC3339) != "2024-02-29T12:34:56Z" {
		t.Fatalf("%v %v", dt, err)
	}
	row[0] = Cell{}
	if s.Cell(0, 0).Type != Date || s.Row(-1) != nil || s.Row(s.NRows) != nil {
		t.Fatal("unexpected row access")
	}
}

func TestDateTime(t *testing.T) {
	for _, tc := range []struct {
		mode   int
		serial float64
		want   string
	}{
		{0, 0, "1899-12-31T00:00:00Z"},
		{0, 59, "1900-02-28T00:00:00Z"},
		{0, 60, "1900-02-28T00:00:00Z"},
		{0, 61, "1900-03-01T00:00:00Z"},
		{0, 1.999999999, "1900-01-02T00:00:00Z"},
		{1, 0.5, "1904-01-01T12:00:00Z"},
		{1, -0.25, "1903-12-31T18:00:00Z"},
		{1, 1.0 / 86400000, "1904-01-01T00:00:00.001Z"},
	} {
		b := Book{DateMode: tc.mode}
		got, err := b.DateTime(tc.serial)
		if err != nil || got.Format(time.RFC3339Nano) != tc.want {
			t.Errorf("%+v: %v %v", tc, got, err)
		}
	}
	var b Book
	for _, bad := range []float64{math.NaN(), math.Inf(1), 3000000, -800000} {
		if _, err := b.DateTime(bad); err == nil {
			t.Errorf("accepted bad serial %v", bad)
		}
	}
	b.DateMode = 2
	if _, err := b.DateTime(1); err == nil {
		t.Fatal("accepted invalid date mode")
	}
}

func TestDateFormat(t *testing.T) {
	for format, want := range map[string]bool{
		"General": false, "[Red]0.00": false, "0 \"days\"": false, "0\\d_m*s": false,
		"[$-409]mmm d, yyyy": true, "[h]:mm:ss": true, "hh:mm:ss.000": true,
	} {
		if dateFormat(format) != want {
			t.Errorf("format %q", format)
		}
	}
}

func TestFormulaString(t *testing.T) {
	b := make([]byte, 22)
	b[12], b[13] = 255, 255
	r := records{0xbc, 4, 0, 0, 7, 2, 4, 0, 2, 0, 0, 'A', 0x3c, 0, 3, 0, 1, 0x60, 0x4f}
	cell, err := r.formula(b, nil, encodingInfo{version: 80})
	if err != nil || cell != (Cell{Text, "A你"}) || len(r) != 0 {
		t.Fatalf("%v, %v", cell, err)
	}
	for _, bad := range []records{nil, {10, 0, 0, 0}, {7, 2, 3, 0, 1, 0, 0}} {
		if _, err := bad.formula(b, nil, encodingInfo{version: 80}); err == nil {
			t.Error("accepted missing or incomplete formula text")
		}
	}
	b[6] = 4
	if _, err := r.formula(b, nil, encodingInfo{version: 80}); err == nil {
		t.Error("accepted unknown cache type")
	}
}

func TestDamagedWorkbook(t *testing.T) {
	data, err := os.ReadFile("testdata/basic.xls")
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < len(data); n += 512 {
		if _, err := OpenBytes(data[:n]); err == nil {
			t.Fatalf("accepted %d bytes", n)
		}
	}
	stream, err := workbookStream(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, offset := range []int{0, 2, 4, 6} {
		broken := append([]byte(nil), stream...)
		le.PutUint16(broken[offset:], 0xffff)
		if _, err := parseBook(broken); err == nil {
			t.Errorf("accepted invalid BOF at %d", offset)
		}
	}
}

func FuzzWorkbook(f *testing.F) {
	for _, name := range []string{"basic", "dates", "styled", "layout"} {
		data, err := os.ReadFile("testdata/" + name + ".xls")
		if err != nil {
			f.Fatal(err)
		}
		stream, err := workbookStream(data)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
		f.Add(stream)
	}
	for _, id := range []uint16{9, 0x209, 0x409} {
		f.Add(append(record(id, 0, 0, 16, 0), record(10)...))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = OpenBytes(data)
		if b, err := OpenBytesWithOptions(data, Options{OnDemand: true, FormattingInfo: true, RaggedRows: true}); err == nil {
			if s, err := b.SheetByIndex(0); err == nil {
				_ = s.Row(s.NRows - 1)
			}
			b.Close()
		}
	})
}
