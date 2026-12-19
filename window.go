package xlrd

import "io"

// PageBreak 的 Start 和 End 是分页线覆盖的首尾坐标，均包含在内（与 xlrd 一致）。
type PageBreak struct{ Position, Start, End int }

type Window struct {
	ShowFormulas, ShowGridLines, ShowHeaders, ShowZeroValues     bool
	AutomaticGridColor, RightToLeft, ShowOutline, RemoveSplits   bool
	Selected, Visible, PageBreakPreview                          bool
	FirstRow, FirstCol, GridColor                                int
	CachedNormalZoom, CachedPreviewZoom, NormalZoom, PreviewZoom int
	scale                                                        int
}

func windowOptions(f int) Window {
	return Window{ShowFormulas: f&1 != 0, ShowGridLines: f&2 != 0, ShowHeaders: f&4 != 0,
		ShowZeroValues: f&16 != 0, AutomaticGridColor: f&32 != 0, RightToLeft: f&64 != 0, ShowOutline: f&128 != 0,
		RemoveSplits: f&256 != 0, Selected: f&512 != 0, Visible: f&1024 != 0, PageBreakPreview: f&2048 != 0, GridColor: 64}
}

func (w *Window) finish() {
	current := w.scale
	if current < 10 || current > 400 {
		current = 100
	}
	if w.PageBreakPreview {
		w.PreviewZoom = current
		w.NormalZoom = w.CachedNormalZoom
		if w.NormalZoom < 10 || w.NormalZoom > 400 {
			w.NormalZoom = current
		}
	} else {
		w.NormalZoom = current
		w.PreviewZoom = w.CachedPreviewZoom
		if w.PreviewZoom == 0 {
			w.PreviewZoom = 60
		} else if w.PreviewZoom < 10 || w.PreviewZoom > 400 {
			w.PreviewZoom = current
		}
	}
}

func (s *Sheet) pageBreaks(horizontal bool, b []byte) error {
	size := 2
	if s.version >= 80 {
		size = 6
	}
	if len(b) < 2 || len(b) != 2+size*int(le.Uint16(b)) {
		return io.ErrUnexpectedEOF
	}
	dest := &s.VerticalPageBreaks
	limit := 65535
	if horizontal {
		dest = &s.HorizontalPageBreaks
		limit = 255
	}
	for data := b[2:]; len(data) > 0; data = data[size:] {
		p := PageBreak{Position: int(le.Uint16(data)), End: limit}
		if size == 6 {
			p.Start = int(le.Uint16(data[2:]))
			p.End = int(le.Uint16(data[4:]))
		}
		*dest = append(*dest, p)
	}
	return nil
}

func (s *Sheet) window(b []byte, flags int) {
	w := windowOptions(flags)
	w.scale = s.View.scale
	s.Pane.Frozen = flags&8 != 0
	if len(b) >= 6 {
		w.FirstRow = int(le.Uint16(b[2:]))
		w.FirstCol = int(le.Uint16(b[4:]))
	}
	if s.version >= 80 && len(b) >= 14 {
		w.GridColor = int(le.Uint16(b[6:]))
		w.CachedPreviewZoom = int(le.Uint16(b[10:]))
		w.CachedNormalZoom = int(le.Uint16(b[12:]))
	} else if len(b) >= 9 && s.book != nil {
		w.GridColor = s.book.NearestColor(uint32(b[6])<<16 | uint32(b[7])<<8 | uint32(b[8]))
	}
	s.View = w
}
