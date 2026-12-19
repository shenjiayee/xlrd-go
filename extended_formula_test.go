package xlrd

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"testing"
)

func TestFormulaReferenceCases(t *testing.T) {
	data, err := os.ReadFile("testdata/formula_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Version      int
		Named, Error bool
		Tokens, Text string
		Value        any
	}
	if err := json.Unmarshal(data, &cases); err != nil || len(cases) == 0 {
		t.Fatal("invalid formula cases", err)
	}
	for _, tc := range cases {
		tokens, err := hex.DecodeString(tc.Tokens)
		if err != nil {
			t.Fatal(err)
		}
		b := Book{BIFFVersion: tc.Version, Sheets: []*Sheet{{Name: "A B"}, {Name: "C D"}}, tabs: []int{0, 1}}
		if tc.Version < 80 {
			var r records
			for _, d := range [][]byte{{0, 1}, {0, 4}} {
				if err := b.nameRecord(0x17, d, &r); err != nil {
					t.Fatal(err)
				}
			}
		}
		c := formulaContext{encodingInfo: b.encoding(), book: &b, named: tc.Named}
		got, err := c.decode(tokens)
		if tc.Error {
			tc.Value = FormulaErrorCode(tc.Value.(float64))
		}
		if err != nil || got.text != tc.Text || got.value != tc.Value {
			t.Errorf("BIFF%d %x: got %q %v (%v), want %q %v", tc.Version, tokens, got.text, got.value, err, tc.Text, tc.Value)
		}
		if len(tokens) > 1 && (tokens[0] == 0x3a || tokens[0] == 0x3b) && tokens[1] == 1 {
			if len(got.areas) != 1 || !got.areas[0].External || got.areas[0].BookIndex != -1 || got.areas[0].LegacyExternSheet != 1 {
				t.Errorf("legacy external reference lost: %+v", got.areas)
			}
		}
	}
}

func TestNameSheetScopeAndClipping(t *testing.T) {
	b, err := OpenWithOptions("testdata/basic.xls", Options{OnDemand: true})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	n := DefinedName{book: b, Ranges: []Reference{{SheetEnd: 1, Range: Range{1, 9, 6, 8}}}}
	if b.SheetLoaded(0) {
		t.Fatal("already loaded")
	}
	s, r, err := n.Area2D(true)
	if err != nil || s != b.Sheets[0] || r != (Range{1, 3, 3, 3}) {
		t.Fatal(r, err)
	}
	if _, r, err := n.Area2D(false); err != nil || r != (Range{1, 9, 6, 8}) {
		t.Fatal(r, err)
	}
	if err := b.UnloadSheet(0); err != nil {
		t.Fatal(err)
	}
	b.Close()
	if _, _, err := n.Area2D(true); !errors.Is(err, ErrReleased) {
		t.Fatal(err)
	}

	// A local name's scope controls lookup, not the target of a 2D reference.
	local := &DefinedName{Name: "Relative", Scope: 1, Tokens: []byte{0x24, 0, 0, 0, 0}}
	b2 := Book{BIFFVersion: 80, Sheets: []*Sheet{{Name: "A"}}, tabs: []int{0}, Names: []*DefinedName{local}}
	b2.resolveNames()
	if len(local.Ranges) != 1 || !local.Ranges[0].SheetRelative {
		t.Fatal(local)
	}
	if _, _, ok := local.Area(); ok {
		t.Fatal("relative sheet treated as absolute")
	}
	if _, _, err := local.Area2D(true); err == nil {
		t.Fatal("relative sheet clipped")
	}
}

func TestLegacyNameX(t *testing.T) {
	b := Book{BIFFVersion: 70, Names: []*DefinedName{{Name: "Total", Scope: -1, Tokens: []byte{0x1e, 7, 0}}}}
	var r records
	if err := b.nameRecord(0x17, []byte{0, 4}, &r); err != nil {
		t.Fatal(err)
	}
	tokens := make([]byte, 25)
	tokens[0], tokens[1], tokens[2], tokens[11] = 0x39, 255, 255, 1
	c := formulaContext{book: &b, encodingInfo: b.encoding(), named: true}
	got, err := c.decode(tokens)
	if err != nil || got.text != "Total" || got.value != 7.0 {
		t.Fatal(got, err)
	}
}

func TestArrayConstant(t *testing.T) {
	tokens := []byte{0x20, 0, 0, 0, 0, 0, 0, 0}
	extra := le.AppendUint64([]byte{1, 1, 0, 1}, math.Float64bits(42))
	extra = append(extra, 2, 1, 0, 1, 0x2d, 0x4e)
	extra = append(extra, 4, 1, 0, 0, 0, 0, 0, 0, 0, 16, 7, 0, 0, 0, 0, 0, 0, 0)
	d := append(formulaRecord(0, 0, 42, tokens...), extra...)
	le.PutUint16(d[2:], uint16(len(d)-4))
	stream := append(record(0x809, 0, 6, 16, 0), d...)
	stream = append(stream, record(10)...)
	s := new(Sheet)
	if err := s.read(stream, nil, nil); err != nil {
		t.Fatal(err)
	}
	f, ok := s.FormulaAt(0, 0)
	if !ok || f.Err != nil || f.Text != "{42,\"中\";TRUE,#DIV/0!}" {
		t.Fatalf("%+v", f)
	}
	for i := range extra {
		c := formulaContext{extra: extra[:i]}
		if _, err := c.arrayConstant(); err == nil {
			t.Fatalf("truncated at %d", i)
		}
	}
}

func TestExternalBookAndAddin(t *testing.T) {
	b := Book{BIFFVersion: 80}
	var r records
	if err := b.nameRecord(0x1ae, []byte{1, 0, 1, 0, 0, 'X', 1, 0, 0, 'S'}, &r); err != nil {
		t.Fatal(err)
	}
	if err := b.nameRecord(0x1ae, []byte{1, 0, 1, 0x3a}, &r); err != nil {
		t.Fatal(err)
	}
	if err := b.nameRecord(0x23, []byte{0, 0, 0, 0, 0, 0, 3, 0, 'F', 'O', 'O'}, &r); err != nil {
		t.Fatal(err)
	}
	if err := b.nameRecord(0x17, []byte{2, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0}, &r); err != nil {
		t.Fatal(err)
	}
	if b.SupportingBooks[0].Location != "X" || b.SupportingBooks[0].Sheets[0] != "S" {
		t.Fatal(b.SupportingBooks)
	}
	ctx := formulaContext{book: &b, encodingInfo: b.encoding()}
	a, err := ctx.decode([]byte{0x3a, 0, 0, 0, 0, 0, 0})
	if err != nil || a.text != "<<external>>!$A$1" || !a.areas[0].External {
		t.Fatal(a, err)
	}
	if _, _, ok := (&DefinedName{Ranges: a.areas}).Area(); ok {
		t.Fatal("external coordinates were treated as local")
	}
	call, err := ctx.decode([]byte{0x39, 1, 0, 1, 0, 0, 0, 0x42, 1, 255, 0})
	if err != nil || call.text != "CALL_ADDIN(\"FOO\")" {
		t.Fatal(call, err)
	}
}

func TestOmittedArgument(t *testing.T) {
	ctx := formulaContext{encodingInfo: encodingInfo{version: 80}, named: true}
	op, err := ctx.decode([]byte{0x1d, 1, 0x16, 0x1e, 5, 0, 0x22, 3, 1, 0})
	if err != nil || op.value != 0.0 || op.text != "IF(TRUE,,5.0)" {
		t.Fatal(op, err)
	}
}
