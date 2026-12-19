"""Generate the fixture explicitly, or verify it without modifying files."""
import argparse
import json
import struct
from datetime import datetime
from pathlib import Path

import xlrd

DATA = Path(__file__).resolve().parents[1] / "testdata"
BOOK = DATA / "basic.xls"
DATES = DATA / "dates.xls"
STYLED = DATA / "styled.xls"
LAYOUT = DATA / "layout.xls"


def generate_layout():
    import xlwt

    book = xlwt.Workbook()
    sheet = book.add_sheet("布局")
    font = xlwt.Font()
    font.bold = True
    sheet.write_rich_text(0, 0, ["金额", ("123", font), "元"])
    sheet.horz_page_breaks = [(5, 1, 8)]
    sheet.vert_page_breaks = [(4, 2, 15)]
    sheet.show_grid = False
    sheet.write(2, 1, "尾行")
    book.save(str(LAYOUT))


def generate_styled():
    import xlwt

    book = xlwt.Workbook()
    book.set_colour_RGB(40, 10, 85, 170)
    sheet = book.add_sheet("样式")
    sheet.panes_frozen = True
    sheet.horz_split_pos = 2
    sheet.vert_split_pos = 1
    sheet.row(1).height = 420
    sheet.row(1).hidden = True
    sheet.col(1).width = 4096
    sheet.col(2).hidden = True
    style = xlwt.easyxf(
        "font: name Arial, bold on, italic on, height 240, colour_index 40;"
        "alignment: horizontal center, vertical center, wrap on;"
        "borders: bottom thin, bottom_colour red;"
        "pattern: pattern solid, fore_colour yellow;"
        "protection: cell_locked off, formula_hidden on;",
        num_format_str='0.000 "kg"')
    sheet.write(0, 0, 12.75, style)
    sheet.write(0, 1, None, style)
    sheet.write(1, 0, "可见值")
    book.save(str(STYLED))


def generate():
    DATA.mkdir(exist_ok=True)
    import xlwt

    book = xlwt.Workbook()
    sheet = book.add_sheet("数据")
    for col, value in enumerate(["你好", 42.5, True]):
        sheet.write(0, col, value)
    sheet.write(2, 1, "尾行")
    book.add_sheet("Empty")
    book.save(str(BOOK))


def generate_dates():
    import xlwt
    from xlwt.CompoundDoc import XlsDoc

    book = xlwt.Workbook()
    book.dates_1904 = True
    hidden = book.add_sheet("Hidden")
    hidden.visibility = 1
    hidden.write_merge(0, 1, 0, 2, "合并")
    sheet = book.add_sheet("日期与公式")
    date = xlwt.easyxf(num_format_str="YYYY-MM-DD hh:mm:ss")
    sheet.write(0, 0, datetime(2024, 2, 29, 12, 34, 56), date)
    sheet.write(1, 0, 61, date)
    sheet.write(1, 1, 61, xlwt.easyxf(num_format_str='0 "days"'))
    sheet.write(1, 2, 0.5, xlwt.easyxf(num_format_str="h:mm"))
    formulas = ["1+2", "1=1", "1/0", '""', "60+1", '"中文"']
    for col, expr in enumerate(formulas):
        sheet.write(2, col, xlwt.Formula(expr), date if col == 4 else xlwt.Style.default_style)

    # xlwt writes empty caches. Insert STRING only in the last sheet so
    # existing BOUNDSHEET offsets remain valid.
    def special(kind, value=0):
        return struct.pack("<BxB3xH", kind, value, 0xffff)

    caches = [struct.pack("<d", 3), special(1, 1), special(2, 7),
              special(3), struct.pack("<d", 61), special(0)]
    stream = bytearray(book.get_biff_data())
    pos = 0
    seen = []
    while pos < len(stream):
        code, length = struct.unpack_from("<HH", stream, pos)
        end = pos + 4 + length
        if code == 6:
            col = struct.unpack_from("<H", stream, pos + 6)[0]
            seen.append(col)
            stream[pos+10:pos+18] = caches[col]
            if col == 5:
                stream[end:end] = struct.pack("<HHHB", 0x207, 7, 2, 1) + "中文".encode("utf-16le")
        pos = end
    assert seen == list(range(len(caches)))
    XlsDoc().save(str(DATES), bytes(stream))


def snapshot(path):
    with xlrd.open_workbook(str(path)) as book:
        result = [
            {"name": sheet.name, "rows": [
                [[c.ctype, c.value] for c in sheet.row(i)]
                for i in range(sheet.nrows)
            ]}
            for sheet in book.sheets()
        ]
    if path in (DATES, STYLED):
        with xlrd.open_workbook(str(path), formatting_info=True) as book:
            assert book.datemode == int(path == DATES)
            for record, sheet in zip(result, book.sheets()):
                record["visibility"] = sheet.visibility
                record["merged"] = [list(area) for area in sheet.merged_cells]
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--generate", action="store_true")
    parser.add_argument("--generate-dates", action="store_true")
    parser.add_argument("--generate-styled", action="store_true")
    parser.add_argument("--generate-layout", action="store_true")
    args = parser.parse_args()
    if args.generate:
        generate()
    if args.generate_dates:
        generate_dates()
    if args.generate_styled:
        generate_styled()
    if args.generate_layout:
        generate_layout()
    for path, update in [(BOOK, args.generate), (DATES, args.generate_dates),
                         (STYLED, args.generate_styled), (LAYOUT, args.generate_layout)]:
        expected = path.with_suffix(".json")
        result = snapshot(path)
        if update:
            expected.write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n",
                                encoding="utf-8")
        if result != json.loads(expected.read_text(encoding="utf-8")):
            raise SystemExit(f"Reference mismatch: review {expected.name} and workbook")
        print("xlrd", xlrd.__version__, "OK", path.name)
