"""Run against scripts/sandbox.py only. Do not configure production endpoints."""

import base64
import hashlib
import hmac
from http.cookiejar import CookieJar
import io
import json
from pathlib import Path
import secrets
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
import zipfile

CHUNK = 4 * 1024 * 1024


def digest(b):
    return hashlib.sha256(b).hexdigest()


def totp(secret):
    data = (int(time.time()) // 30).to_bytes(8, "big")
    mac = hmac.new(base64.b32decode(secret), data, hashlib.sha1).digest()
    off = mac[-1] & 15
    return str((int.from_bytes(mac[off : off + 4], "big") & 0x7FFFFFFF) % 1000000).zfill(6)


class Browser:
    def __init__(self, base):
        assert base.startswith("http://127.0.0.1:")
        self.base = base
        self.jar = CookieJar()
        self.browser = urllib.request.build_opener(
            urllib.request.ProxyHandler({}), urllib.request.HTTPCookieProcessor(self.jar)
        )

    def call(self, endpoint, data=None, method=None, expect=200, headers=None, raw=False):
        meta = {"Origin": self.base, "X-ST": "1"}
        if data is not None and not isinstance(data, bytes):
            data = json.dumps(data).encode()
            meta["Content-Type"] = "application/json"
        meta.update(headers or {})
        req = urllib.request.Request(self.base + endpoint, data=data, method=method, headers=meta)
        try:
            result = self.browser.open(req, timeout=60)
        except urllib.error.HTTPError as error:
            result = error
        with result:
            payload = result.read()
            if result.status != expect:
                # Do not log request data, response bodies, or link tokens.
                key = ""
                try:
                    key = json.loads(payload).get("error", "")
                except (ValueError, AttributeError):
                    pass
                raise AssertionError(
                    (req.get_method(), endpoint.split("?")[0], result.status, expect, key)
                )
            if raw:
                return payload, result.headers
            if payload and result.headers.get_content_type() == "application/json":
                return json.loads(payload)
            return {}

    def sign_in(self, folder, name):
        reply = self.call(
            "/api/login", {"user": name, "password": (folder / (name + ".key")).read_text().strip()}
        )
        file = folder / (name + ".totp.key")
        if reply["enroll"]:
            assert "secret" not in reply and "qr" not in reply
            step = {"challenge": reply["challenge"], "code": "AAAA-AAAA-AAAA-AAAA"}
            self.call("/api/enroll", step, expect=401)
            step["code"] = (folder / (name + ".enroll.key")).read_text().strip()
            file.write_text(self.call("/api/enroll", step)["secret"])
            file.chmod(0o600)
        for i in range(2):
            try:
                self.call(
                    "/api/factor", {"challenge": reply["challenge"], "code": totp(file.read_text())}
                )
                return self.call("/api/me")
            except AssertionError as error:
                if i or "used_code" not in str(error):
                    raise
                time.sleep(31 - int(time.time()) % 30)

    def visit(self, link, **params):
        return self.call(
            "/api/access",
            {"id": link["id"], "secret": urllib.parse.urlsplit(link["url"]).fragment, **params},
        )


def options(me, title, **extra):
    return dict(
        {
            "title": title,
            "language": "ca",
            "protection": "open",
            "days": 7,
            "brand": me["settings"]["brand"],
            "automatic": True,
            "includeNew": True,
            "maxFiles": 80,
            "maxBatch": 100_000_000,
            "maxFile": 90_000_000,
        },
        **extra,
    )


def create(person, me, kind, opts, password="", expect=200):
    return person.call(
        "/api/links",
        dict(kind=kind, options=opts, password=password, settingsRevision=me["settingsRevision"]),
        expect=expect,
    )


def batch(person, prefix, items, expect=200):
    key = secrets.token_hex(16)
    data = {
        "key": key,
        "fields": {},
        "files": [{"name": k, "size": len(v), "fingerprint": digest(v)} for k, v in items.items()],
    }
    result = person.call(prefix + "/batches", data, expect=expect)
    if expect != 200:
        return
    duplicate = person.call(prefix + "/batches", data)
    assert duplicate["id"] == result["id"]
    return {f["name"]: f for f in result["files"]}


def chunk(person, prefix, f, pos, b, expect=204, checksum=None):
    checksum = checksum or base64.b64encode(hashlib.sha256(b).digest()).decode()
    return person.call(
        prefix + "/uploads/" + f["id"],
        b,
        method="PATCH",
        headers={
            "Content-Type": "application/offset+octet-stream",
            "Tus-Resumable": "1.0.0",
            "Upload-Offset": str(pos),
            "Upload-Checksum": "sha256 " + checksum,
        },
        expect=expect,
    )


def wait_files(person, prefix, states, timeout=30):
    end = time.time() + timeout
    while time.time() < end:
        files = person.call(prefix + "/files")["files"]
        if sorted([f["state"] for f in files]) == sorted(states):
            return files
        time.sleep(0.18)
    raise AssertionError(("states", states, [(f["state"], f["reason"]) for f in files]))


def test_send(admin, me, public):
    items = {
        "escena 1/àudio.bin": secrets.token_bytes(CHUNK + 75),
        "escena 2/àudio.bin": b"test",
        "buit.txt": b"",
    }
    link = create(
        admin,
        me,
        "send",
        options(me, "Prova de continuïtat", expected=3, protection="password", maxUses=1),
        password="example-only-password",
    )
    assert link["state"] == "draft" and "url" not in link
    route = "/api/links/" + link["id"]
    files = batch(admin, route, items)
    admin.call(route + "/manage", {"action": "publish", "revision": 1}, expect=409)
    large = files["escena 1/àudio.bin"]
    content = items[large["name"]]
    chunk(admin, route, large, 0, content[:CHUNK], expect=460, checksum="not-a-checksum")
    chunk(admin, route, large, 0, content[:CHUNK])
    chunk(admin, route, large, 0, content[:CHUNK], expect=409)
    url = route + "/uploads/" + large["id"]
    _, headers = admin.call(url, method="HEAD", raw=True)
    assert int(headers["Upload-Offset"]) == CHUNK
    assert admin.call(url + "/prefix?from=0")["hashes"] == [digest(content[:CHUNK])]
    chunk(admin, route, large, CHUNK, content[CHUNK:])
    chunk(admin, route, files["escena 2/àudio.bin"], 0, b"test")
    stored = wait_files(admin, route, ["ready"] * 3)
    assert all(f["receipt"] and digest(items[f["name"]]) == f["digest"] for f in stored)
    link = admin.call(route + "/manage", {"action": "publish", "revision": 1})
    c = Browser(public)
    assert c.visit(link)["requires"] == "password"
    assert c.visit(link, password="example-only-password")["ok"]
    p = "/api/l/" + link["id"]
    view = c.call(p + "/view")
    assert len(view["files"]) == 3
    d = next(v for v in view["files"] if v["id"] == large["id"])
    down = p + "/download/" + d["id"] + "?v=" + d["stamp"]
    c.call(down, method="HEAD")
    assert admin.call(route)["link"]["uses"] == 0
    data, _ = c.call(down, headers={"Range": "bytes=4194301-4194308"}, expect=206, raw=True)
    assert data == content[4194301:4194309]
    c.call(down, headers={"Range": "bytes=9999999-"}, expect=416)
    data, _ = c.call(down, raw=True)
    assert data == content
    archive, _ = c.call(p + "/download/all?v=" + view["zipStamp"], raw=True)
    with zipfile.ZipFile(io.BytesIO(archive)) as z:
        assert {k: z.read(k) for k in z.namelist()} == items
    other = Browser(public)
    other.visit(link, password="example-only-password")
    other.call(down, expect=410)
    admin.call(route + "/manage", {"action": "revoke", "revision": link["revision"]})
    c.call(down, expect=410)
    print(
        "OK send · hash, offset, resume, zero bytes, ZIP, ranges, password, quota, revoke",
        flush=True,
    )


def test_request(admin, me, public, folder):
    link = create(admin, me, "request", options(me, "Materials", destination="/Studio/Projecte"))
    p = "/api/l/" + link["id"]
    admin.call("/api/logout", {})
    one = Browser(public)
    two = Browser(public)
    one.visit(link)
    two.visit(link)
    assert "destination" not in one.call(p + "/view")
    batch(one, p, {"../outside": b"a"}, expect=400)
    batch(one, p, {"a": b"a", "A": b"b"}, expect=409)
    data = {"A/foto.jpg": b"one", "B/foto.jpg": b"two"}
    fs = batch(one, p, data)
    f = fs["A/foto.jpg"]
    two.call(p + "/uploads/" + f["id"], method="HEAD", expect=404)
    chunk(one, p, f, 0, data[f["name"]])
    first = wait_files(one, p, ["saved", "uploading"])
    assert two.call(p + "/files")["files"] == []
    chunk(one, p, fs["B/foto.jpg"], 0, b"two")
    saved = wait_files(one, p, ["saved", "saved"])
    assert all(row["receipt"] for row in saved)
    assert first[0]["receipt"] == next(
        row["receipt"] for row in saved if row["name"] == first[0]["name"]
    )
    dest = folder / "sandbox" / "Studio" / "Projecte" / ("ST-" + f["batch"])
    assert all((dest / k).read_bytes() == v for k, v in data.items())
    print(
        "OK request · separate visitors, logout, progressive delivery, nested same names",
        flush=True,
    )


def main():
    folder = Path(sys.argv[1]).resolve()
    cfg = json.loads((folder / "config.local.json").read_text())
    assert cfg["mode"] == "sandbox"
    admin = Browser(cfg["panelURL"])
    reader = Browser(cfg["panelURL"])
    public = cfg["publicURL"]
    meta = admin.sign_in(folder, "admin")
    member = reader.sign_in(folder, "reader")
    reader.call("/api/admin", expect=403)
    Browser(public).call("/api/admin", expect=404)
    admin.call("/api/logout", {}, headers={"Origin": "http://example.invalid"}, expect=403)
    create(
        reader,
        member,
        "request",
        options(member, "denied", destination="/Studio/Projecte"),
        expect=403,
    )
    create(
        admin,
        meta,
        "request",
        options(meta, "denied", destination="/Studio/SenseServei"),
        expect=403,
    )
    names = reader.call("/api/nas?path=%2FStudio")["nodes"]
    assert "Privada" not in [n["name"] for n in names]
    print("OK team · MFA, origins, restricted routes, ACL intersection", flush=True)
    test_send(admin, meta, public)
    test_request(admin, meta, public, folder)


if __name__ == "__main__":
    main()
