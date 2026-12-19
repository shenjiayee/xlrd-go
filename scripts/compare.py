"""Emit an xlrd reference for one external fixture without touching the file."""
import io
import json
import struct
import sys

import xlrd
from xlrd.formula import decompile_formula, FMLA_TYPE_CELL, FormulaError


def formula_records(book, index):
    """Inspect BIFF5+ cell tokens while xlrd still owns the workbook buffer."""
    if book.biff_version < 50 or book.mem is None:
        return []
    pos = book._sh_abs_posn[index]
    formulas = []
    depth = 0
    while pos + 4 <= len(book.mem):
        code, size = struct.unpack_from("<HH", book.mem, pos)
        data = book.mem[pos+4:pos+4+size]
        pos += 4 + size
        if code == 0x809:
            depth += 1
        if code == 10:
            depth -= 1
            if depth == 0:
                break
        if code != 6 or depth != 1 or len(data) < 22:
            continue
        row, col = struct.unpack_from("<HH", data)
        count, = struct.unpack_from("<H", data, 20)
        tokens = data[22:22+count]
        text = None
        if tokens and tokens[0] != 1:
            try:
                text = decompile_formula(book, tokens, count, FMLA_TYPE_CELL, row, col)
            except (FormulaError, IndexError, AssertionError, TypeError, ValueError, struct.error):
                # xlrd cannot decompile every token. Still compare the raw bytes.
                pass
        formulas.append(dict(Row=row, Col=col, Tokens=tokens.hex(), Text=text))
    return formulas


def font(f):
    if f.font_index == 4:
        return dict(Name=f.name)
    return dict(Name=f.name, Height=f.height, Color=f.colour_index, Weight=f.weight,
                Escapement=f.escapement, Underline=f.underline_type, Family=f.family,
                Charset=f.character_set, Bold=bool(f.bold), Italic=bool(f.italic),
                Underlined=bool(f.underlined), Strikeout=bool(f.struck_out),
                Outline=bool(f.outline), Shadow=bool(f.shadow))


def style(x):
    a, b, p, fill = x.alignment, x.border, x.protection, x.background
    border = dict(DiagonalUp=bool(b.diag_up), DiagonalDown=bool(b.diag_down))
    for side in ("left", "right", "top", "bottom", "diag"):
        key = "Diagonal" if side == "diag" else side.title()
        border[key] = dict(Style=getattr(b, side + "_line_style"),
                           Color=getattr(b, side + "_colour_index"))
    flags = ("format", "font", "alignment", "border", "background", "protection")
    return dict(FontIndex=x.font_index, FormatID=x.format_key, Parent=x.parent_style_index,
                Locked=bool(p.cell_locked), FormulaHidden=bool(p.formula_hidden),
                IsStyle=bool(x.is_style), LotusPrefix=bool(x.lotus_123_prefix),
                Used=sum(getattr(x, "_" + k + "_flag") << i for i, k in enumerate(flags)),
                Alignment=dict(Horizontal=a.hor_align, Vertical=a.vert_align,
                               Rotation=a.rotation, Indent=a.indent_level,
                               Direction=a.text_direction, Wrapped=bool(a.text_wrapped),
                               ShrinkToFit=bool(a.shrink_to_fit)), Border=border,
                Fill=dict(Pattern=fill.fill_pattern, Foreground=fill.pattern_colour_index,
                          Background=fill.background_colour_index))


def link(h):
    url = h.url_or_path
    if isinstance(url, bytes):
        url = url.decode("utf-8", "replace")
    return dict(RowStart=h.frowx, RowEnd=h.lrowx + 1, ColStart=h.fcolx, ColEnd=h.lcolx + 1,
                Type=h.type, URLOrPath=url, Description=h.desc, TextMark=h.textmark,
                Target=h.target, QuickTip=h.quicktip)


