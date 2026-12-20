"""Reversible solid compression for Metabase's individually deflated JAR entries."""
import hashlib
import lzma
from pathlib import Path
import struct
import sys
from concurrent.futures import ThreadPoolExecutor
import zipfile
import zlib

JAR = Path("/app/json-scada/metabase/metabase.jar")
STORE = Path("/opt/scada-image")
# Each record carries its original byte offset, verbatim prefix length and
# uncompressed payload length. Preserve ZIP headers, descriptors and signatures.
RECORD = struct.Struct("<QII")


def digest(path):
    with path.open("rb") as source:
        return hashlib.file_digest(source, "sha256").hexdigest()


def pack_part(part):
    number, entries = part
    with JAR.open("rb") as source, lzma.open(
        STORE / f"jar-{number}.xz", "wb",
        filters=[{"id": lzma.FILTER_LZMA2, "preset": 5, "dict_size": 64 << 20}],
    ) as out:
        for offset, start, end, method in entries:
            source.seek(offset)
            prefix = source.read(start - offset)
            data = source.read(end - start)
            raw = b""
            if method == zipfile.ZIP_DEFLATED:
                raw = zlib.decompress(data, -15)
                if zlib.compress(raw, 6, wbits=-15) != data:
                    raw = b""
            # Store unusual encodings unchanged, including empty entries.
            if not raw:
                prefix += data
            out.write(RECORD.pack(offset, len(prefix), len(raw)))
            out.write(prefix)
            out.write(raw)


def pack():
    STORE.mkdir(exist_ok=True)
    (STORE / "jar.sha256").write_text(digest(JAR))
    entries = []
    offset = 0
    with zipfile.ZipFile(JAR) as jar, JAR.open("rb") as source:
        for info in sorted(jar.infolist(), key=lambda item: item.header_offset):
            source.seek(info.header_offset + 26)
            name, extra = struct.unpack("<HH", source.read(4))
            start = source.tell() + name + extra
            end = start + info.compress_size
            entries.append((info.filename, (offset, start, end, info.compress_type)))
            offset = end
    # Group related classes together, retaining their original JAR order on disk.
    parts = [[] for _ in range(4)]
    for index, (_, record) in enumerate(sorted(entries)):
        parts[index * len(parts) // len(entries)].append(record)
    parts[-1].append((offset, JAR.stat().st_size, JAR.stat().st_size, None))
    with ThreadPoolExecutor(4) as pool:
        list(pool.map(pack_part, enumerate(parts)))
    JAR.unlink()


def unpack_part(path):
    with lzma.open(path) as source, JAR.open("r+b") as out:
        while header := source.read(RECORD.size):
            offset, prefix, size = RECORD.unpack(header)
            out.seek(offset)
            out.write(source.read(prefix))
            if size:
                out.write(zlib.compress(source.read(size), 6, wbits=-15))


def unpack():
    JAR.touch(mode=0o755)
    with ThreadPoolExecutor(4) as pool:
        list(pool.map(unpack_part, STORE.glob("jar-*.xz")))
    if digest(JAR) != (STORE / "jar.sha256").read_text():
        raise RuntimeError("Metabase JAR checksum mismatch")


if __name__ == "__main__":
    if sys.argv[1:] == ["pack"]:
        pack()
    else:
        unpack()
