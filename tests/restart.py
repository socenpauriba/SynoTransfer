"""Run on a STOPPED, disposable local profile. Kill only the child this test starts."""

import argparse
import base64
from contextlib import contextmanager
import copy
import hashlib
import http.client
import json
import os
from pathlib import Path
import secrets
import signal
import subprocess
import time
from urllib.parse import urlsplit
from urllib.request import Request

from flows import Browser, CHUNK, batch, chunk, create, digest, options, wait_files


@contextmanager
def serve(binary, profile, config):
    assert config["mode"] == "sandbox" and config["private"].startswith("127.0.0.1:")
    assert not config["mail"].get("smtp") and not config["mail"].get("ses")
    temp = profile / ("restart-" + secrets.token_hex(8) + ".local.json")
    with temp.open("x") as stream:
        json.dump(config, stream)
    process = subprocess.Popen([binary, "serve"], env={**os.environ, "ST_CONFIG": str(temp)})
    try:
        # Never try login against a previous instance.
        for _ in range(100):
            if process.poll() is not None:
                raise RuntimeError("could not start isolated process")
            try:
                reply = Browser(config.get("panelURL") or config["publicURL"]).call("/api/bootstrap")
            except OSError:
                time.sleep(0.1)
                continue
            time.sleep(0.2)
            assert process.poll() is None and reply["mode"] == "sandbox"
            break
        else:
            raise TimeoutError("service not ready")
        yield process
    finally:
        if process.poll() is None:
            process.send_signal(signal.SIGTERM)
        process.wait(timeout=20)
        temp.unlink()


def unreplied(browser, endpoint, data, n):
    address = urlsplit(browser.base)
    conn = http.client.HTTPConnection(address.hostname, address.port, timeout=10)
    r = Request(browser.base + endpoint)
    browser.jar.add_cookie_header(r)
    checksum = base64.b64encode(hashlib.sha256(data).digest()).decode()
    conn.request(
        "PATCH",
        endpoint,
        body=data[:n],
        headers={
            "Origin": browser.base,
            "Cookie": r.get_header("Cookie"),
            "X-ST": "1",
            "Content-Length": str(len(data)),
            "Content-Type": "application/offset+octet-stream",
            "Tus-Resumable": "1.0.0",
            "Upload-Offset": "0",
            "Upload-Checksum": "sha256 " + checksum,
        },
    )
    return conn


def restart(binary, profile):
    cfg = json.loads((profile / "config.local.json").read_text())
    panel, public = cfg["panelURL"], cfg["publicURL"]
    owner, guest = Browser(panel), Browser(public)
    admin, other = Browser(panel), Browser(panel)
    with serve(binary, profile, cfg) as proc:
        me = owner.sign_in(profile, "editor")
        admin.sign_in(profile, "admin")
        other.sign_in(profile, "publisher")
        link = create(owner, me, "request", options(me, "Represa", destination="/Studio/Privada"))
        route = "/api/l/" + link["id"]
        guest.visit(link)
        items = {
            "A/resultat.bin": secrets.token_bytes(CHUNK + 193),
            "B/resultat.bin": b"Done",
            "C.txt": b"Hold",
        }
        rows = batch(guest, route, items)
        chunk(guest, route, rows["B/resultat.bin"], 0, b"Done")
        initial = wait_files(guest, route, ["saved", "uploading", "uploading"])
        receipt = next(f["receipt"] for f in initial if f["state"] == "saved")
        assert receipt
        row = rows["A/resultat.bin"]
        endpoint = route + "/uploads/" + row["id"]
        block = items[row["name"]][:CHUNK]
        # Cut the TCP connection partway into a PATCH. No offset may be committed.
        unreplied(guest, endpoint, block, 101133).close()
        time.sleep(0.15)
        assert guest.call(endpoint, method="HEAD", raw=True)[1]["Upload-Offset"] == "0"
        # Deliberately never read the response to the next full PATCH.
        pending = unreplied(guest, endpoint, block, len(block))
        try:
            for _ in range(100):
                head = guest.call(endpoint, method="HEAD", raw=True)[1]
                if int(head["Upload-Offset"]) == CHUNK:
                    break
                time.sleep(0.05)
            else:
                raise AssertionError("offset not committed")
        finally:
            pending.close()
        proc.kill()
        proc.wait(timeout=10)

    restricted = copy.deepcopy(cfg)
    restricted["sandboxACL"]["editor"]["/Studio/Privada"] = "r"
    with serve(binary, profile, restricted):
        offset = int(guest.call(endpoint, method="HEAD", raw=True)[1]["Upload-Offset"])
        assert offset == CHUNK
        assert guest.call(endpoint + "/prefix?from=0")["hashes"] == [digest(block)]
        before = owner.call("/api/links/" + link["id"])
        owner.call("/api/logout", {})
        chunk(guest, route, row, offset, items[row["name"]][offset:])
        chunk(guest, route, rows["C.txt"], 0, b"Hold")
        waiting = wait_files(guest, route, ["pending", "pending", "saved"])
        assert [f["receipt"] for f in waiting if f["state"] == "saved"] == [receipt]
        folder = profile / "sandbox" / "Studio" / "Privada" / ("ST-" + row["batch"])
        assert sorted(str(p.relative_to(folder)) for p in folder.rglob("*") if p.is_file()) == [
            "B/resultat.bin"
        ]
        admin_route = "/api/admin/resolve/" + row["id"]
        other.call(admin_route, {"action": "approve"}, expect=403)
        other.call("/api/links/" + link["id"], expect=404)
        admin.call(
            "/api/links/" + link["id"] + "/manage",
            {"revision": before["link"]["revision"], "action": "revoke"},
        )
        admin.call(admin_route, {"action": "approve"})
        saved = wait_files(guest, route, ["saved", "saved", "pending"])
        assert (folder / row["name"]).read_bytes() == items[row["name"]]
        assert not (folder / "C.txt").exists()
        assert next(f["receipt"] for f in saved if f["name"] == "B/resultat.bin") == receipt
        assert len({f["receipt"] for f in saved if f["state"] == "saved"}) == 2
        guest.call(route + "/view", expect=410)
        admin.call(admin_route, {"action": "approve"}, expect=409)
        print(
            "OK interrupted TCP, lost response, hard restart, prefix, unchanged receipt, grant loss, scoped approval"
        )


if __name__ == "__main__":
    os.umask(0o077)
    parser = argparse.ArgumentParser()
    parser.add_argument("profile", type=Path)
    parser.add_argument("--binary", default="./synotransfer")
    args = parser.parse_args()
    restart(args.binary, args.profile.resolve())
