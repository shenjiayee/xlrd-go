package xlrd

import (
	"math"
	"testing"
)

func TestFormulaCacheAndText(t *testing.T) {
	book, err := Open("testdata/dates.xls")
	if err != nil {
		t.Fatal(err)
	}
	s := book.Sheets[1]
	if _, ok := s.FormulaAt(0, 0); ok {
		t.Fatal("ordinary date reported as formula")
	}
	for col, want := range []string{"1.0+2.0", "1.0=1.0", "1.0/0.0", "\"\"", "60.0+1.0", "\"中文\""} {
		f, ok := s.FormulaAt(2, col)
		if !ok || f.Err != nil || f.Text != want {
			t.Fatalf("col %d: %+v", col, f)
		}
		clear(f.Tokens)
		if again, _ := s.FormulaAt(2, col); again.Text != want {
			t.Fatal("caller mutated stored tokens")
		}
	}
	if s.Cell(2, 3) != (Cell{Text, ""}) {
		t.Fatal("empty string cache lost")
	}
}

func formulaRecord(row, col int, value float64, tokens ...byte) []byte {
	b := make([]byte, 22)
	le.PutUint16(b, uint16(row))
	le.PutUint16(b[2:], uint16(col))
	le.PutUint64(b[6:], math.Float64bits(value))
	le.PutUint16(b[20:], uint16(len(tokens)))
	return record(6, append(b, tokens...)...)
}

func TestGroupFormulas(t *testing.T) {
	for _, array := range []bool{false, true} {
		data := record(0x809, 0, 6, 16, 0)
		anchor := []byte{1, 1, 0, 1, 0}
		// String cache marker forces STRING consumption past the group record.
		data = append(data, formulaRecord(1, 1, math.Float64frombits(0xffff000000000000), anchor...)...)
		id, size := uint16(0x4bc), 10
		tokens := []byte{0x4c, 0, 0, 255, 192} // same row, previous column
		if array {
			id, size = 0x221, 14
			tokens = []byte{0x44, 1, 0, 0, 192}
		}
		header := make([]byte, size)
		header[0], header[2], header[4], header[5] = 1, 2, 1, 2
		header[size-2] = byte(len(tokens))
		data = append(data, record(id, append(header, tokens...)...)...)
		data = append(data, record(0x207, 1, 0, 0, 'X')...)
		data = append(data, formulaRecord(2, 2, 123, anchor...)...)
		data = append(data, record(10)...)
		s := new(Sheet)
		if err := s.read(data, nil, nil); err != nil {
			t.Fatal(err)
		}
		first, _ := s.FormulaAt(1, 1)
		f, ok := s.FormulaAt(2, 2)
		want := "B3"
		if array {
			want = "A2"
		}
		if !ok || f.Err != nil || f.Array != array || f.Shared == array || f.Group != (Range{1, 3, 1, 3}) || len(f.GroupTokens) != 5 || first.Text != "A2" || f.Text != want {
			t.Fatalf("first %+v second %+v", first, f)
		}
		if s.Cell(1, 1).Value != "X" || s.Cell(2, 2).Value != 123.0 {
			t.Fatal("cached results changed")
		}
	}
}

func TestUnsupportedFormulaKeepsCache(t *testing.T) {
	data := record(0x809, 0, 6, 16, 0)
	for row, tokens := range [][]byte{{0x18}, {1, 0, 0, 0, 0}, {3}, {0x44, 1}, {0x21, 255, 255}, {0x17, 1, 1}} {
		data = append(data, formulaRecord(row, 0, 91, tokens...)...)
	}
	// A truncated token stream still has a complete cache and flags.
	broken := formulaRecord(6, 0, 91, 0x1e, 1, 0)
	le.PutUint16(broken[24:], 8)
	data = append(data, broken...)
	data = append(data, record(10)...)
	s := new(Sheet)
	if err := s.read(data, nil, nil); err != nil {
		t.Fatal(err)
	}
	for i := range 7 {
		f, ok := s.FormulaAt(i, 0)
		if !ok || f.Err == nil || (i < 6 && len(f.Tokens) == 0) || s.Cell(i, 0).Value != 91.0 {
			t.Fatalf("%d: %+v", i, f)
		}
	}
}

