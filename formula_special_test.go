package xlrd

import (
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestImplicitLabels(t *testing.T) {
	s := &Sheet{encodingInfo: encodingInfo{version: 80}, rows: make(map[uint16][]slot), shared: []string{"O'Brien", "销量"}, formulas: make(map[Position][]byte), formulaExtras: make(map[Position][]byte)}
	s.store(0, 1, 0, Text, 0)
	s.store(0, 2, 0, Text, 1)
	s.store(1, 0, 0, Number, math.Float64bits(42))
	p := Position{1, 0}
	for _, op := range []byte{2, 3, 6, 7, 13, 15} {
		s.formulas[p] = []byte{0x18, op, 0, 0, 1, 192, 0x19, 16, 0, 0}
		want := "SUM('O''Brien')"
		labels := []Position{{0, 1}}
		if op == 13 || op == 15 {
			s.formulaExtras[p] = []byte{2, 0, 0, 0, 0, 0, 1, 0, 0, 0, 2, 0}
			want = "SUM('O''Brien' '销量')"
			labels = append(labels, Position{0, 2})
		}
		f, ok := s.FormulaAt(1, 0)
		if !ok || f.Err != nil || f.Text != want || !slices.Equal(f.Labels, labels) || len(f.References) != 0 {
			t.Fatalf("label %#x: %+v", op, f)
		}
	}
	for _, op := range []byte{1, 16} {
		s.formulas[p] = []byte{0x18, op, 5, 1, 0, 0, 0x1e, 1, 0, 3}
		f, _ := s.FormulaAt(1, 0)
		if f.Err != nil || f.Text != "#REF!+1.0" || !slices.Equal(f.DeletedLabels, []uint16{261}) {
			t.Fatal(f)
		}
	}
	s.formulas[p] = []byte{0x18, 3, 1, 0, 0, 0}
	f, _ := s.FormulaAt(1, 0)
	if f.Err == nil || !slices.Equal(f.Labels, []Position{p}) || s.Cell(1, 0).Value != 42.0 {
		t.Fatal(f)
	}
}

func TestLegacySheetTokens(t *testing.T) {
	for _, version := range []int{20, 21, 30, 40, 45} {
		begin, end := make([]byte, 11), make([]byte, 5)
		if version < 30 {
			begin, end = begin[:8], end[:4]
		}
		begin[0], end[0] = 0x1a, 0x1b
		body := append(begin, 0x24, 2, 0, 3)
		tokens := append(slices.Clone(body), end...)
		tokens = append(tokens, 0x24, 0, 0, 0, 3)
		s := &Sheet{encodingInfo: encodingInfo{version: version}, formulas: map[Position][]byte{{}: tokens}}
		f, _ := s.FormulaAt(0, 0)
		if f.Err != nil || f.Text != "<<external>>!$D$3+$A$1" || len(f.References) != 2 || !f.References[0].External || f.References[1].External {
			t.Fatalf("BIFF%d: %+v", version, f)
		}
		for _, bad := range [][]byte{end, body, append(slices.Clone(begin), end...), append(slices.Clone(begin), tokens...)} {
			s.formulas[Position{}] = bad
			if f, _ := s.FormulaAt(0, 0); f.Err == nil {
				t.Fatalf("accepted %x", bad)
			}
		}
	}
}

func TestNaturalLanguageArea(t *testing.T) {
	// A single label at M1 introduces an explicit M2:M4 reference.
	tokens := []byte{0x18, 0x0a, 0, 0, 12, 128, 0x25, 1, 0, 3, 0, 12, 0, 12, 0}
	s := &Sheet{encodingInfo: encodingInfo{version: 80}, formulas: map[Position][]byte{{}: tokens}}
	f, ok := s.FormulaAt(0, 0)
	if !ok || f.Err != nil || f.Text != "$M$2:$M$4" || !slices.Equal(f.Labels, []Position{{0, 12}}) || len(f.References) != 1 {
		t.Fatalf("%+v", f)
	}
	// Multi-cell labels have separate trailing coordinates, followed by
	// any array constants in the same extra-data stream.
	tokens[1] = 0x0b
	tokens = append(tokens, 0x20, 0, 0, 0, 0, 0, 0, 0, 3)
	extra := []byte{2, 0, 0, 128, 0, 0, 11, 0, 0, 0, 12, 192, 0, 0, 0, 1}
	extra = le.AppendUint64(extra, math.Float64bits(42))
	c := formulaContext{encodingInfo: s.encodingInfo, extra: extra}
	a, err := c.decode(tokens)
	if err != nil || a.text != "$M$2:$M$4+{42}" || !slices.Equal(c.labels, []Position{{0, 11}, {0, 12}}) {
		t.Fatal(a, c.labels, err)
	}
	for i := range extra {
		c := formulaContext{encodingInfo: s.encodingInfo, extra: extra[:i]}
		if _, err := c.decode(tokens); err == nil {
			t.Fatalf("accepted truncated extra at %d", i)
		}
	}
	for _, d := range [][]byte{{0x18, 0x0a, 0, 0, 0, 0}, {0x18, 0x0a, 0, 0, 0, 0, 0x1e, 1, 0}, {0x18, 0x0b, 0, 0, 0, 0}} {
		c := formulaContext{encodingInfo: s.encodingInfo, extra: []byte{255, 255, 255, 255}}
		if _, err := c.decode(d); err == nil {
			t.Fatalf("accepted %x", d)
		}
	}
}

func TestMalformedTableKeepsCache(t *testing.T) {
	for _, tc := range []struct{ anchor, firstCol, inputHigh byte }{{2, 1, 0}, {1, 2, 0}, {1, 1, 1}} {
		data := record(0x809, 0, 6, 16, 0)
		data = append(data, formulaRecord(1, 1, 42, 2, tc.anchor, 0, 1, 0)...)
		data = append(data, record(0x236, 1, 0, 3, 0, tc.firstCol, 3, 0, 0, 5, 0, 6, tc.inputHigh, 0, 0, 0, 0)...)
		data = append(data, formulaRecord(3, 3, 99, 2, 1, 0, 1, 0)...)
		data = append(data, record(10)...)
		s := new(Sheet)
		if err := s.read(data, nil, nil); err != nil {
			t.Fatal(err)
		}
		if f, ok := s.FormulaAt(3, 3); !ok || f.Err == nil || f.Table != nil || s.Cell(3, 3).Value != 99.0 {
			t.Fatalf("malformed table %+v: %+v", tc, f)
		}
	}
}

func TestDataTable(t *testing.T) {
	for _, tc := range []struct {
		flags byte
		want  DataTable
	}{
		{0, DataTable{ColumnInput: Position{5, 6}, RowInput: Position{-1, -1}}},
		{4, DataTable{RowOriented: true, RowInput: Position{5, 6}, ColumnInput: Position{-1, -1}}},
		{12, DataTable{TwoVariable: true, RowInput: Position{5, 6}, ColumnInput: Position{7, 8}}},
		{24, DataTable{TwoVariable: true, RowInput: Position{-1, -1}, ColumnInput: Position{7, 8}}},
	} {
		data := record(0x809, 0, 6, 16, 0)
		token := []byte{2, 1, 0, 1, 0}
		data = append(data, formulaRecord(1, 1, math.Float64frombits(0xffff000000000000), token...)...)
		data = append(data, record(0x236, 1, 0, 3, 0, 1, 3, tc.flags, 0, 5, 0, 6, 0, 7, 0, 8, 0)...)
		data = append(data, record(0x207, 1, 0, 0, 'X')...)
		data = append(data, formulaRecord(3, 3, 99, token...)...)
		data = append(data, formulaRecord(4, 3, 88, token...)...)
		data = append(data, record(10)...)
		s := new(Sheet)
		if err := s.read(data, nil, nil); err != nil {
			t.Fatal(err)
		}
		for _, i := range []int{1, 3} {
			f, ok := s.FormulaAt(i, i)
			if !ok || f.Err != nil || f.Table == nil || *f.Table != tc.want || f.Group != (Range{1, 4, 1, 4}) || f.Shared || f.Array {
				t.Fatalf("flags %d: %+v", tc.flags, f)
			}
			f.Table.RowInput.Row = 99
		}
		if f, _ := s.FormulaAt(4, 3); f.Err == nil || s.Cell(4, 3).Value != 88.0 || s.Cell(3, 3).Value != 99.0 || s.Cell(1, 1).Value != "X" {
			t.Fatal("invalid group or lost cache")
		}
	}
}

func TestExtraFormulaSamples(t *testing.T) {
	root := os.Getenv("XLRD_SAMPLES")
	if root == "" {
		t.Skip("external samples disabled")
	}
	if path := filepath.Join(root, "testArraysAndTables.xls"); exists(path) {
		b, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		s, err := b.SheetByIndex(0)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			area  Range
			table *DataTable
		}{
			{Range{1, 2, 2, 7}, nil}, {Range{3, 9, 1, 2}, nil}, {Range{10, 12, 2, 5}, nil},
			{Range{15, 16, 1, 5}, nil}, {Range{18, 20, 1, 3}, nil},
			{Range{26, 28, 2, 5}, &DataTable{RowOriented: true, RowInput: Position{25, 1}, ColumnInput: Position{-1, -1}}},
			{Range{32, 35, 2, 5}, &DataTable{RowInput: Position{-1, -1}, ColumnInput: Position{31, 1}}},
			{Range{40, 46, 2, 6}, &DataTable{TwoVariable: true, RowInput: Position{37, 1}, ColumnInput: Position{38, 1}}},
		} {
			for row := tc.area.RowStart; row < tc.area.RowEnd; row++ {
				for col := tc.area.ColStart; col < tc.area.ColEnd; col++ {
					f, ok := s.FormulaAt(row, col)
					if !ok || f.Err != nil || f.Group != tc.area || f.Array != (tc.table == nil) || (tc.table == nil && f.Text == "") || (tc.table != nil && (f.Table == nil || *f.Table != *tc.table)) {
						t.Fatalf("%s: %+v table %+v", CellName(row, col, false), f, f.Table)
					}
				}
			}
		}
	}
	for _, tc := range []struct {
		file            string
		sheet, row, col int
		tokens, text    string
	}{
		{"namesdemo.xls", 2, 5, 0, "491500180a00000c8025010003000c000c0023170000000f", "$M$2:$M$4 Profit"},
		{"invalid_formula.xls", 0, 0, 0, "0100000000", "管累计"},
	} {
		path := filepath.Join(root, tc.file)
		if !exists(path) {
			continue
		}
		b, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		s, err := b.SheetByIndex(tc.sheet)
		if err != nil {
			t.Fatal(err)
		}
		f, ok := s.FormulaAt(tc.row, tc.col)
		if !ok || hex.EncodeToString(f.Tokens) != tc.tokens || f.Err != nil || f.Text != tc.text {
			t.Fatalf("%s: %+v", tc.file, f)
		}
		if tc.file == "invalid_formula.xls" && (!f.Array || !slices.Equal(f.NameIndexes, []int{120})) {
			t.Fatalf("array name reference: %+v", f)
		}
	}
	if path := filepath.Join(root, "profiles.xls"); exists(path) {
		b, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		s, err := b.SheetByIndex(4)
		if err != nil {
			t.Fatal(err)
		}
		for row := 1; row <= 14; row++ {
			f, ok := s.FormulaAt(row, 2)
			want := fmt.Sprintf("AXISDATUMLEVELS!B%d:B%d", row+1, row+14)
			if !ok || f.Err != nil || f.Text != want || len(f.References) != 1 || f.References[0].Range != (Range{row, row + 14, 1, 2}) {
				t.Fatalf("profiles row %d: %+v", row, f)
			}
		}
	}
}
