"""Export BIFF record names for the Go diagnostic tools."""
import json
from pathlib import Path

import xlrd
from xlrd.biffh import biff_rec_name_dict

assert xlrd.__version__ == "2.0.2"
target = Path(__file__).resolve().parents[1] / "record_tables.go"
with target.open("w", encoding="utf-8") as out:
    print("// Code generated from xlrd 2.0.2 by scripts/record_tables.py. DO NOT EDIT.", file=out)
    print("// See UPSTREAM-LICENSE.txt for attribution and license.\npackage xlrd", file=out)
    print("var recordNames=map[uint16]string{", file=out)
    for code, name in sorted(biff_rec_name_dict.items()):
        print(f"0x{code:04x}: {json.dumps(name)},", file=out)
    print("}", file=out)
