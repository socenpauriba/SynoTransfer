#!/usr/bin/env python3
"""Build native distributions using only a checked corresponding-source archive."""

import argparse
import gzip
import hashlib
import io
import os
from pathlib import Path, PurePosixPath
import re
import subprocess
import tarfile
import tempfile

import check_source

SOURCE = "synotransfer-source.tar.gz"
TARGETS = ("linux-amd64", "linux-arm64", "darwin-arm64")


def unpack(src, tree):
    with tarfile.open(fileobj=io.BytesIO(src), mode="r:gz") as archive:
        for member in archive:
            path = PurePosixPath(member.name)
            if (
                not member.isfile()
                or not member.name.startswith("synotransfer/")
                or ".." in path.parts
                or member.size > 4 * 1024 * 1024
            ):
                raise ValueError("Invalid source entry")
            target = tree.joinpath(*path.parts[1:])
            target.parent.mkdir(parents=True, exist_ok=True)
            with target.open("xb") as out:
                out.write(archive.extractfile(member).read())
            target.chmod(0o755 if member.mode & 0o111 else 0o644)


def write_bundle(path, source, binary):
    # Reuse the normalized source headers. Omit build directory names,
    # account names and local timestamps from the package.
    with (
        path.open("xb") as out,
        gzip.GzipFile(filename="", mode="wb", fileobj=out, mtime=0) as compressed,
        tarfile.open(fileobj=compressed, mode="w|", format=tarfile.PAX_FORMAT) as bundle,
    ):
        with tarfile.open(fileobj=io.BytesIO(source), mode="r:gz") as files:
            for item in files:
                bundle.addfile(item, files.extractfile(item))
        for name, mode, data in (
            (SOURCE, 0o644, source),
            ("bin/synotransfer", 0o755, binary),
        ):
            header = tarfile.TarInfo("synotransfer/" + name)
            header.mode, header.size = mode, len(data)
            bundle.addfile(header, io.BytesIO(data))


def build(tree, target, binary):
    system, cpu = target.split("-")
    env = dict(
        os.environ,
        GOOS=system,
        GOARCH=cpu,
        CGO_ENABLED="0",
        GOWORK="off",
        GOFLAGS="",
        GOENV="off",
        GOTOOLCHAIN="local",
    )
    subprocess.run(
        [
            "go",
            "build",
            "-mod=readonly",
            "-buildvcs=false",
            "-trimpath",
            "-ldflags=-s -w",
            "-o",
            str(binary),
            ".",
        ],
        cwd=tree,
        env=env,
        check=True,
    )
    metadata = subprocess.check_output(["go", "version", "-m", str(binary)], text=True)
    for expected in [f"GOOS={system}", f"GOARCH={cpu}", "CGO_ENABLED=0"]:
        if expected not in metadata:
            raise SystemExit("El binari no correspon a la plataforma.")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--out", type=Path, default=Path("dist"))
    parser.add_argument("--target", action="append", choices=TARGETS)
    args = parser.parse_args()
    check_source.main()
    source = Path(SOURCE).read_bytes()
    with tempfile.TemporaryDirectory(prefix="synotransfer-") as tmp:
        tree = Path(tmp) / "source"
        unpack(source, tree)
        version = re.search(
            r'^const version = "([0-9]+\.[0-9]+\.[0-9]+(?:-[.a-z0-9]+)?)"$',
            (tree / "config.go").read_text(),
            re.M,
        )[1]
        dest = args.out / version
        if dest.exists() or dest.is_symlink():
            raise SystemExit("La carpeta de la versió ja existeix. Tria una ruta nova amb --out.")
        outputs = []
        for target in dict.fromkeys(args.target or TARGETS):
            print("Compilant", target, flush=True)
            binary = Path(tmp) / target
            build(tree, target, binary)
            filename = f"synotransfer-{version}-{target}.tar.gz"
            artifact = Path(tmp) / filename
            write_bundle(artifact, source, binary.read_bytes())
            with tarfile.open(artifact, "r:gz") as archive:
                if (
                    archive.extractfile("synotransfer/" + SOURCE).read() != source
                    or archive.extractfile("synotransfer/bin/synotransfer").read()
                    != binary.read_bytes()
                ):
                    raise SystemExit("No s’ha pogut verificar el paquet.")
            outputs.append(artifact)
        dest.mkdir(parents=True)
        checks = []
        for f in outputs + [Path(SOURCE)]:
            data = f.read_bytes()
            with (dest / f.name).open("xb") as out:
                out.write(data)
            checks.append(hashlib.sha256(data).hexdigest() + "  " + f.name)
        with (dest / "SHA256SUMS").open("x") as out:
            out.write("\n".join(checks) + "\n")
        print(dest)


if __name__ == "__main__":
    main()
