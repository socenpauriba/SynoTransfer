#!/usr/bin/env python3
"""Check that the reviewed, explicit release manifest matches the tracked tree."""

import hashlib
from pathlib import Path
import subprocess
import tarfile


def check(ok, reason):
    if not ok:
        raise SystemExit(reason)


def main():
    allowed = [v[1:] for v in Path(".dockerignore").read_text().splitlines() if v.startswith("!")]
    check(
        allowed == sorted(set(allowed)), "Revisa l’ordre i les entrades repetides de .dockerignore."
    )
    if Path(".git").exists():
        tracked = set(subprocess.check_output(["git", "ls-files", "-z"], text=True).split("\0")) - {
            ""
        }
        check(
            not tracked or tracked == set(allowed),
            "Hi ha diferències entre Git i la llista pública de .dockerignore.",
        )
    for name in allowed:
        f = Path(name)
        check(
            f.is_file() and not f.is_symlink(), "Hi ha una entrada no vàlida a la llista pública."
        )
        check(
            not set(f.parts).intersection({".git", ".local", "private", "secrets", "node_modules"}),
            "S’ha inclòs una ruta privada.",
        )
        check(
            f.suffix not in (".key", ".pem", ".log", ".dump", ".env"),
            "Hi ha un secret o un registre a la llista pública.",
        )
    archive = Path("synotransfer-source.tar.gz")
    with tarfile.open(archive, mode="r:gz") as t:
        all_files = t.getmembers()
        check(
            [m.name for m in all_files] == ["synotransfer/" + p for p in allowed],
            "El paquet difereix de la llista pública.",
        )
        for path, member in zip(allowed, all_files):
            check(member.isfile() and member.size <= 4 * 1024 * 1024, "Membre no vàlid.")
            check(
                t.extractfile(member).read() == Path(path).read_bytes(),
                "El paquet conté una versió diferent del codi.",
            )
    print(
        "Codi font verificat.",
        len(allowed),
        "fitxers.",
        hashlib.sha256(archive.read_bytes()).hexdigest(),
    )


if __name__ == "__main__":
    main()