def sheet(s, styled):
    rows = {i: dict(Height=r.height, DefaultHeight=bool(r.has_default_height),
                    OutlineLevel=r.outline_level, Hidden=bool(r.hidden),
                    Collapsed=bool(r.outline_group_starts_ends),
                    CustomHeight=bool(r.height_mismatch), XFIndex=r.xf_index,
                    SpaceAbove=bool(r.additional_space_above),
                    SpaceBelow=bool(r.additional_space_below))
            for i, r in styled.rowinfo_map.items()}
    cols = {i: dict(Width=c.width, Hidden=bool(c.hidden), XFIndex=c.xf_index,
                    OutlineLevel=c.outline_level, Collapsed=bool(c.collapsed))
            for i, c in styled.colinfo_map.items()}
    pane = dict(Present=bool(s.has_pane_record), Frozen=bool(s.panes_are_frozen))
    if s.has_pane_record:
        pane.update(X=s.vert_split_pos, Y=s.horz_split_pos, FirstRow=s.horz_split_first_visible,
                    FirstCol=s.vert_split_first_visible, Active=s.split_active_pane)
    notes = [dict(Row=n.rowx, Col=n.colx, Text=n.text, Author=n.author, Visible=bool(n.show),
                  RowHidden=bool(n.row_hidden), ColHidden=bool(n.col_hidden),
                  Runs=[dict(Offset=p, FontIndex=f) for p, f in n.rich_text_runlist])
             for n in s.cell_note_map.values()]
    def breaks(entries):
        return [dict(Position=p, Start=a, End=b) for p, a, b in entries]

    view = dict(ShowFormulas=bool(s.show_formulas), ShowGridLines=bool(s.show_grid_lines),
                ShowHeaders=bool(s.show_sheet_headers), ShowZeroValues=bool(s.show_zero_values),
                AutomaticGridColor=bool(s.automatic_grid_line_colour),
                RightToLeft=bool(s.columns_from_right_to_left), ShowOutline=bool(s.show_outline_symbols),
                RemoveSplits=bool(s.remove_splits_if_pane_freeze_is_removed),
                Selected=bool(s.sheet_selected), Visible=bool(s.sheet_visible),
                PageBreakPreview=bool(s.show_in_page_break_preview),
                FirstRow=s.first_visible_rowx, FirstCol=s.first_visible_colx,
                GridColor=styled.gridline_colour_index, CachedNormalZoom=s.cached_normal_view_mag_factor,
                CachedPreviewZoom=s.cached_page_break_preview_mag_factor,
                NormalZoom=s.cooked_normal_view_mag_factor, PreviewZoom=s.cooked_page_break_preview_mag_factor)
    return dict(Name=s.name, Rows=s.nrows, Cols=s.ncols, RowInfo=rows, ColInfo=cols, View=view,
                StyledRows=styled.nrows, StyledCols=styled.ncols,
                StyledTypes=[list(styled.row_types(i)) for i in range(styled.nrows)],
                Horizontal=breaks(styled.horizontal_page_breaks),
                Vertical=breaks(styled.vertical_page_breaks),
                Rich=[dict(Row=i, Col=j, Runs=[dict(Offset=p, FontIndex=f) for p, f in runs])
                      for (i, j), runs in styled.rich_text_runlist_map.items()],
                Pane=pane, Notes=notes, Links=[link(h) for h in s.hyperlink_list],
                Cells=[dict(R=i, C=j, T=c.ctype, V=c.value, XF=styled.cell_xf_index(i, j))
                       for i in range(s.nrows) for j, c in enumerate(s.row(i))])


def defined_name(n):
    result = dict(Name=n.name, Scope=n.scope, Hidden=bool(n.hidden),
                  Builtin=bool(n.builtin), Tokens=n.raw_formula[:n.basic_formula_len].hex())
    value = n.result
    if value is None:
        return result
    if value.kind in (-1, -2) and value.value:
        result["Ranges"] = [
            dict(SheetStart=r.shtxlo, SheetEnd=r.shtxhi, External=r.shtxlo == -4,
                 SheetRelative=bool(r.relflags[0]),
                 RowStart=r.rowxlo, RowEnd=r.rowxhi, ColStart=r.colxlo, ColEnd=r.colxhi,
                 Relative=list(map(bool, r.relflags[2:]))) for r in value.value]
        if (value.kind == -1 and len(value.value) == 1 and
                0 <= value.value[0].shtxlo == value.value[0].shtxhi - 1):
            _, r1, r2, c1, c2 = n.area2d(clipped=True)
            result["Clipped"] = dict(RowStart=r1, RowEnd=r2, ColStart=c1, ColEnd=c2)
    elif value.kind == 4 and value.value is not None:
        result["ErrorCode"] = value.value
    elif value.kind in (1, 2, 3) and value.value is not None:
        result["Value"] = bool(value.value) if value.kind == 3 else value.value
    else:
        return result
    result["Text"] = value.text
    return result


def snapshot(path, recover=False):
    def open_book(**options):
        return xlrd.open_workbook(path, logfile=io.StringIO(),
                                  ignore_workbook_corruption=recover, **options)

    try:
        book = open_book(on_demand=True)
    except (xlrd.XLRDError, xlrd.compdoc.CompDocError) as exc:
        return dict(Failure=str(exc))
    with (book, open_book(formatting_info=True) as styled,
          open_book(ragged_rows=True) as ragged,
          open_book(ragged_rows=True, formatting_info=True) as both):
        return dict(Mode=book.datemode, Version=book.biff_version,
                    UserName=book.user_name, Countries=book.countries,
                    Styles={key: dict(Builtin=bool(val[0]), XFIndex=val[1])
                            for key, val in styled.style_name_map.items()},
                    Names=[defined_name(n) for n in book.name_obj_list],
                    Fonts=[font(f) for f in styled.font_list],
                    XFs=[style(x) for x in styled.xf_list],
                    Palette={i: r << 16 | g << 8 | b for i, (r, g, b)
                             in enumerate(styled.palette_record, 8)},
                    Sheets=[dict(sheet(s, f), Formulas=formula_records(book, i),
                                 StyledRagged=[both.sheet_by_index(i).row_len(j) for j in range(f.nrows)],
                                 Ragged=[ragged.sheet_by_index(i).row_len(j) for j in range(s.nrows)])
                            for i, (s, f) in enumerate(zip(book.sheets(), styled.sheets()))])


if __name__ == "__main__":
    print(json.dumps(snapshot(sys.argv[1], "--recover" in sys.argv[2:]), allow_nan=False))
