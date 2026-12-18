#!/usr/bin/env python3
"""Build Docmove distribution archives without publishing them."""

import argparse
import gzip
import hashlib
import io
import os
from pathlib import Path
import re
import subprocess
import tarfile
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parent
TARGETS = (
    ("darwin", "amd64"),
    ("darwin", "arm64"),
    ("linux", "amd64"),
    ("linux", "arm64"),
    ("windows", "amd64"),
)


def go(env, *args):
    return subprocess.check_output(("go", *args), cwd=ROOT, env=env, text=True)


def release_files(env):
    bundled = [ROOT / name for name in (
        "README.md", "LICENSE", "CHANGELOG.md", "docs/logo.svg", "docs/merge-demo.png",
        "docs/install.md", "docs/commands.md", "docs/checks.md", "docs/netlify-redirects.md",
    )]
    for example in ("messy", "refactor", "combine"):
        bundled.extend(sorted((ROOT / "examples" / example).rglob("*")))
    files = [
        (file.relative_to(ROOT).as_posix(), file.read_bytes(), 0o644)
        for file in bundled if file.is_file() and not file.is_symlink()
    ]

    goroot = Path(go(env, "env", "GOROOT").strip())
    for name in ("LICENSE", "PATENTS"):
        if (goroot / name).is_file():
            files.append((f"licenses/go/{name}", (goroot / name).read_bytes(), 0o644))

    template = '{{with .Module}}{{if not .Main}}{{.Path}}{{"\t"}}{{.Dir}}{{end}}{{end}}'
    dependencies = sorted(set(go(env, "list", "-buildvcs=false", "-mod=readonly", "-deps", "-f", template, ".").splitlines()))
    for dep in dependencies:
        if not dep:
            continue
        module, raw_dir = dep.split("\t", 1)
        folder = Path(raw_dir)
        for notice in sorted(folder.iterdir()):
            if notice.is_file() and notice.name.upper().startswith(("LICENSE", "NOTICE", "COPYING")):
                files.append((f"licenses/{module}/{notice.name}", notice.read_bytes(), 0o644))
    return files


def make_archive(path, entries):
    if path.suffix == ".zip":
        with zipfile.ZipFile(path, "w") as archive:
            for name, data, mode in entries:
                entry = zipfile.ZipInfo(name)
                entry.create_system = 3
                entry.external_attr = (0o100000 | mode) << 16
                archive.writestr(entry, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)
        return

    with path.open("wb") as raw, gzip.GzipFile(filename="", fileobj=raw, mode="wb", mtime=0) as compressed:
        with tarfile.open(fileobj=compressed, mode="w", format=tarfile.USTAR_FORMAT) as archive:
            for name, data, mode in entries:
                entry = tarfile.TarInfo(name)
                entry.size = len(data)
                entry.mode = mode
                archive.addfile(entry, io.BytesIO(data))


def package(version, out):
    env = dict(os.environ, CGO_ENABLED="0", GOENV="off", GOFLAGS="", GOEXPERIMENT="", GOWORK="off")
    # Use baseline CPUs even if the build machine has custom Go settings.
    env.update(GOAMD64="v1", GOARM64="v8.0")
    env.pop("GOOS", None)
    env.pop("GOARCH", None)
    common = release_files(env)
    out.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix=".docmove-release-", dir=out.parent) as tmp:
        staging = Path(tmp)
        archives = []
        for system, arch in TARGETS:
            print(f"Building {system}/{arch}", flush=True)
            executable = "docmove.exe" if system == "windows" else "docmove"
            binary = staging / executable
            subprocess.run(
                (
                    "go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false",
                    f"-ldflags=-s -w -buildid= -X main.version={version}",
                    "-o", str(binary), ".",
                ),
                cwd=ROOT, env=dict(env, GOOS=system, GOARCH=arch), check=True,
            )
            ext = "zip" if system == "windows" else "tar.gz"
            archive = staging / f"docmove_{version}_{system}_{arch}.{ext}"
            make_archive(archive, [(executable, binary.read_bytes(), 0o755), *common])
            binary.unlink()
            archives.append(archive)

        checksums = staging / "checksums.txt"
        checksums.write_bytes(
            "".join(f"{hashlib.sha256(f.read_bytes()).hexdigest()}  {f.name}\n" for f in sorted(archives)).encode()
        )
        out.mkdir()
        for file in (*archives, checksums):
            file.rename(out / file.name)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("version", help="release tag, for example v0.1.0")
    parser.add_argument("--out", type=Path, help="new output directory (default: dist/<version>)")
    args = parser.parse_args()
    if not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+(?:-[A-Za-z0-9]+(?:[.-][A-Za-z0-9]+)*)?", args.version):
        parser.error("version must look like v0.1.0 or v0.1.0-rc.1")
    out = (args.out or ROOT / "dist" / args.version).absolute()
    if out.exists():
        parser.error(f"output directory already exists: {out}")
    try:
        package(args.version, out)
    except (OSError, subprocess.CalledProcessError) as err:
        parser.exit(1, f"release: {err}\n")
    print(out)


if __name__ == "__main__":
    main()
