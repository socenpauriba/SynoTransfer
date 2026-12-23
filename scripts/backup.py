#!/usr/bin/env python3
"""Offline PostgreSQL + spool snapshots. Restore only trusted snapshots into an empty installation."""

import argparse
from contextlib import contextmanager
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import sys

KEY = re.compile(r"[0-9a-f]{32}\Z")
DUMP = "database.dump"
MANIFEST = "inventory.json"


def ensure(condition, message):
    if not condition:
        raise SystemExit(message)


def checksum(path, output=None):
    ensure(stat.S_ISREG(path.lstat().st_mode), "S’esperava un fitxer regular.")
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b""):
            h.update(chunk)
            if output is not None:
                output.write(chunk)
    return h.hexdigest()


def copy_file(source, dest):
    with dest.open("xb") as target:
        digest = checksum(source, target)
        target.flush()
        os.fsync(target.fileno())
    return digest


def pg_command(compose, program):
    if compose:
        return [
            "scripts/compose",
            "exec",
            "-T",
            "db",
            program,
            "-U",
            "st_app",
            "-d",
            "synotransfer",
        ]
    ensure(os.environ.get("PGDATABASE"), "Indica la base de dades amb PGDATABASE.")
    return [program, "-d", os.environ["PGDATABASE"]]


@contextmanager
def maintenance(compose):
    # The same advisory lock that the application holds during its lifetime.
    command = pg_command(compose, "psql") + ["-X", "-qAt", "-v", "ON_ERROR_STOP=1"]
    proc = subprocess.Popen(command, stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)

    def ask(query):
        proc.stdin.write(query + ";\n")
        proc.stdin.flush()
        reply = proc.stdout.readline().strip()
        ensure(reply and proc.poll() is None, "S’ha perdut el bloqueig de la base de dades.")
        return reply

    try:
        ensure(
            ask("SELECT pg_try_advisory_lock(6191214)") == "t",
            "Hi ha una instància activa. Atura-la abans de fer la còpia.",
        )
        yield ask
        ensure(ask("SELECT pg_advisory_unlock(6191214)") == "t", "S’ha perdut el bloqueig.")
    finally:
        proc.stdin.close()
        proc.wait(timeout=20)
        proc.stdout.close()


def snapshot(compose, spool, dest):
    ensure(not dest.exists() and not dest.is_symlink(), "La ruta de la còpia ha de ser nova.")
    ensure(spool.is_dir() and not spool.is_symlink(), "No es troba la carpeta temporal.")
    with maintenance(compose) as ask:
        ensure(ask("SELECT count(*) FROM installation") == "1", "Instal·lació sense inicialitzar.")
        expected = json.loads(
            ask(
                "SELECT coalesce(json_agg(id),'[]'::json) FROM files "
                "WHERE NOT purged AND position>0 AND state NOT IN ('cancelled','saved','expired')"
            )
        )
        dest.mkdir(mode=0o700, parents=True)
        data = dest / "spool"
        data.mkdir(mode=0o700)
        files = {}
        for path in sorted(spool.iterdir()):
            ensure(KEY.fullmatch(path.name), "Hi ha fitxers aliens a la carpeta temporal.")
            files[path.name] = copy_file(path, data / path.name)
        ensure(all(name in files for name in expected), "Falten fitxers temporals referenciats.")
        with (dest / DUMP).open("xb") as out:
            subprocess.run(
                pg_command(compose, "pg_dump") + ["-Fc", "--no-owner", "--no-privileges"],
                stdout=out,
                check=True,
            )
            out.flush()
            os.fsync(out.fileno())
        inventory = {"format": 1, "database": checksum(dest / DUMP), "spool": files}
    with (dest / MANIFEST).open("x", encoding="utf-8") as out:
        json.dump(inventory, out, sort_keys=True, indent=2)
        out.flush()
        os.fsync(out.fileno())
    print("Còpia completada. Fitxers temporals inclosos", len(files))


