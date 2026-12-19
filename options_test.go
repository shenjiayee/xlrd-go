package xlrd

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRaggedMergedTail(t *testing.T) {
	s := &Sheet{book: &Book{options: Options{FormattingInfo: true, RaggedRows: true}}}
	data := record(0x809, 0, 6, 16, 0)
	data = append(data, record(0xe5, 1, 0, 0, 0, 3, 0, 0, 0, 2, 0)...)
	data = append(data, record(10)...)
	if err := s.read(data, nil, nil); err != nil {
		t.Fatal(err)
	}
	if s.NCols != 3 || s.NRows != 4 || s.RowLen(2) != 0 || !reflect.DeepEqual(s.Row(3), []Cell{{Empty, ""}}) {
		t.Fatal(s.NRows, s.NCols, s.Row(2), s.Row(3))
	}
}

func TestSplitSharedStringRuns(t *testing.T) {
	data := []byte{1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 8, 1, 0, 'A', 0}
	rich := make(map[uint32][]RichTextRun)
	values, err := parseStrings(data, [][]byte{{0, 7, 0}}, rich)
	if err != nil || !reflect.DeepEqual(values, []string{"A"}) || !reflect.DeepEqual(rich[0], []RichTextRun{{0, 7}}) {
		t.Fatal(values, rich, err)
	}
}

func TestLazySheets(t *testing.T) {
	data, err := os.ReadFile("testdata/basic.xls")
	if err != nil {
		t.Fatal(err)
	}
	b, err := OpenBytesWithOptions(data, Options{OnDemand: true, RaggedRows: true})
	if err != nil {
		t.Fatal(err)
	}
	clear(data)
	if !reflect.DeepEqual(b.SheetNames(), []string{"数据", "Empty"}) || b.SheetLoaded(0) {
		t.Fatal("unexpected initial state")
	}
	if _, err := b.SheetByIndex(-1); !errors.Is(err, ErrSheetIndex) {
		t.Fatal(err)
	}
	s, ok := b.SheetByName("数据")
	if !ok || !b.SheetLoaded(0) || b.SheetLoaded(1) || s.RowLen(1) != 0 || len(s.Row(2)) != 2 {
		t.Fatal("lazy load or ragged rows")
	}
	if err := b.UnloadSheet(0); err != nil || b.SheetLoaded(0) {
		t.Fatal("unload", err)
	}
	again, err := b.SheetByIndex(0)
	if err != nil || again == s || again.Cell(0, 0).Value != "你好" {
		t.Fatal("reload", err)
	}
	b.Close()
	b.Close()
	if _, err = b.SheetByIndex(1); !errors.Is(err, ErrReleased) {
		t.Fatal(err)
	}
	if s, err = b.SheetByIndex(0); err != nil || s != again {
		t.Fatal("lost loaded sheet")
	}
}