func TestDefinedNames(t *testing.T) {
	b := &Book{BIFFVersion: 80, Sheets: []*Sheet{{Name: "O'Brien"}, {Name: "Second"}}, tabs: []int{0, 1}}
	var r records
	if err := b.nameRecord(0x1ae, []byte{2, 0, 1, 4}, &r); err != nil {
		t.Fatal(err)
	}
	r = record(0x3c, 0, 0, 0, 0)
	if err := b.nameRecord(0x17, []byte{1, 0, 0, 0}, &r); err != nil {
		t.Fatal(err)
	}
	add := func(name string, scope byte, tokens ...byte) {
		d := make([]byte, 15)
		d[3], d[4], d[8] = byte(len(name)), byte(len(tokens)), scope
		if err := b.nameRecord(0x18, append(append(d, name...), tokens...), &r); err != nil {
			t.Fatal(err)
		}
	}
	add("Sales", 0, 0x3b, 0, 0, 1, 0, 3, 0, 0, 0, 2, 0)
	add("Sales", 1, 0x1e, 2, 0, 0x1e, 3, 0, 5)
	add("Cycle", 0, 0x23, 3, 0, 0, 0)
	add("Alias", 0, 0x23, 1, 0, 0, 0)
	add("Origin", 0, 0x3a, 0, 0, 0, 0, 0, 0)
	b.resolveNames()
	s := b.Sheets[0]
	s.book = b
	stream := record(0x809, 0, 6, 16, 0)
	stream = append(stream, formulaRecord(0, 0, 99, 0x43, 2, 0, 0, 0)...)
	stream = append(stream, record(10)...)
	if err := s.read(stream, nil, nil); err != nil {
		t.Fatal(err)
	}
	if cell, ok := b.Names[4].Cell(); !ok || cell.Value != 99.0 {
		t.Fatal("expected cached 99, not the name's computed value")
	}
	if f, ok := s.FormulaAt(0, 0); !ok || f.Text != "'O''Brien'!Sales" || len(f.NameIndexes) != 1 || f.NameIndexes[0] != 1 {
		t.Fatalf("name operand %+v", f)
	}
	n, ok := b.LookupName("SALES", 1)
	if !ok || n.Text != "'O''Brien'!$A$2:$C$4" {
		t.Fatalf("name %+v", n)
	}
	if i, area, ok := n.Area(); !ok || i != 0 || area != (Range{1, 4, 0, 3}) {
		t.Fatal("wrong area")
	}
	local, ok := b.LookupName("sales", 0)
	if !ok || local.Value != 6.0 {
		t.Fatalf("local %+v", local)
	}
	if b.Names[2].Err == nil || b.Names[3].Ranges[0] != n.Ranges[0] {
		t.Fatal("cycle or alias")
	}
}

func TestTokenExpressions(t *testing.T) {
	for _, tc := range []struct {
		data []byte
		want string
	}{
		{[]byte{0x1e, 1, 0, 0x1e, 2, 0, 3, 0x1e, 3, 0, 5}, "(1.0+2.0)*3.0"},
		{[]byte{0x25, 1, 0, 3, 0, 0, 64, 2, 128, 0x19, 16, 0, 0}, "SUM(A$2:$C4)"},
		{[]byte{0x1e, 1, 0, 0x1e, 2, 0, 0x42, 2, 4, 0}, "SUM(1.0,2.0)"},
		{[]byte{0x1e, 2, 0, 0x41, 24, 0}, "ABS(2.0)"},
		{[]byte{0x17, 3, 0, 'a', '"', 'b'}, "\"a\"\"b\""},
	} {
		ctx := formulaContext{encodingInfo: encodingInfo{version: 80}}
		got, err := ctx.decode(tc.data)
		if err != nil || got.text != tc.want {
			t.Errorf("%x got %q want %q (%v)", tc.data, got.text, tc.want, err)
		}
	}
}

func FuzzFormula(f *testing.F) {
	f.Add([]byte{0x18, 0x0a, 0, 0, 12, 128, 0x25, 1, 0, 3, 0, 12, 0, 12, 0})
	f.Add([]byte{0x1a, 0, 0, 0, 0, 0, 0, 0, 0x24, 2, 0, 3, 0x1b, 0, 0, 0})
	f.Add([]byte{0, 0, 0, 4, 1, 0, 0, 0, 0, 0, 0, 0})
	for _, seed := range [][]byte{{0x1e, 1, 0}, {0x44, 0, 0, 0, 0}, {0x3b, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, {0x17, 1, 0, 'x'}} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		arr := formulaContext{extra: data}
		_, _ = arr.arrayConstant()
		for _, v := range []int{21, 30, 40, 50, 80} {
			ctx := formulaContext{encodingInfo: encodingInfo{version: v}, named: true}
			_, _ = ctx.decode(data)
		}
	})
}
