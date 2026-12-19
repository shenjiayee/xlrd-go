package xlrd

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

// TestFixture compares every cell with the Python xlrd snapshot.
func TestFixture(t *testing.T) {
	checkFixture(t, "basic", 0)
	checkFixture(t, "dates", 1)
	checkFixture(t, "styled", 0)
	checkFixture(t, "layout", 0)
}

func checkFixture(t *testing.T, name string, mode int) {
	base := "testdata/" + name
	data, err := os.ReadFile(base + ".xls")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1}) {
		t.Fatal("missing OLE signature")
	}
	raw, err := os.ReadFile(base + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var sheets []struct {
		Name       string
		Visibility int
		Merged     [][4]int
		Rows       [][][2]any
	}
	if err := json.Unmarshal(raw, &sheets); err != nil {
		t.Fatal(err)
	}
	if name == "basic" && (len(sheets) != 2 || sheets[0].Name != "数据" || len(sheets[0].Rows) != 3 || sheets[1].Name != "Empty" || len(sheets[1].Rows) != 0) {
		t.Fatal("unexpected reference sheets")
	}
	book, err := Open(base + ".xls")
	if err != nil {
		t.Fatal(err)
	}
	if book.DateMode != mode {
		t.Fatalf("%s: got date mode %d", name, book.DateMode)
	}
	if len(book.Sheets) != len(sheets) {
		t.Fatalf("got %d sheets", len(book.Sheets))
	}
	for i, want := range sheets {
		s := book.Sheets[i]
		if s.Visibility != want.Visibility || len(s.MergedCells) != len(want.Merged) {
			t.Fatalf("unexpected sheet metadata for %s", s.Name)
		}
		for j, m := range want.Merged {
			if s.MergedCells[j] != (Range{m[0], m[1], m[2], m[3]}) {
				t.Fatalf("unexpected merge on %s: %+v", s.Name, s.MergedCells[j])
			}
		}
		if s.Name != want.Name || s.NRows != len(want.Rows) {
			t.Fatalf("sheet %d: got %q with %d rows", i, s.Name, s.NRows)
		}
		for row, values := range want.Rows {
			if s.NCols != len(values) {
				t.Fatalf("%s row %d: got %d columns", s.Name, row, s.NCols)
			}
			for col, pair := range values {
				expected := Cell{int(pair[0].(float64)), pair[1]}
				if expected.Type == Boolean || expected.Type == Error {
					expected.Value = int(pair[1].(float64))
				}
				if got := s.Cell(row, col); got != expected {
					t.Errorf("%s (%d,%d): got %#v, want %#v", s.Name, row, col, got, expected)
				}
			}
		}
	}
}

func TestSharedStrings(t *testing.T) {
	// Compressed é, then a wide character, rich text and phonetic data,
	// followed by another string at a record boundary.
	first := []byte{2, 0, 0, 0, 2, 0, 0, 0, 2, 0, 12, 1, 0, 2, 0, 0, 0, 0xe9}
	more := [][]byte{{1, 0x60, 0x4f, 0, 0}, {0, 0, 0, 0}, {1, 0, 0, 'A'}}
	got, err := sharedStrings(first, more)
	if err != nil || len(got) != 2 || got[0] != "é你" || got[1] != "A" {
		t.Fatalf("%q: %v", got, err)
	}
	if _, err := sharedStrings(first, more[:2]); err == nil {
		t.Fatal("accepted incomplete SST")
	}
}

func TestInvalidChain(t *testing.T) {
	for _, next := range []uint32{0, 1, endChain} {
		s := sectors{data: make([]byte, 512), size: 512, fat: []uint32{next}}
		if _, err := s.read(0, 1024, false); err == nil {
			t.Fatalf("accepted bad chain with next %d", next)
		}
	}
}

func TestRK(t *testing.T) {
	for raw, want := range map[uint32]float64{0xfffffffe: -1, 171: 0.42, 0x3ff80000: 1.5, 0x3ff80001: 0.015} {
		if got := rk(raw); got != want {
			t.Errorf("rk(%x)=%g, want %g", raw, got, want)
		}
	}
}

func TestSheetRecords(t *testing.T) {
	data := records{
		0x09, 8, 4, 0, 0, 6, 0x10, 0, // worksheet BOF
		0xbd, 0, 18, 0, 2, 0, 1, 0, 0, 0, 6, 0, 0, 0, 0, 0, 10, 0, 0, 0, 2, 0, // MULRK
		3, 2, 14, 0, 2, 0, 3, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xf8, 0x3f, // NUMBER
		5, 2, 8, 0, 2, 0, 4, 0, 0, 0, 7, 1, // BOOLERR
		10, 0, 0, 0,
	}
	s := &Sheet{}
	if err := s.read(data, nil, nil); err != nil {
		t.Fatal(err)
	}
	for i, want := range []Cell{{Empty, ""}, {Number, 1.0}, {Number, 2.0}, {Number, 1.5}, {Error, 7}} {
		if got := s.Cell(2, i); got != want {
			t.Errorf("column %d: got %#v, want %#v", i, got, want)
		}
	}
	for i := range data {
		if err := s.read(data[:i], nil, nil); err == nil {
			t.Fatalf("accepted truncated sheet at byte %d", i)
		}
	}
}