func TestDeferredError(t *testing.T) {
	data, err := os.ReadFile("testdata/basic.xls")
	if err != nil {
		t.Fatal(err)
	}
	stream, err := workbookStream(data)
	if err != nil {
		t.Fatal(err)
	}
	r := records(stream)
	for {
		id, d, err := r.next()
		if err != nil {
			t.Fatal(err)
		}
		if id == 0x85 {
			stream[le.Uint32(d)] = 0
			break
		}
	}
	b, err := OpenBytesWithOptions(stream, Options{OnDemand: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.SheetByIndex(0); err == nil || b.SheetLoaded(0) {
		t.Fatal("expected deferred BOF error")
	}
	if _, err = b.SheetByIndex(1); err != nil {
		t.Fatal(err)
	}
}

func TestFormattingInfo(t *testing.T) {
	b, err := OpenWithOptions("testdata/dates.xls", Options{FormattingInfo: true})
	if err != nil {
		t.Fatal(err)
	}
	s := b.Sheets[0]
	if s.NCols != 3 || s.NRows != 2 || s.Cell(1, 2) != (Cell{Blank, ""}) {
		t.Fatalf("merge %dx%d %+v", s.NRows, s.NCols, s.Cell(1, 2))
	}
	if err = b.UnloadSheet(0); !errors.Is(err, ErrNotOnDemand) {
		t.Fatal(err)
	}
}

func TestLayout(t *testing.T) {
	b, err := Open("testdata/layout.xls")
	if err != nil {
		t.Fatal(err)
	}
	s := b.Sheets[0]
	if !reflect.DeepEqual(s.RichText(0, 0), []RichTextRun{{2, 8}, {5, 7}}) || !b.Fonts[8].Bold || s.Cell(0, 0).Value != "金额123元" {
		t.Fatal("rich text")
	}
	if s.View.ShowGridLines || s.View.NormalZoom != 100 || s.View.PreviewZoom != 60 {
		t.Fatalf("%+v", s.View)
	}
	if !reflect.DeepEqual(s.HorizontalPageBreaks, []PageBreak{{5, 1, 8}}) || !reflect.DeepEqual(s.VerticalPageBreaks, []PageBreak{{4, 2, 15}}) {
		t.Fatal("page breaks")
	}
	if b.NamedStyles["Normal"] != (NamedStyle{true, 0}) {
		t.Fatal("missing Normal")
	}
}

func TestRString(t *testing.T) {
	for _, version := range []int{50, 80} {
		s := &Sheet{encodingInfo: encodingInfo{version: version}}
		d := []byte{2, 0, 'a', 'b', 1, 1, 3}
		if version == 80 {
			d = []byte{2, 0, 0, 'a', 'b', 1, 0, 1, 0, 3, 0}
		}
		var r records
		text, err := s.inlineLabel(&r, d, true, Position{})
		if err != nil || text != "ab" || !reflect.DeepEqual(s.rich[Position{}], []RichTextRun{{1, 3}}) {
			t.Fatal(version, err)
		}
	}
}

func TestStyleInheritance(t *testing.T) {
	s := &Sheet{styles: []XF{{IsStyle: true, FontIndex: 7, FormatID: 14, Locked: true}, {Used: 1, FormatID: 2}}, rows: make(map[uint16][]slot)}
	s.blank(0, 0, 1)
	x, ok := s.EffectiveStyleAt(0, 0)
	if !ok || x.FormatID != 2 || x.FontIndex != 7 || !x.Locked || s.styles[1].Locked {
		t.Fatal(x)
	}
}

func TestInspectFormat(t *testing.T) {
	if kind, err := InspectFile("testdata/basic.xls"); kind != "xls" || err != nil {
		t.Fatal(kind, err)
	}
	if kind, err := InspectFormat([]byte("unknown")); kind != "" || err != nil {
		t.Fatal(kind, err)
	}
	for path, want := range map[string]string{"XL\\Workbook.XML": "xlsx", "xl/workbook.bin": "xlsb", "content.xml": "ods", "a": "zip"} {
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		if _, err := w.Create(path); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if kind, err := InspectFormat(buf.Bytes()); kind != want || err != nil {
			t.Fatal(kind, err)
		}
		if _, err := OpenBytes(buf.Bytes()); !errors.Is(err, ErrUnsupportedFormat) {
			t.Fatal(err)
		}
	}
}

func TestUpstreamOptions(t *testing.T) {
	root := os.Getenv("XLRD_SAMPLES")
	if root == "" {
		t.Skip("external samples disabled")
	}
	if path := filepath.Join(root, "ragged.xls"); exists(path) {
		b, err := OpenWithOptions(path, Options{RaggedRows: true})
		if err != nil {
			t.Fatal(err)
		}
		for i, n := range []int{3, 2, 1, 4, 4} {
			if b.Sheets[0].RowLen(i) != n {
				t.Fatal(i)
			}
		}
	}
	if path := filepath.Join(root, "corrupted_error.xls"); exists(path) {
		if _, err := Open(path); err == nil {
			t.Fatal("accepted overlap by default")
		}
		b, err := OpenWithOptions(path, Options{IgnoreWorkbookCorruption: true})
		if err != nil {
			t.Fatal(err)
		}
		if len(b.Sheets) != 9 || b.Sheets[0].NRows != 17 {
			t.Fatal("unexpected recovered sheets")
		}
	}
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }
