"""Pack immutable runtime files in independent XZ streams at image build time."""
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
import os
import platform
import shutil
import subprocess

os.chdir("/")
store = Path("/opt/scada-image")
store.mkdir(exist_ok=True)
app = Path("app/json-scada")
# Leave the non-root Swarm commands, their dependencies and every volume in place.
groups = {
    "cim": [app / "src/cim-ems/.venv"],
    "dbx": [Path("opt/dbx/dbx-web-bin")],
    "grafana": [Path("usr/share/grafana/bin"), Path("usr/share/grafana/public")],
    "telegraf": [Path("usr/bin/telegraf")],
    "java": [Path("usr/lib/jvm")],
    "postgres": [Path("usr/lib/postgresql")],
    "llvm": list(Path("usr/lib").glob("*/libLLVM*.so*")),
    "mongo-tools": [p for p in Path("usr/bin").glob("mongo*")
                    if p.name not in {"mongod", "mongosh", "mongoimport"}],
    "drivers": [p for p in (app / "bin").iterdir()
                if p.name not in {"cs_data_processor", "iec104client"}],
    "node": [app / "nodered-runtime", *(
        p for p in (app / "src").glob("*/node_modules")
        if p.parent.name not in {"server_realtime_auth", "process_pg_sql"}
    )],
}


def pack(item):
    name, paths = item
    paths = sorted(p for p in paths if p.exists() or p.is_symlink())
    if not paths:
        return
    archive = store / f"{name}.tar.xz"
    # Normalize relative branch addresses for the compressor on x86-64.
    filter_args = "--x86 " if platform.machine() == "x86_64" else ""
    compressor = "xz -T1 " + filter_args + "--lzma2=preset=5,dict=64MiB"
    subprocess.run(["tar", "--sort=name", "-I", compressor, "-cf", archive, *paths],
                   check=True)
    print(name, archive.stat().st_size, flush=True)
    for p in paths:
        if p.is_symlink() or p.is_file():
            p.unlink()
        else:
            shutil.rmtree(p)


with ThreadPoolExecutor(max_workers=int(os.environ["PACK_JOBS"])) as pool:
    list(pool.map(pack, groups.items()))