def verify(src):
    ensure(src.is_dir() and not src.is_symlink(), "Carpeta de còpia no vàlida.")
    ensure((src / MANIFEST).is_file() and not (src / MANIFEST).is_symlink(), "Falta l’inventari.")
    data = src / "spool"
    ensure(data.is_dir() and not data.is_symlink(), "Falten els fitxers temporals.")
    inventory = json.loads((src / MANIFEST).read_text(encoding="utf-8"))
    ensure(
        inventory["format"] == 1 and checksum(src / DUMP) == inventory["database"],
        "El resum de PostgreSQL no coincideix.",
    )
    files = inventory["spool"]
    ensure({p.name for p in data.iterdir()} == set(files), "L’inventari no coincideix.")
    for name, digest in files.items():
        ensure(
            KEY.fullmatch(name) and checksum(data / name) == digest,
            "Una còpia no ha superat la verificació.",
        )
    print("Còpia verificada. Fitxers temporals", len(files))
    return files


def restore(compose, spool, src):
    files = verify(src)
    ensure(not spool.is_symlink(), "La destinació ha de ser una carpeta privada.")
    spool.mkdir(mode=0o700, parents=True, exist_ok=True)
    ensure(
        not any(spool.iterdir()) and spool.stat().st_mode & 0o077 == 0,
        "La destinació ha de ser buida i tenir permisos 0700.",
    )
    with maintenance(compose) as ask:
        ensure(
            ask("SELECT count(*) FROM pg_catalog.pg_tables WHERE schemaname=current_schema()")
            == "0",
            "La base de dades de destinació ha de ser buida.",
        )
        for name, digest in files.items():
            dest = spool / name
            ensure(
                copy_file(src / "spool" / name, dest) == digest,
                "El contingut ha canviat durant la còpia.",
            )
            if os.getuid() == 0:
                info = spool.stat()
                os.chown(dest, info.st_uid, info.st_gid, follow_symlinks=False)
        with (src / DUMP).open("rb") as source:
            subprocess.run(
                pg_command(compose, "pg_restore")
                + ["--single-transaction", "--exit-on-error", "--no-owner", "--no-privileges"],
                stdin=source,
                check=True,
            )
        # Revoke bearer sessions from the snapshot before resuming the service.
        # A mail in flight has an unknown outcome and must never be resubmitted.
        ensure(
            ask(
                # Backups from before migration 009 have no setup codes.
                "BEGIN; DO $$ BEGIN IF EXISTS(SELECT 1 FROM information_schema.columns "
                "WHERE table_schema=current_schema() AND table_name='members' AND column_name='enroll_code') "
                "THEN UPDATE members SET enroll_code='',enroll_until=NULL; END IF; END $$; "
                "DELETE FROM sessions; DELETE FROM visitors; DELETE FROM challenges; "
                "DELETE FROM enrollment; UPDATE members SET grant_box='',valid_until=now(); "
                "UPDATE outbox SET status='uncertain',payload='' WHERE status IN ('queued','sending'); "
                "COMMIT; SELECT count(*) FROM installation"
            )
            == "1",
            "No s’ha pogut validar la restauració.",
        )
    print("Restauració acabada. Revisa els enllaços i renova les sessions abans de publicar.")


def main():
    os.umask(0o077)
    cli = argparse.ArgumentParser()
    cli.add_argument("action", choices=("backup", "restore", "verify"))
    cli.add_argument("folder", type=Path)
    cli.add_argument("--compose", action="store_true")
    cli.add_argument("--spool", type=Path)
    args = cli.parse_args()
    if args.action == "verify":
        verify(args.folder)
        return
    ensure(args.compose != bool(args.spool), "Tria --compose o --spool.")
    spool = Path("private/spool") if args.compose else args.spool
    a, b = spool.resolve(), args.folder.resolve()
    ensure(
        a != b and a not in b.parents and b not in a.parents,
        "Separa la còpia de la carpeta temporal.",
    )
    if args.action == "backup":
        snapshot(args.compose, spool, args.folder)
    else:
        restore(args.compose, spool, args.folder)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, KeyError, subprocess.SubprocessError) as error:
        print("No s’ha completat l’operació.", type(error).__name__, file=sys.stderr)
        sys.exit(1)
