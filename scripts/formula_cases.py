"""Generate small formula reference cases from xlrd 2.0.2 without Excel."""
import io
import json
from pathlib import Path
from struct import pack

import xlrd
from xlrd.book import Book, Name
from xlrd.formula import FMLA_TYPE_CELL, decompile_formula, evaluate_name_formula, oBOOL, oERR


def cases():
    b = Book()
    b.logfile = io.StringIO()
    b._sheet_names = ["A B", "C D"]
    b._all_sheets_map = [0, 1]
    b._externsheet_type_b57 = [1, 4]
    for version in (50, 70):
        b.biff_version = version
        for tokens in (
            pack("<Bh8xhhHB", 0x3A, 1, 0, 0, 2, 3),
            pack("<Bh8xhhHHBB", 0x3B, 1, 0, 0, 1, 4, 0, 2),
            pack("<Bh8xhhHB", 0x3A, 0, 0, 1, 2, 3),
            pack("<Bh8xhhHB", 0x3A, -2, -1, -1, 2, 3),
            pack("<Bh8xH12x", 0x39, 1, 1),
            pack("<Bh8xH12x", 0x39, -1, 2),
        ):
            text = decompile_formula(b, tokens, len(tokens), FMLA_TYPE_CELL, 0, 0)
            yield dict(version=version, tokens=tokens.hex(), text=text)

    b.biff_version = 80
    for data in (
        "17020031301701003209", "170100311e01000b", "1d011e010003",
        "1c07", "1e02001e0300051e07000b", "1d001e070022020100",
        "1e02001e01001622036400", "1703002032201e030005",
        "1d011c071e010022030100", "1e01001e0200031e030005",
        *(pack("<Bd", 0x1F, x).hex() for x in (1e-5, 1e-4, 1e6, 1e15, 1e16)),
    ):
        n = Name()
        n.raw_formula = bytes.fromhex(data)
        n.basic_formula_len = len(n.raw_formula)
        evaluate_name_formula(b, n, 0)
        result = n.result
        value = result.value
        if result.kind == oBOOL and value is not None:
            value = bool(value)
        yield dict(version=80, named=True, tokens=data, text=result.text,
                   value=value, error=result.kind == oERR)


if __name__ == "__main__":
    if xlrd.__version__ != "2.0.2":
        raise SystemExit("Expected xlrd 2.0.2")
    target = Path(__file__).resolve().parents[1] / "testdata" / "formula_cases.json"
    target.write_text(json.dumps(list(cases()), indent=2) + "\n", encoding="utf-8")
