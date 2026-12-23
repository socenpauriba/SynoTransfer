#!/usr/bin/env python3
"""Create isolated local test profiles. Does not connect to a real NAS."""

import argparse
import json
import os
from pathlib import Path
import secrets
import subprocess


def private(path, data):
    with path.open("x", encoding="utf-8") as f:
        f.write(data)
    path.chmod(0o600)


def create(base, binary, port, dsn, capacity=256, separate=False):
    base = base.resolve()
    base.mkdir(exist_ok=True, mode=0o700, parents=True)
    if (base / "config.local.json").exists():
        raise SystemExit("Ja hi ha una configuració local en aquesta carpeta.")
    private(base / "master.key", secrets.token_urlsafe(32))
    private(base / "db.key", dsn)
    team = {}
    acl = {}
    root = "/Studio"
    for person in ("admin", "editor", "reader", "publisher"):
        password = secrets.token_urlsafe(20)
        digest = subprocess.check_output([binary, "hash"], input=password.encode()).decode().strip()
        private(base / (person + ".key"), password)
        team[person] = dict(
            admin=person in ("admin", "publisher"),
            email=person + "@example.invalid",
            publish=True,
            sandboxHash=digest,
        )
        acl[person] = {root: "r" if person == "reader" else "rw"}
    acl["reader"][root + "/Privada"] = ""
    acl["publisher"][root + "/Privada"] = ""
    acl["service"] = {root: "rw", root + "/SenseServei": ""}
    # This read-only share is outside the configured roots. An administrator
    # can opt into discovery without making it an upload destination.
    for account in ("admin", "service"):
        acl[account]["/Clients"] = "r"
    (base / "sandbox/Clients/Intern").mkdir(parents=True, mode=0o700)
    private(base / "sandbox/Clients/cataleg.txt", "Catàleg de mostra.\n")
    private(base / "sandbox/Clients/Intern/notes.txt", "Notes de mostra.\n")
    for name in ("Bústia", "Projecte", "Privada", "SenseServei", "Originals"):
        (base / "sandbox" / "Studio" / name).mkdir(parents=True, mode=0o700, exist_ok=True)
    private(base / "sandbox/Studio/Originals/pressupost.txt", "Versió inicial del pressupost.\n")
    addr = "127.0.0.1:"
    cfg = dict(
        mode="sandbox",
        private=addr + str(port),
        public=addr + str(port + 1),
        publicURL="http://" + addr + str(port),
        databaseFile=str(base / "db.key"),
        masterKeyFile=str(base / "master.key"),
        staging=str(base / "spool"),
        minFree=256 * 2**20,
        capacity=capacity * 2**20,
        workers=2,
        simultaneous=5,
        grantHours=48,
        team=team,
        nas=dict(service="service", roots=[root], inbox=root + "/Bústia", discoverShares=True),
        sandboxDir=str(base / "sandbox"),
        sandboxACL=acl,
        mail=dict(**{"from": "studio@example.invalid"}),
    )
    if separate:
        cfg["panelURL"] = cfg["publicURL"]
        cfg["publicURL"] = "http://" + addr + str(port + 1)
    private(base / "config.local.json", json.dumps(cfg, indent=2, ensure_ascii=False) + "\n")


if __name__ == "__main__":
    os.umask(0o077)
    parser = argparse.ArgumentParser()
    parser.add_argument("directory", type=Path)
    parser.add_argument("--binary", default="./synotransfer")
    parser.add_argument("--port", type=int, default=8480)
    parser.add_argument("--capacity", type=int, default=256, help="MiB")
    parser.add_argument("--separate-panel", action="store_true", help="Separate dashboard and link ports")
    args = parser.parse_args()
    create(args.directory, args.binary, args.port, os.environ["ST_SANDBOX_DSN"], args.capacity, args.separate_panel)
