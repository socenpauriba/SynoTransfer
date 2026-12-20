#!/usr/bin/env python3
"""Read DSM local accounts on the host. Never run this in the web container."""

import argparse
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import pwd
import re
import stat
import subprocess
import sys
import tempfile
import time
import unicodedata


SYNOUSER = "/usr/syno/sbin/synouser"
FILENAME = "dsm-users.json"
LIMIT = 8 * 1024 * 1024


class DirectoryError(Exception):
    """Only fixed messages may reach the DSM task log."""


def check(ok, message="DSM ha retornat un format de compte desconegut."):
    if not ok:
        raise DirectoryError(message)


def key(value):
    return unicodedata.normalize("NFC", value).casefold()


def name(value):
    check(
        isinstance(value, str)
        and value.strip() == value
        and value not in ("", ".", "..")
        and not value.startswith("-")
        and len(value) <= 128
        and len(value.encode("utf-8")) <= 256
        and not any(
            c in "/\\:[]\ufffd" or unicodedata.category(c) in ("Cc", "Cf") for c in value
        )
    )
    return value


def synouser(*args):
    result = subprocess.run(
        [SYNOUSER, *args],
        env={"PATH": "/usr/syno/sbin:/usr/syno/bin:/usr/bin:/bin", "LC_ALL": "C"},
        stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE,
        stderr=subprocess.DEVNULL,
        timeout=20,
        check=True,
    )
    check(len(result.stdout) <= LIMIT)
    return result.stdout.decode("utf-8")


def parse_record(account, text, excluded_groups):
    fields = {}
    groups = []
    group_ids = set()
    for line in text.splitlines():
        field = re.fullmatch(r"\s*([A-Za-z ]+?)\s*:\s*\[(.*)\]\s*", line)
        if field:
            k = field[1].casefold()
            check(k not in fields)
            fields[k] = field[2]
            continue
        group = re.fullmatch(r"\s*\(\s*(\d+)\s*\)\s+(.+?)\s*", line)
        if group:
            gid = int(group[1])
            check(gid not in group_ids)
            group_ids.add(gid)
            groups.append(name(group[2]))
    check(fields.get("user name") == account and fields.get("user type"))
    if fields["user type"] != "AUTH_LOCAL":
        return None
    check(fields.get("user uid", "").isdecimal())
    uid = int(fields["user uid"])
    if not 1026 <= uid <= 20000:
        return None
    expired = fields.get("expired", "").lower()
    check(expired in ("true", "false", "0", "1"))
    if expired in ("true", "1"):
        return None
    check(fields.get("member of", "").isdecimal() and len(groups) == int(fields["member of"]))
    check(fields.get("primary gid", "").isdecimal() and "user mail" in fields)
    if (
        not groups
        or 101 in group_ids
        or int(fields["primary gid"]) == 101
        or any(key(g) in excluded_groups for g in groups)
    ):
        return None
    return {"uid": uid, "name": account, "email": fields["user mail"].strip(), "groups": groups}


def collect(config):
    nas = config["nas"]
    options = nas["directory"]
    check(
        config["mode"] == "synology"
        and options["file"] == "/run/synotransfer/" + FILENAME
        and nas["passwordFile"] == "/run/synotransfer/nas.key",
        "Revisa les rutes de nas.directory i nas.passwordFile.",
    )
    for k in ("excludeUsers", "excludeGroups", "publishGroups"):
        check(isinstance(options.get(k, []), list))
        for value in options.get(k, []):
            name(value)
    excluded = {"admin", "guest", key(name(nas["service"]))}
    excluded.update(key(u) for u in options.get("excludeUsers", []))
    excluded.update(key(u) for u, m in config["team"].items() if m.get("disabled"))
    groups = {"administrators"} | {key(g) for g in options.get("excludeGroups", [])}
    accounts = []
    seen = set()
    uids = set()
    started = time.monotonic()
    generated = datetime.now(timezone.utc).isoformat(timespec="seconds")
    # DSM releases differ in the human-readable headings, padding and
    # numbering used by synouser --enum. Read only the account name and UID
    # from the host's structured account list. DSM must confirm both.
    for local in pwd.getpwall():
        if not 1026 <= local.pw_uid <= 20000:
            continue
        account = name(local.pw_name)
        check(key(account) not in seen, "Hi ha noms de compte duplicats.")
        seen.add(key(account))
        if key(account) in excluded:
            continue
        check(time.monotonic() - started < 600, "S’ha esgotat el temps per llegir els comptes.")
        record = parse_record(account, synouser("--get", account), groups)
        if record:
            check(record["uid"] == local.pw_uid, "L’identificador del compte ha canviat durant la lectura.")
            check(record["uid"] not in uids, "Hi ha identificadors locals duplicats.")
            uids.add(record["uid"])
            accounts.append(record)
    check(seen, "DSM no ha retornat cap compte local.")
    return {"version": 1, "generatedAt": generated, "users": accounts}


def atomic_write(path, data, owner):
    check(len(data) <= LIMIT, "El directori supera els 8 MiB.")
    check(not path.is_symlink() and (not path.exists() or path.is_file()), "Destinació no vàlida.")
    temporary = None
    try:
        with tempfile.NamedTemporaryFile(dir=path.parent, prefix=".dsm-", delete=False) as f:
            temporary = f.name
            os.fchmod(f.fileno(), 0o600)
            if os.geteuid() == 0:
                os.fchown(f.fileno(), owner.st_uid, owner.st_gid)
            f.write(data)
            f.flush()
            os.fsync(f.fileno())
        os.replace(temporary, path)
        temporary = None
    finally:
        if temporary is not None:
            os.unlink(temporary)


def export(config_path, check_only=False):
    parent = config_path.parent.lstat()
    owner = config_path.lstat()
    check(
        stat.S_ISDIR(parent.st_mode)
        and stat.S_ISREG(owner.st_mode)
        and not (owner.st_mode | parent.st_mode) & 0o077
        and owner.st_uid == parent.st_uid
        and owner.st_size <= LIMIT,
        "Comprova el propietari i els permisos de la configuració privada.",
    )
    config = json.loads(config_path.read_bytes())
    directory = collect(config)
    users = directory["users"]
    admins = sum(config["team"].get(u["name"], {}).get("admin") is True for u in users)
    if check_only:
        check(admins, "Cap administrador de SynoTransfer compleix els requisits. Revisa l’equip.")
    else:
        data = (json.dumps(directory, ensure_ascii=False, separators=(",", ":")) + "\n").encode()
        atomic_write(config_path.with_name(FILENAME), data, owner)
    print("Comptes candidats", len(users), "· Administradors de SynoTransfer", admins)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("config", type=Path)
    parser.add_argument("--check", action="store_true", help="Read DSM and report counts only.")
    args = parser.parse_args()
    try:
        export(args.config, args.check)
    except DirectoryError as e:
        print(str(e), file=sys.stderr)
        return 1
    except (OSError, KeyError, TypeError, ValueError, AttributeError, subprocess.SubprocessError):
        print("No s’ha pogut llegir el directori de DSM o el fitxer de configuració.", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
