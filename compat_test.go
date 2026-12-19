package xlrd

import (
	"encoding/hex"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

// Set XLRD_SAMPLES to a folder of workbooks to compare with Python xlrd.
// Normal go test runs without Python or any external files.
func TestCompatibility(t *testing.T) {
	dir := os.Getenv("XLRD_SAMPLES")
	if dir == "" {
		t.Skip("set XLRD_SAMPLES for external fixtures")
	}
	paths, err := filepath.Glob(filepath.Join(dir, "*.xls"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no XLS samples in %s: %v", dir, err)
	}
	python := os.Getenv("XLRD_PYTHON")
	if python == "" {
		python = filepath.Join(".venv", "Scripts", "python.exe")
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			args := []string{"scripts/compare.py", path}
			recoverOverlap := filepath.Base(path) == "corrupted_error.xls"
			if recoverOverlap {
				args = append(args, "--recover")
			}
			out, err := exec.Command(python, args...).CombinedOutput()
			if err != nil {
				t.Fatalf("reference: %v %s", err, out)
			}
			var ref struct {
				Failure   string
				UserName  string
				Countries [2]uint16
				Styles    map[string]NamedStyle
				Names     []struct {
					Name, Text, Tokens string
					Scope              int
					Hidden, Builtin    bool
					Value              any
					Ranges             []Reference
					ErrorCode          *FormulaErrorCode
					Clipped            *Range
				}
				Fonts         []Font
				XFs           []XF
				Palette       map[uint16]uint32
				Mode, Version int
				Sheets        []struct {
					Name                 string
					RowInfo              map[int]RowInfo
					ColInfo              map[int]ColInfo
					Pane                 Pane
					View                 Window
					Horizontal, Vertical []PageBreak
					Rich                 []struct {
						Row, Col int
						Runs     []RichTextRun
					}
					Notes []struct {
						Note
						Runs []RichTextRun
					}
					Links                  []Hyperlink
					Rows, Cols             int
					StyledRows, StyledCols int
					StyledTypes            [][]int
					Ragged                 []int
					StyledRagged           []int
					Formulas               []struct {
						Row, Col     int
						Text, Tokens string
					}
					Cells []struct {
						R, C, T, XF int
						V           any
					}
				}
			}
			if err := json.Unmarshal(out, &ref); err != nil {
				t.Fatalf("%v %.200s", err, out)
			}
			open := func(opts Options) (*Book, error) {
				opts.IgnoreWorkbookCorruption = recoverOverlap
				return OpenWithOptions(path, opts)
			}
			b, err := open(Options{})
			if ref.Failure != "" {
				if recoverOverlap {
					t.Fatalf("xlrd recovery failed: %s", ref.Failure)
				}
				if err == nil {
					t.Fatalf("accepted file rejected by xlrd: %s", ref.Failure)
				}
				t.Logf("both readers rejected file: %v", err)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if b.UserName != ref.UserName {
				t.Error("WRITEACCESS mismatch")
			}
			if b.Countries != ref.Countries || !maps.Equal(b.NamedStyles, ref.Styles) {
				t.Errorf("countries or styles mismatch %d/%d", len(b.NamedStyles), len(ref.Styles))
			}
			if len(b.Names) != len(ref.Names) {
				t.Fatalf("got %d names, want %d", len(b.Names), len(ref.Names))
			}
			for i, w := range ref.Names {
				n := b.Names[i]
				if n.Name != w.Name || n.Scope != w.Scope || n.Hidden != w.Hidden || n.Builtin != w.Builtin || hex.EncodeToString(n.Tokens) != w.Tokens {
					t.Fatalf("NAME %d metadata mismatch", i)
				}
				if w.ErrorCode != nil {
					w.Value = *w.ErrorCode
				}
				if w.Clipped != nil {
					s, r, err := n.Area2D(true)
					if err != nil || s != b.Sheets[w.Ranges[0].SheetStart] || r != *w.Clipped {
						t.Fatalf("%s clipped area got %+v (%v), want %+v", n.Name, r, err, *w.Clipped)
					}
				}
				if w.Text != "" && (n.Err != nil || n.Text != w.Text || n.Value != w.Value || !slices.EqualFunc(n.Ranges, w.Ranges, sameNameRange)) {
					t.Fatalf("%s got %q %v %+v (%v), want %q %v %+v", n.Name, n.Text, n.Value, n.Ranges, n.Err, w.Text, w.Value, w.Ranges)
				}
			}
			if !slices.Equal(b.Fonts, ref.Fonts) {
				t.Errorf("fonts mismatch: %d vs %d", len(b.Fonts), len(ref.Fonts))
			}
			if !slices.Equal(b.XFs, ref.XFs) {
				for i := range min(len(b.XFs), len(ref.XFs)) {
					if b.XFs[i] != ref.XFs[i] {
						t.Logf("XF %d got %+v want %+v", i, b.XFs[i], ref.XFs[i])
						break
					}
				}
				t.Errorf("XF mismatch: %d vs %d", len(b.XFs), len(ref.XFs))
			}
			for i, v := range ref.Palette {
				if b.Palette[i] != v {
					t.Fatalf("palette %d", i)
				}
			}
			if b.BIFFVersion != ref.Version || b.DateMode != ref.Mode || len(b.Sheets) != len(ref.Sheets) {
				t.Fatalf("mode %d sheets %d", b.DateMode, len(b.Sheets))
			}
			styled, err := open(Options{OnDemand: true, FormattingInfo: true})
			if err != nil {
				t.Fatal(err)
			}
			defer styled.Close()
			ragged, err := open(Options{RaggedRows: true})
			if err != nil {
				t.Fatal(err)
			}
			both, err := open(Options{RaggedRows: true, FormattingInfo: true})
			if err != nil {
				t.Fatal(err)
			}
			for i, w := range ref.Sheets {
				for row, length := range w.StyledRagged {
					if got := both.Sheets[i].RowLen(row); got != length {
						t.Fatalf("formatted ragged %s row %d: got %d want %d", w.Name, row, got, length)
					}
				}
				formatted, err := styled.SheetByIndex(i)
				if err != nil {
					t.Fatal(err)
				}
				if formatted.NRows != w.StyledRows || formatted.NCols != w.StyledCols {
					t.Fatalf("formatted %s got %dx%d want %dx%d", w.Name, formatted.NRows, formatted.NCols, w.StyledRows, w.StyledCols)
				}
				for row, types := range w.StyledTypes {
					if !slices.Equal(formatted.RowTypes(row, 0, formatted.NCols), types) {
						t.Fatalf("formatted types differ at %s row %d", w.Name, row)
					}
				}
				for row, length := range w.Ragged {
					if got := ragged.Sheets[i].RowLen(row); got != length {
						t.Fatalf("ragged %s row %d: got %d want %d", w.Name, row, got, length)
					}
				}
				s := b.Sheets[i]
				view := s.View
				view.scale = 0
				if view != w.View {
					t.Fatalf("view %+v vs %+v", view, w.View)
				}
				if !slices.Equal(s.HorizontalPageBreaks, w.Horizontal) || !slices.Equal(s.VerticalPageBreaks, w.Vertical) {
					t.Error("page breaks differ")
				}
				for _, entry := range w.Rich {
					if !slices.Equal(s.RichText(entry.Row, entry.Col), entry.Runs) {
						t.Fatalf("rich text differs %d,%d", entry.Row, entry.Col)
					}
				}
				for _, expected := range w.Formulas {
					f, ok := s.FormulaAt(expected.Row, expected.Col)
					if !ok || hex.EncodeToString(f.Tokens) != expected.Tokens {
						t.Fatalf("formula tokens differ at %s (%d,%d)", s.Name, expected.Row, expected.Col)
					}
					if expected.Text != "" && f.Text != expected.Text {
						t.Fatalf("formula at %s (%d,%d): got %q (%v), want %q", s.Name, expected.Row, expected.Col, f.Text, f.Err, expected.Text)
					}
				}
				if !maps.Equal(s.RowInfo, w.RowInfo) || !maps.Equal(s.ColInfo, w.ColInfo) {
					t.Errorf("%s row/column info mismatch", s.Name)
				}
				if s.Pane != w.Pane || !slices.Equal(s.Hyperlinks, w.Links) || len(s.Notes) != len(w.Notes) {
					t.Errorf("%s metadata mismatch: pane %+v vs %+v, links %d/%d notes %d/%d", s.Name, s.Pane, w.Pane, len(s.Hyperlinks), len(w.Links), len(s.Notes), len(w.Notes))
				}
				for _, n := range w.Notes {
					if got, ok := s.NoteAt(n.Row, n.Col); !ok || got != n.Note {
						t.Errorf("%s note mismatch (%d,%d)", s.Name, n.Row, n.Col)
					}
					if got := s.NoteRichText(n.Row, n.Col); !slices.Equal(got, n.Runs) {
						t.Errorf("%s note runs (%d,%d) got %v want %v", s.Name, n.Row, n.Col, got, n.Runs)
					}
				}
				if s.Name != w.Name || s.NRows != w.Rows || s.NCols != w.Cols {
					t.Fatalf("got %q %dx%d, want %q %dx%d", s.Name, s.NRows, s.NCols, w.Name, w.Rows, w.Cols)
				}
				for _, c := range w.Cells {
					if xf := s.XFIndex(c.R, c.C); xf != c.XF {
						t.Fatalf("%s (%d,%d) XF %d vs %d", s.Name, c.R, c.C, xf, c.XF)
					}
					got := s.Cell(c.R, c.C)
					if c.T == Boolean || c.T == Error {
						c.V = int(c.V.(float64))
					}
					if got != (Cell{c.T, c.V}) {
						t.Fatalf("%s (%d,%d) got %#v want %d %#v", s.Name, c.R, c.C, got, c.T, c.V)
					}
				}
			}
		})
	}
}

// xlrd exposes only the external-sheet sentinel. Go also preserves the link
// index and (in BIFF8) the original external sheet span.
func sameNameRange(got, want Reference) bool {
	if got.External {
		got.SheetStart, got.SheetEnd = -4, -3
		got.BookIndex, got.LegacyExternSheet = 0, 0
	}
	return got == want
}

func BenchmarkDenseSheet(b *testing.B) {
	// 10,000 rows of ten adjacent RK numbers.
	data := records{9, 8, 4, 0, 0, 6, 0x10, 0}
	for i := range 10000 {
		data = append(data, 0xbd, 0, 66, 0, byte(i), byte(i>>8), 0, 0)
		for j := range 10 {
			data = append(data, 0, 0, byte(j*4+2), 0, 0, 0)
		}
		data = append(data, 9, 0)
	}
	data = append(data, 10, 0, 0, 0)
	b.ReportAllocs()
	for b.Loop() {
		s := &Sheet{}
		if err := s.read(data, nil, nil); err != nil {
			b.Fatal(err)
		}
		if s.NRows != 10000 || s.NCols != 10 {
			b.Fatal("bad dimensions")
		}
	}
}
