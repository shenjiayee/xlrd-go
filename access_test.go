package xlrd

import (
	"bytes"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestSlices(t *testing.T) {
	b, err := Open("testdata/basic.xls")
	if err != nil {
		t.Fatal(err)
	}
	s := b.Sheets[0]
	if !reflect.DeepEqual(s.RowValues(0, 0, 99), []any{"你好", 42.5, 1}) || !reflect.DeepEqual(s.ColValues(1, -2, 3), []any{"", "尾行"}) {
		t.Fatal("values")
	}
	if !reflect.DeepEqual(s.RowTypes(-1, -2, 3), []int{Text, Empty}) || !reflect.DeepEqual(s.ColTypes(-2, 0, -1), []int{Number, Empty}) {
		t.Fatal("types")
	}
	if _, ok := s.CellAt(0, 4); ok {
		t.Error("bad column accepted")
	}
	if c, ok := s.CellAt(-1, -2); !ok || c.Value != "尾行" {
		t.Fatal("negative indexes")
	}
	n := 0
	for i, row := range s.Rows() {
		if !reflect.DeepEqual(row, s.Row(i)) {
			t.Fatal("row mismatch")
		}
		n++
	}
	if n != 3 {
		t.Fatal(n)
	}
	if ColName(26) != "AA" || CellName(65535, 255, true) != "$IV$65536" || CellName(0, 0, false) != "A1" {
		t.Error("addresses")
	}
	if text, ok := ErrorText(7); !ok || text != "#DIV/0!" {
		t.Error(text)
	}
}

func TestRecordDiagnostics(t *testing.T) {
	var out bytes.Buffer
	if err := HexDump(&out, []byte("abc\x00e\x01")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "61 62 63 00 65 01") || !strings.Contains(out.String(), "abc~e?") {
		t.Fatal(out.String())
	}
	data, err := os.ReadFile("testdata/basic.xls")
	if err != nil {
		t.Fatal(err)
	}
	counts, err := CountRecords(data)
	if err != nil || counts["BOF"] != 3 || counts["EOF"] != 3 || counts["BOUNDSHEET"] != 2 {
		t.Fatal(counts, err)
	}
	out.Reset()
	if err = Dump(&out, data); err != nil || !strings.Contains(out.String(), "LABELSST") {
		t.Error(err)
	}
	if _, err = CountRecords([]byte{9, 8, 4, 0}); err == nil {
		t.Error("accepted short record")
	}
}
