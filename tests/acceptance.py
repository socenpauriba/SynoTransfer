"""Exercise the built application against temporary isolated PostgreSQL schemas."""

import argparse
from contextlib import contextmanager
import json
import os
from pathlib import Path
import secrets
import subprocess
import sys
import tempfile

from restart import serve, restart


def psql(statement):
    return subprocess.check_output(
        ["psql", "-X", "-tA", "-q", "--no-password", "-v", "ON_ERROR_STOP=1", "-c", statement],
        text=True,
    ).strip()


@contextmanager
def profile(binary, port, capacity, *, single=False):
    name = psql("SELECT current_database()")
    if not name.endswith("_test") or name != os.environ.get("PGDATABASE"):
        raise SystemExit("Cal una base de proves amb el sufix _test.")
    schema = "qa_" + secrets.token_hex(14)
    # The server inherits PGHOST, PGPORT, PGUSER and the password source from
    # libpq, just like psql. Only a short randomly generated identifier is SQL.
    psql("CREATE SCHEMA " + schema)
    try:
        with tempfile.TemporaryDirectory(prefix="st-qa-") as directory:
            path = Path(directory).resolve()
            subprocess.run(
                [
                    sys.executable,
                    "-B",
                    "scripts/sandbox.py",
                    *([] if single else ["--separate-panel"]),
                    "--binary",
                    binary,
                    "--port",
                    str(port),
                    "--capacity",
                    str(capacity),
                    str(path),
                ],
                check=True,
                env={**os.environ, "ST_SANDBOX_DSN": "search_path=" + schema},
            )
            config = json.loads((path / "config.local.json").read_text())
            for name in config["team"]:
                code = subprocess.check_output(
                    [binary, "enroll-code", name],
                    env={**os.environ, "ST_CONFIG": str(path / "config.local.json")},
                    text=True,
                )
                file = path / (name + ".enroll.key")
                file.write_text(code)
                file.chmod(0o600)
            yield path, config
    finally:
        psql("SET client_min_messages=warning; DROP SCHEMA " + schema + " CASCADE")


def main():
    if not __debug__:
        raise SystemExit("Les proves necessiten les comprovacions assert de Python.")
    parser = argparse.ArgumentParser()
    parser.add_argument("--binary", default="bin/synotransfer")
    parser.add_argument("--port", type=int, default=18770)
    parser.add_argument("--browser", action="store_true", help="Run the Playwright tests")
    parser.add_argument(
        "--only",
        choices=[
            "flows",
            "scenarios",
            "restart",
            "browser",
            "single-domain",
            "mixed",
            "resume",
            "accessibility",
            "capacity",
            "load",
        ],
    )
    args = parser.parse_args()
    if args.port < 1024 or args.port > 65534:
        parser.error("port")
    os.umask(0o077)
    for var in [
        "ST_LIVE_METADATA",
        "ST_DEV_WEB",
        "ST_CONFIG",
        "PGOPTIONS",
        "PGSERVICE",
        "PGSERVICEFILE",
    ]:
        os.environ.pop(var, None)
    tests = ["flows", "scenarios", "restart"]
    if args.browser:
        tests += ["browser", "single-domain", "resume", "mixed", "accessibility", "capacity"]
    for test in [args.only] if args.only else tests:
        with profile(args.binary, args.port, 4 if test == "capacity" else 256, single=test == "single-domain") as (folder, cfg):
            print("Prova", test, flush=True)
            if test == "single-domain":
                assert "panelURL" not in cfg
                test = "browser"
            if test == "restart":
                restart(args.binary, folder)
                continue
            with serve(args.binary, folder, cfg):
                if test in ("flows", "scenarios", "load"):
                    cmd = [sys.executable, "-B", "tests/" + test + ".py"]
                else:
                    cmd = ["node", "tests/" + test + ".cjs"]
                subprocess.run([*cmd, str(folder)], check=True, timeout=250)


if __name__ == "__main__":
    main()
