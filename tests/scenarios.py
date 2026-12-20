"""Exercise policy, revision and visitor isolation with local fictitious data."""

import json
import os
from pathlib import Path
import re
import secrets
import sys
import time
from urllib.parse import urlsplit

from flows import Browser, batch, chunk, create, digest, options, wait_files


def guest(public, link):
    browser = Browser(public)
    assert browser.visit(link)["ok"]
    return browser, "/api/l/" + link["id"]


def matrix(admin, me, public, folder):
    name = "versions-" + secrets.token_hex(5)
    root = folder / "sandbox" / "Studio" / name
    root.mkdir(mode=0o700)
    original = root / "pressupost.txt"
    original.write_bytes(b"version 1")
    entries = []
    for auto in (True, False):
        for include in (True, False):
            opts = options(
                me, "Versions", sources=["/Studio/" + name], automatic=auto, includeNew=include
            )
            link = create(admin, me, "share", opts)
            b, p = guest(public, link)
            rows = b.call(p + "/view")["files"]
            assert len(rows) == 1
            old = rows[0]
            prev = p + "/download/" + old["id"] + "?v=" + old["stamp"]
            data, headers = b.call(prev, headers={"Range": "bytes=0-3"}, raw=True, expect=206)
            assert data == b"vers"
            entries.append((auto, include, b, p, "/api/links/" + link["id"], prev, headers["ETag"]))

    def modify(version):
        earlier = original.stat().st_mtime_ns
        original.write_bytes(("version " + str(version)).encode())
        os.utime(original, ns=(earlier, earlier + 2_000_000_000))

    modify(2)
    (root / "annex.txt").write_bytes(b"attachment")
    for auto, include, b, p, route, prev, etag in entries:
        docs = b.call(p + "/view")["files"]
        assert len(docs) == (1 + include if auto else 0)
        if auto:
            b.call(prev, expect=412, headers={"Range": "bytes=4-", "If-Range": etag})
        else:
            changes = admin.call(route + "/changes")["changes"]
            assert len(changes) == 1 + include
            assert {c["kind"] for c in changes} == (
                {"modified", "new"} if include else {"modified"}
            )
            if include:
                stale = [c["stamp"] for c in changes]
                modify(3)
                admin.call(route + "/approve", {"stamps": stale}, expect=409)
                assert b.call(p + "/view")["files"] == []
                changes = admin.call(route + "/changes")["changes"]
            admin.call(route + "/approve", {"stamps": [c["stamp"] for c in changes]})
        docs = b.call(p + "/view")["files"]
        assert len(docs) == 1 + include
        for item in docs:
            path = root / item["name"].split("/", 1)[1]
            url = p + "/download/" + item["id"] + "?v=" + item["stamp"]
            data, _ = b.call(url, raw=True)
            assert data == path.read_bytes()
            if path == original:
                b.call(url, headers={"Range": "bytes=4-", "If-Range": etag}, expect=412)

    # A new inode at the same path cannot use the old authorization.
    replacement = root / "temp"
    replacement.write_bytes(b"version 4")
    replacement.replace(original)
    for auto, include, b, p, route, prev, etag in entries:
        docs = b.call(p + "/view")["files"]
        assert len(docs) == (1 + int(auto) if include else 0)
        if include and not auto:
            changes = admin.call(route + "/changes")["changes"]
            assert len(changes) == 1 and changes[0]["kind"] == "new"
        link = admin.call(route)["link"]
        admin.call(route + "/manage", {"action": "revoke", "revision": link["revision"]})
    assert original.read_bytes() == b"version 4"
    print(
        "OK originals · four modes, access after approval, obsolete range and approval, replacement"
    )


def request_keys(admin, me, public):
    key = secrets.token_hex(16)
    payload = dict(
        key=key,
        kind="request",
        options=options(me, "Retry", maxUses=1),
        settingsRevision=me["settingsRevision"],
    )
    link = admin.call("/api/links", payload)
    again = admin.call("/api/links", payload)
    assert again["id"] == link["id"] and again["url"] == link["url"]
    payload["options"]["title"] = "Diferent"
    admin.call("/api/links", payload, expect=409)
    b, p = guest(public, link)
    route = "/api/links/" + link["id"]
    edit = {"action": "edit", "revision": link["revision"], "title": "Nou nom"}
    reply = admin.call(route + "/manage", edit)
    admin.call(route + "/manage", edit, expect=409)
    assert b.call(p + "/view")["title"] == "Nou nom"
    data = {
        "key": secrets.token_hex(16),
        "files": [{"name": "a.txt", "size": 1, "fingerprint": digest(b"x")}],
    }
    r = b.call(p + "/batches", data)
    repeated = b.call(p + "/batches", data)
    assert repeated["id"] == r["id"] and r["closed"] and repeated["closed"]
    assert b.call(p + "/view")["form"]["closed"] and b.call(p + "/files")["closed"]
    data["files"][0]["name"] = "b.txt"
    b.call(p + "/batches", data, expect=409)
    batch(b, p, {"b.txt": b"y"}, expect=410)
    chunk(b, p, r["files"][0], 0, b"x")
    saved = wait_files(b, p, ["saved"])[0]
    admin.call(route + "/manage", {"action": "revoke", "revision": reply["revision"]})
    b.call(p + "/view", expect=410)
    assert b.call(p + "/files")["files"][0]["receipt"] == saved["receipt"]
    print("OK idempotency · no duplicate link, batch, stale edits, receipt after closure")


