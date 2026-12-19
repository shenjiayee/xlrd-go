"""Generate compact legacy BIFF character maps using Python's standard codecs."""
import struct
from pathlib import Path

OUTPUT = Path(__file__).resolve().parents[1] / "internal" / "codepages"
DOUBLE = (932, 936, 949, 950)
MAC = {10000: "mac_roman", 10006: "mac_greek", 10007: "mac_cyrillic",
       10029: "mac_latin2", 10079: "mac_iceland", 10081: "mac_turkish"}
PAGES = (437, 720, 737, 775, 850, 852, 855, 857, 858, 860, 861, 862, 863,
         864, 865, 866, 869, 874, *DOUBLE, *range(1250, 1259), *MAC)


def generate(page):
    codec = MAC.get(page, f"cp{page}")
    # The first 256 words map single bytes. Zero entries identify a lead
    # byte or an invalid character. For double-byte pages, append one
    # 256-word block per lead byte (0x80 through 0xff).
    data = bytearray()
    for index in range(256 + (32768 if page in DOUBLE else 0)):
        raw = bytes([index]) if index < 256 else (index + 0x7f00).to_bytes(2, "big")
        try:
            decoded = raw.decode(codec)
        except UnicodeDecodeError:
            decoded = ""
        data.extend(struct.pack("<H", ord(decoded) if len(decoded) == 1 else 0))
    return data


if __name__ == "__main__":
    OUTPUT.mkdir(parents=True, exist_ok=True)
    with (OUTPUT / "tables.bin").open("wb") as out:
        for codepage in PAGES:
            table = generate(codepage)
            out.write(struct.pack("<HI", codepage, len(table)))
            out.write(table)