def email_gate(admin, me, public):
    to = "guest-" + secrets.token_hex(8) + "@example.invalid"
    opts = options(
        me, "Accés per correu", protection="email", receipt=True, emails=[to], language="en"
    )
    link = create(admin, me, "request", opts)
    assert Browser(public).visit(link)["requires"] == "email"
    b = Browser(public)
    wrong = b.visit(link, action="code", email="other@example.invalid")
    base = {"id": link["id"], "secret": urlsplit(link["url"]).fragment, "action": "verify"}
    b.call(
        "/api/access",
        {
            **base,
            "challenge": wrong["challenge"],
            "email": "other@example.invalid",
            "code": "000000",
        },
        expect=401,
    )
    issue = b.visit(link, action="code", email=to)
    end = time.time() + 10
    messages = {}
    while time.time() < end and len(messages) < 2:
        for record in admin.call("/api/admin")["mail"][:10]:
            if record["status"] == "captured" and record["kind"] in ("invite", "code"):
                mail = admin.call("/api/admin/mail/" + record["id"])
                if mail["to"] == to:
                    messages[record["kind"]] = mail
        time.sleep(0.1)
    assert link["url"] in messages["invite"]["text"]
    code = re.search(r"\b\d{6}\b", messages["code"]["text"])[0]
    body = {**base, "challenge": issue["challenge"], "email": to, "code": code}
    assert b.call("/api/access", body)["ok"]
    Browser(public).call("/api/access", body, expect=401)
    p = "/api/l/" + link["id"]
    assert b.call(p + "/view")["form"]["verifiedEmail"] == to
    data = batch(b, p, {"valid.txt": b"receipt"})
    chunk(b, p, data["valid.txt"], 0, b"receipt")
    saved = wait_files(b, p, ["saved"])[0]
    deadline = time.time() + 10
    while time.time() < deadline:
        records = admin.call("/api/admin")["mail"]
        if any(
            m["status"] == "captured"
            and m["kind"] == "saved"
            and saved["receipt"] in admin.call("/api/admin/mail/" + m["id"])["text"]
            for m in records[:10]
        ):
            break
        time.sleep(0.25)
    else:
        raise AssertionError("not captured")
    print("OK local outbox · invitation, hidden allowlist, one-time code, verified receipt")


def pending_approval(admin, cfg, folder):
    editor = Browser(cfg["panelURL"])
    info = editor.sign_in(folder, "editor")
    other = Browser(cfg["panelURL"])
    other.sign_in(folder, "publisher")
    title = "Material " + secrets.token_hex(8)
    link = create(editor, info, "request", options(info, title, destination="/Studio/Privada"))
    route = "/api/links/" + link["id"]
    editor.call("/api/disconnect", {})
    editor.call("/api/me", expect=401)
    client, prefix = guest(cfg["publicURL"], link)
    samples = {"first.txt": b"first", "second.txt": b"second"}
    files = batch(client, prefix, samples)
    for name, body in samples.items():
        chunk(client, prefix, files[name], 0, body)
    blocked = wait_files(client, prefix, ["pending", "pending"])
    target = folder / "sandbox/Studio/Privada" / ("ST-" + blocked[0]["batch"])
    assert not target.exists()
    assert all(not f["receipt"] and "destination" not in f for f in blocked)
    first, second = ["/api/admin/resolve/" + f["id"] for f in blocked]
    hidden = other.call("/api/admin")
    assert hidden["restricted"] == 2 and hidden["pending"] == []
    assert link["id"] not in hidden["pendingLinks"]
    assert title not in json.dumps(other.call("/api/events"), ensure_ascii=False)
    other.call(route, expect=404)
    other.call(first, {"action": "approve"}, expect=403)
    other.call("/api/logout", {})
    visible = admin.call("/api/admin")
    assert visible["pendingLinks"][link["id"]] == dict(title=title, destination="/Studio/Privada")
    assert "url" not in admin.call(route)["link"]
    admin.call(route + "/manage", {"action": "revoke", "revision": link["revision"]})
    client.call(prefix + "/view", expect=410)
    admin.call(first, {"action": "approve"})
    wait_files(client, prefix, ["saved", "pending"])
    assert [f.name for f in target.iterdir()] == [blocked[0]["name"]]
    admin.call(first, {"action": "approve"}, expect=409)
    admin.call(second, {"action": "approve"})
    done = wait_files(client, prefix, ["saved", "saved"])
    assert len({f["receipt"] for f in done}) == 2 and all(f["receipt"] for f in done)
    assert {f.name: f.read_bytes() for f in target.iterdir()} == samples
    client.call(prefix + "/view", expect=410)
    print(
        "OK disconnected access, restricted administrator, two independent approvals, retained receipts"
    )


if __name__ == "__main__":
    folder = Path(sys.argv[1]).resolve()
    cfg = json.loads((folder / "config.local.json").read_text())
    assert cfg["mode"] == "sandbox"
    admin = Browser(cfg["panelURL"])
    me = admin.sign_in(folder, "admin")
    assert me["settings"]["provider"] == "capture"
    public = cfg["publicURL"]
    request_keys(admin, me, public)
    matrix(admin, me, public, folder)
    email_gate(admin, me, public)
    pending_approval(admin, cfg, folder)
    admin.call("/api/logout", {})
