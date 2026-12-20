"""Assaig de File Station limitat al compte temporal de SynoTransfer."""

import argparse
import getpass
import hashlib
import http.client
import json
import os
import re
import secrets
import ssl
import subprocess
import sys
import tempfile
import time
import warnings
from concurrent.futures import ThreadPoolExecutor
from contextlib import closing
from http.cookies import CookieError, SimpleCookie
from pathlib import Path
from urllib.parse import urlencode

from . import syno_info as info

ACCOUNT = "example_transfer_test"
FILE = "mostra.bin"
FIELDS = ["size", "time", "perm", "type"]
LOCAL = Path(__file__).resolve().parents[1] / ".local"
RANGES = {
    "begin": ("0-1023", "0-1023"),
    "middle": ("1024-2047", "1024-2047"),
    "end": ("2048-", "2048-4095"),
    "suffix": ("-256", "3840-4095"),
    "outside": ("4096-", "*"),
    "current": ("0-1023", "0-1023"),
    "different": ("0-1023", "0-1023"),
}
ACTIONS = {
    "login": ("SYNO.API.Auth", 6),
    "logout": ("SYNO.API.Auth", 6),
    "get": ("SYNO.FileStation.Info", 2),
    "getinfo": ("SYNO.FileStation.List", 2),
    "list": ("SYNO.FileStation.List", 2),
    "write": ("SYNO.FileStation.CheckPermission", 3),
    "create": ("SYNO.FileStation.CreateFolder", 2),
    "upload": ("SYNO.FileStation.Upload", 2),
    "download": ("SYNO.FileStation.Download", 2),
}
# Només es poden publicar aquests noms de camp, mai els valors de la resposta.
SCHEMA = {
    "name": None, "path": None, "isdir": None,
    "additional": {
        "size": None, "type": None,
        "time": dict.fromkeys(("atime", "mtime", "ctime", "crtime")),
        "perm": {
            "posix": None, "is_acl_mode": None,
            "acl": dict.fromkeys(("read", "write", "append", "del", "exec")),
        },
    },
}


class DSMError(info.ProbeError):
    def __init__(self, code):
        self.code = code if type(code) is int and 0 <= code <= 99999 else None
        super().__init__(f"Error DSM {self.code}." if self.code is not None else "Error de DSM sense codi.")


class HTTPStatusError(info.ProbeError):
    def __init__(self, status):
        self.status = status
        super().__init__(f"Resposta HTTP {status}.")


def shape(obj, allowed=SCHEMA):
    if allowed is None or not isinstance(obj, dict):
        return {str: "string", int: "integer", float: "number", bool: "boolean",
                dict: "object", list: "array", type(None): "null"}.get(type(obj), "unknown")
    return {key: shape(obj[key], rule) for key, rule in allowed.items() if key in obj}


def check_catalog(result, write, upload_version=2, recheck=False):
    for method, (api, version) in ACTIONS.items():
        if not write and method not in ("login", "get", "getinfo", "logout") and not (
                recheck and method in ("download", "list")):
            continue
        if method == "upload":
            version = upload_version
        row = result["announced"].get(api, {})
        if (row.get("path") != "entry.cgi"
                or not row["minVersion"] <= version <= row["maxVersion"]
                or (api != "SYNO.API.Auth" and row.get("requestFormat") != "JSON")):
            raise info.ProbeError(f"El catàleg no confirma el perfil necessari per a {method}.")


def keychain_password(ip, name, port):
    if sys.platform != "darwin":
        raise info.ProbeError("Aquesta opció necessita el Clauer de macOS.")
    service = f"org.synotransfer.lab/{name}:{port}/{ip}"
    try:
        result = subprocess.run(
            ["/usr/bin/security", "find-generic-password", "-s", service, "-a", ACCOUNT, "-w"],
            stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
            timeout=30, check=False,
        )
    except (OSError, subprocess.TimeoutExpired):
        raise info.ProbeError("El Clauer no ha completat la consulta.") from None
    if result.returncode != 0:
        raise info.ProbeError("El Clauer no ha lliurat la clau per a aquest compte i aquesta destinació.")
    try:
        value = result.stdout.removesuffix(b"\n").decode("utf-8")
    except UnicodeError:
        raise info.ProbeError("El Clauer ha retornat un format inesperat.") from None
    if not value or any(char in value for char in "\x00\r\n"):
        raise info.ProbeError("Cal revisar l’entrada de laboratori del Clauer.")
    return value


def multipart(fields, content):
    boundary = "SynoTransfer" + secrets.token_hex(16)
    parts = []
    for key, value in fields.items():
        parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="{key}"\r\n'
                     f'\r\n{value}\r\n'.encode("utf-8"))
    parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="{FILE}"'
                 '\r\nContent-Type: application/octet-stream\r\n\r\n'.encode("ascii"))
    parts.extend((content, f"\r\n--{boundary}--\r\n".encode("ascii")))
    return f"multipart/form-data; boundary={boundary}", b"".join(parts)


class Session:
    def __init__(self, ip, name, port, context, upload_version=2):
        self.ip, self.name, self.port = ip, name, port
        self.context = context
        self.upload_version = upload_version
        self.auth = {}
        self.details = {}
        self.last_exchange = {}
        self.etag = None

    def call(self, method, params, content=None, *, partial=False, post_read=False):
        api, version = ACTIONS[method]
        if method == "upload":
            version = self.upload_version
        self.last_exchange = {"method": method}
        fields = {"api": api, "version": version, "method": method}
        headers = {"Connection": "close"}
        if partial:
            if partial is True:
                partial = "middle"
            if method != "download" or partial not in RANGES:
                raise info.ProbeError("Rang fora d’una baixada.")
            requested, expected = RANGES[partial]
            headers.update({"Range": "bytes=" + requested, "Accept-Encoding": "identity"})
            if partial == "current":
                if not self.etag:
                    raise info.ProbeError("Falta un ETag fort per a If-Range.")
                headers["If-Range"] = self.etag
            elif partial == "different":
                headers["If-Range"] = '"synotransfer-other-' + secrets.token_hex(8) + '"'
        if method != "login":
            if not self.auth:
                raise info.ProbeError("No hi ha cap sessió de laboratori.")
            headers["Cookie"] = "id=" + self.auth["id"]
            if "SynoToken" in self.auth:
                headers["X-SYNO-TOKEN"] = self.auth["SynoToken"]
        if method == "upload":
            # El multipart de la guia v2 porta el camí en text i el fitxer al final.
            fields.update(params)
            mime, payload = multipart(fields, content)
        else:
            if api == "SYNO.API.Auth":
                fields.update(params)
            else:
                fields.update({key: json.dumps(value, separators=(",", ":"))
                               for key, value in params.items()})
            mime = "application/x-www-form-urlencoded"
            payload = urlencode(fields).encode("ascii")

        verb, target = "POST", "/webapi/entry.cgi"
        if post_read and method != "getinfo":
            raise info.ProbeError("La comparació del transport es limita a les metadades.")
        if method in ("get", "getinfo", "list", "download") and not post_read:
            # Només rutes sintètiques de l’assaig. La sessió viatja a les capçaleres.
            verb = "GET"
            target += "?" + payload.decode("ascii")
            payload = None
        else:
            headers["Content-Type"] = mime
        cookie_id = None
        timeout = 45 if method == "upload" else 8
        with closing(info.LocalHTTPS(self.ip, self.name, self.port, self.context, timeout=timeout)) as http:
            http.request(verb, target, body=payload, headers=headers)
            with http.getresponse() as response:
                status = response.status
                self.last_exchange["http"] = status
                mime = response.headers.get_content_type()
                self.last_exchange["mime"] = mime if mime in (
                    "application/json", "application/octet-stream", "text/plain", "text/html"
                ) else "other"
                if partial and status == 416:
                    return b"", {"http": status, "content_range_ok":
                                 response.getheader("Content-Range") == "bytes */4096"}
                if status != 200 and not (partial and status == 206) and not (
                        method == "upload" and status in (400, 409)):
                    raise HTTPStatusError(status)
                if method == "login":
                    for header in response.headers.get_all("Set-Cookie", []):
                        cookies = SimpleCookie()
                        try:
                            cookies.load(header)
                        except CookieError:
                            continue
                        if "id" in cookies:
                            cookie_id = cookies["id"].value
                raw = response.read(info.MAX_BODY + 1)
                self.last_exchange["size"] = len(raw)
                if len(raw) > info.MAX_BODY:
                    raise info.ProbeError("Resposta massa gran per a la prova.")
                if method == "download" and response.headers.get_content_type() == "application/octet-stream":
                    if partial:
                        return raw, {
                            "http": status,
                            "content_range_ok": response.getheader("Content-Range") == f"bytes {expected}/4096",
                            "bytes": len(raw),
                            "accept_ranges": response.getheader("Accept-Ranges") == "bytes",
                            "etag": bool(response.getheader("ETag")),
                            "last_modified": bool(response.getheader("Last-Modified")),
                        }
                    etag = response.getheader("ETag", "")
                    self.etag = etag if re.fullmatch(r'"[!#-~]{1,256}"', etag) else None
                    return raw

        try:
            obj = json.loads(raw.decode("utf-8"))
        except (ValueError, RecursionError):
            if status != 200:
                raise HTTPStatusError(status) from None
            raise info.ProbeError("Resposta inesperada de DSM.") from None
        if not isinstance(obj, dict) or obj.get("success") is not True:
            error = obj.get("error") if isinstance(obj, dict) else None
            exc = DSMError(error.get("code") if isinstance(error, dict) else None)
            exc.status = status
            raise exc
        if status != 200:
            raise HTTPStatusError(status)
        data = obj.get("data", {})
        if not isinstance(data, dict):
            raise info.ProbeError("Estructura de resposta desconeguda.")
        if method == "download":
            raise info.ProbeError("La baixada no ha retornat el fitxer binari.")
        if method == "login":
            self.details = {"cookie": bool(cookie_id), "sid": bool(data.get("sid")),
                            "csrf": bool(data.get("synotoken"))}
            if cookie_id:
                data["sid"] = cookie_id
        return data

    def login(self, password, otp):
        fields = {"account": ACCOUNT, "passwd": password, "session": "FileStation",
                  "format": "cookie", "enable_syno_token": "yes"}
        if otp:
            fields["otp_code"] = otp
        data = self.call("login", fields)
        sid = data.get("sid")
        if not isinstance(sid, str) or not re.fullmatch(r"[A-Za-z0-9._~+/=-]{1,2048}", sid):
            raise info.ProbeError("La resposta no inclou l’identificador de sessió.")
        self.auth["id"] = sid
        if data.get("synotoken"):
            token = data["synotoken"]
            if not isinstance(token, str) or not re.fullmatch(r"[A-Za-z0-9._~+/=-]{1,2048}", token):
                raise info.ProbeError("Format de testimoni de sessió inesperat.")
            self.auth["SynoToken"] = token

    def logout(self):
        try:
            self.call("logout", {"session": "FileStation"})
        finally:
            self.auth.clear()


def single(data, key, path, is_dir):
    rows = data.get(key)
    if not isinstance(rows, list) or len(rows) != 1 or not isinstance(rows[0], dict):
        raise info.ProbeError("La resposta no identifica un únic element.")
    entry = rows[0]
    accepted = {path}
    if path == "/home" or path.startswith("/home/"):
        accepted.add(f"/homes/{ACCOUNT}" + path[5:])
    if entry.get("path") not in accepted or entry.get("isdir") is not is_dir:
        raise info.ProbeError("La ruta o el tipus no coincideixen amb els de la prova.")
    return entry


def confirmed_conflict(report):
    """Un codi de DSM i un estat HTTP pertanyen a espais diferents."""
    code = report.get("duplicate_error")
    conflict = code in (414, 1805) or (code is None and report.get("duplicate_http") == 409)
    return report.get("sample_preserved") is True and conflict


def send_sample(session, folder, data):
    """Un client per pujada, amb la mateixa sessió activa i una connexió pròpia."""
    client = Session(session.ip, session.name, session.port, session.context, session.upload_version)
    client.auth = session.auth.copy()
    start = time.monotonic()
    try:
        client.call("upload", {"path": folder, "create_parents": "false"}, data)
        outcome = {"accepted": True, "http": 200}
    except DSMError as exc:
        outcome = {"accepted": False, "dsm": exc.code, "http": getattr(exc, "status", 200)}
    except HTTPStatusError as exc:
        outcome = {"accepted": False, "http": exc.status}
    except (info.ProbeError, OSError, http.client.HTTPException) as exc:
        outcome = {"accepted": False, "uncertain": type(exc).__name__}
    finally:
        client.auth.clear()
    end = time.monotonic()
    outcome["ms"] = round((end - start) * 1000)
    return outcome, (start, end)


SLOTS = ("aportacio-a", "aportacio-b")


def verify_separate(session, report, folder, hashes):
    report["phase"] = "separate_check"
    if set(hashes) != set(SLOTS) or hashes[SLOTS[0]] == hashes[SLOTS[1]]:
        raise info.ProbeError("Les dues aportacions necessiten resums independents.")
    verified = report["verified_deliveries"] = []
    for slot in SLOTS:
        target = folder + "/" + slot
        path = target + "/" + FILE
        page = session.call("list", {"folder_path": target, "limit": 2, "offset": 0, "additional": FIELDS})
        item = single(page, "files", path, False)
        if (page.get("total") != 1 or item.get("name") != FILE
                or not isinstance(item.get("additional"), dict) or item["additional"].get("size") != 4096):
            raise info.ProbeError("S’esperava un únic fitxer de 4 KiB per aportació.")
        data = session.call("download", {"path": [path], "mode": "download"})
        if len(data) != 4096 or hashlib.sha256(data).hexdigest() != hashes[slot]:
            raise info.ProbeError("El resum no correspon a l’aportació.")
        verified.append(slot)
    report["isolated"] = True


def separate_uploads(session, report, folder):
    report["phase"] = "separate_setup"
    for slot in SLOTS:
        target = folder + "/" + slot
        new = session.call("create", {"folder_path": [folder], "name": [slot], "force_parent": False})
        single(new, "folders", target, True)
        empty = session.call("list", {"folder_path": target, "limit": 2, "offset": 0})
        if empty.get("total") != 0 or empty.get("files") != []:
            raise info.ProbeError("Una carpeta d’aportació no està buida.")
        session.call("write", {"path": target, "filename": FILE, "create_only": True})

    report["phase"] = "separate_uploads"
    samples = {slot: secrets.token_bytes(4096) for slot in SLOTS}
    hashes = {k: hashlib.sha256(data).hexdigest() for k, data in samples.items()}
    report["delivery_sha256"] = hashes
    with ThreadPoolExecutor(max_workers=2) as pool:
        jobs = [pool.submit(send_sample, session, folder + "/" + slot, samples[slot]) for slot in SLOTS]
        results, intervals = zip(*(job.result() for job in jobs))
    report["deliveries"] = results
    report["client_overlap"] = max(t[0] for t in intervals) < min(t[1] for t in intervals)
    verify_separate(session, report, folder, hashes)
    if not all(item["accepted"] for item in results) or not report["client_overlap"]:
        raise info.ProbeError("Els bytes coincideixen però falta confirmar les dues respostes simultànies.")


def exercise(session, report, root, write, separate=False):
    if root not in ("/home", "/TransferTestArea"):
        raise info.ProbeError("La carpeta no correspon al laboratori.")
    report["phase"] = "getinfo"
    data = session.call("getinfo", {"path": [root], "additional": FIELDS})
    report["directory_fields"] = shape(single(data, "files", root, True))
    if not write:
        return

    name = "TransferTestArea-" + secrets.token_hex(8)
    folder = root + "/" + name
    path = folder + "/" + FILE
    report["sample_directory"] = name
    report["phase"] = "create"
    new = session.call("create", {"folder_path": [root], "name": [name], "force_parent": False})
    single(new, "folders", folder, True)
    report["folder_created"] = True

    report["phase"] = "list_empty"
    listing = {"folder_path": folder, "limit": 5, "offset": 0}
    empty = session.call("list", listing)
    if empty.get("total") != 0 or empty.get("files") != []:
        raise info.ProbeError("La carpeta nova no s’ha pogut confirmar com a buida.")

    if separate:
        return separate_uploads(session, report, folder)

    report["phase"] = "write"
    session.call("write", {"path": folder, "filename": FILE, "create_only": True})
    report["permission_check"] = True
    payload = secrets.token_bytes(4096)
    # Ometre overwrite demana un error de conflicte. false indicaria saltar el fitxer.
    upload = {"path": folder, "create_parents": "false"}
    report["phase"] = "upload"
    session.call("upload", upload, payload)
    report["phase"] = "list"
    page = session.call("list", {**listing, "additional": FIELDS})
    item = single(page, "files", path, False)
    report["file_fields"] = shape(item)
    if page.get("total") != 1 or item.get("name") != FILE:
        raise info.ProbeError("El llistat no coincideix amb la mostra creada.")
    more = item.get("additional")
    if not isinstance(more, dict) or more.get("size") != len(payload):
        raise info.ProbeError("La mida rebuda no coincideix amb la mostra.")
    report["verified_size"] = len(payload)
    report["phase"] = "download"
    download = {"path": [path], "mode": "download"}
    if session.call("download", download) != payload:
        raise info.ProbeError("Els bytes llegits no coincideixen amb els enviats.")
    report["round_trip"] = True
    report["sample_sha256"] = hashlib.sha256(payload).hexdigest()

    report["phase"] = "range"
    try:
        part, details = session.call("download", download, partial=True)
    except HTTPStatusError as exc:
        if exc.status not in (400, 405, 416):
            raise
        report["range"] = {"http": exc.status, "verified": False}
    else:
        details["verified"] = (details["http"] == 206 and details["content_range_ok"]
                               and part == payload[1024:2048])
        report["range"] = details

    # La comprovació prèvia és orientativa. Només s’intenta el duplicat sobre la mostra pròpia.
    report["phase"] = "check_existing"
    try:
        session.call("write", {"path": folder, "filename": FILE, "create_only": True})
    except DSMError as exc:
        if exc.code in (105, 106, 107, 119, 150):
            raise
        report["existing_check_error"] = exc.code
    else:
        report["existing_check_error"] = None
    report["phase"] = "conflict"
    different = bytes([payload[0] ^ 1]) + payload[1:]
    started = time.monotonic()
    try:
        session.call("upload", upload, different)
    except DSMError as exc:
        report["duplicate_error"] = exc.code
        report["duplicate_http"] = getattr(exc, "status", 200)
    except HTTPStatusError as exc:
        report["duplicate_http"] = exc.status
        report["duplicate_error"] = None
    except (info.ProbeError, OSError, http.client.HTTPException) as exc:
        report["duplicate_failure"] = type(exc).__name__
        if isinstance(exc, info.ProbeError):
            report["duplicate_reason"] = str(exc)
        report["duplicate_response_uncertain"] = True
        report["duplicate_error"] = None
    else:
        report["duplicate_http"] = 200
        report["duplicate_error"] = None
    report["duplicate_ms"] = round((time.monotonic() - started) * 1000)
    report["duplicate_exchange"] = getattr(session, "last_exchange", {}).copy()
    report["phase"] = "check_after_conflict"
    report["sample_preserved"] = session.call("download", download) == payload
    if not report["sample_preserved"]:
        raise info.ProbeError("El servidor ha canviat la mostra després del segon intent.")
    report["conflict_confirmed"] = confirmed_conflict(report)
    if not report["conflict_confirmed"]:
        raise info.ProbeError("La mostra es conserva però no hi ha una resposta de conflicte reconeguda.")


def prior_sample(filename):
    if not re.fullmatch(r"prova-[a-zA-Z0-9_-]{1,64}\.json", filename):
        raise info.ProbeError("Cal el nom d’un informe local de laboratori.")
    source = LOCAL / filename
    if source.is_symlink() or not source.is_file() or source.stat().st_size > 16384:
        raise info.ProbeError("L’informe de la mostra no és vàlid.")
    item = json.loads(source.read_text(encoding="utf-8"))
    if (isinstance(item, dict) and item.get("isolated") is True
            and item.get("folder_created") is True
            and re.fullmatch("TransferTestArea-[0-9a-f]{16}", str(item.get("sample_directory")))):
        hashes = item.get("delivery_sha256")
        if (isinstance(hashes, dict) and set(hashes) == set(SLOTS)
                and all(isinstance(h, str) and re.fullmatch("[0-9a-f]{64}", h) for h in hashes.values())):
            return item["sample_directory"], hashes
    if (not isinstance(item, dict) or item.get("round_trip") is not True
            or item.get("folder_created") is not True or item.get("verified_size") != 4096
            or not re.fullmatch("TransferTestArea-[0-9a-f]{16}", str(item.get("sample_directory")))
            or not re.fullmatch("[0-9a-f]{64}", str(item.get("sample_sha256")))):
        raise info.ProbeError("L’informe no identifica una mostra de 4 KiB verificada.")
    return item["sample_directory"], item["sample_sha256"]


def recheck_sample(session, report, root, prior):
    name, digest = prior
    folder = root + "/" + name
    path = folder + "/" + FILE
    report["phase"] = "resume_after_logout"
    report["sample_directory"] = name
    page = session.call("list", {"folder_path": folder, "limit": 2, "offset": 0, "additional": FIELDS})
    item = single(page, "files", path, False)
    if (page.get("total") != 1 or item.get("name") != FILE
            or not isinstance(item.get("additional"), dict) or item["additional"].get("size") != 4096):
        raise info.ProbeError("La mostra ja no és l’únic fitxer esperat.")
    query = {"path": [path], "mode": "download"}
    original = session.call("download", query)
    if len(original) != 4096 or hashlib.sha256(original).hexdigest() != digest:
        raise info.ProbeError("La mostra no coincideix amb el resum de la sessió inicial.")
    report["same_after_logout"] = True
    report["strong_etag_syntax"] = bool(session.etag)
    report["phase"] = "ranges"
    results = report["ranges"] = {}
    chunks = []
    for key, (_, span) in RANGES.items():
        if key == "current" and not session.etag:
            results[key] = {"skipped": True}
            continue
        try:
            data, meta = session.call("download", query, partial=key)
        except HTTPStatusError as exc:
            if exc.status not in (400, 405):
                raise
            results[key] = {"http": exc.status, "verified": False}
            continue
        if key == "outside":
            valid = meta["http"] == 416 and meta["content_range_ok"]
        elif key == "different":
            valid = meta["http"] == 200 and data == original
        else:
            start, end = map(int, span.split("-"))
            valid = (meta["http"] == 206 and meta["content_range_ok"]
                     and data == original[start:end + 1])
            if valid and key in ("begin", "middle", "end"):
                chunks.append(data)
        results[key] = {**meta, "verified": valid}
    report["reconstructed"] = b"".join(chunks) == original
    report["range_contract"] = report["reconstructed"] and all(
        row.get("verified") is True for row in results.values())
    if not report["range_contract"]:
        raise info.ProbeError("S’ha llegit la mostra però no s’ha confirmat tot el contracte de rangs.")


def compare_metadata(session, report, root, prior):
    """Compara GET i POST sobre la mostra validada, amb la mateixa sessió."""
    report["phase"] = "metadata_transport"
    path = root + "/" + prior[0] + "/" + FILE
    params = {"path": [path], "additional": FIELDS}
    first = single(session.call("getinfo", params), "files", path, False)
    report["metadata_get"] = shape(first)
    second = single(session.call("getinfo", params, post_read=True), "files", path, False)
    report["metadata_post"] = shape(second)
    report["same_metadata_shape"] = shape(first) == shape(second)
    if not report["same_metadata_shape"]:
        raise info.ProbeError("GET i POST han retornat camps o tipus diferents.")


def run(args, report):
    ip, name = info.endpoint(args.ip, args.host, args.port)
    if args.keychain and args.ca_file:
        raise info.ProbeError("El mode Clauer només admet la verificació TLS predeterminada.")
    report["phase"] = "catalog"
    prior = prior_sample(args.recheck) if args.recheck else None
    if prior and isinstance(prior[1], dict) and args.compare_metadata:
        raise info.ProbeError("La comparació de metadades necessita una mostra individual.")
    check_catalog(info.query(ip, name, args.port, args.ca_file), args.write, args.upload_version, bool(prior))
    context = ssl.create_default_context(cafile=args.ca_file)
    context.minimum_version = ssl.TLSVersion.TLSv1_2
    session = Session(ip, name, args.port, context, args.upload_version)
    if args.write:
        report["upload_version"] = args.upload_version
    root = "/home" if args.home else "/TransferTestArea"
    print(f"Certificat verificat. Compte de prova {ACCOUNT}. Carpeta {root}.")
    if args.separate:
        print("Dues mostres de 4 KiB amb el mateix nom en dues subcarpetes separades.")
    elif args.write:
        print("Es crearà una subcarpeta nova per a una mostra aleatòria de 4 KiB.")
        print("Es provaran la lectura sencera, una de parcial i el conflicte de nom. Es conservarà la mostra.")
    if (not args.keychain or args.otp) and (not sys.stdin.isatty() or not sys.stderr.isatty()):
        raise info.ProbeError("Cal un terminal interactiu per introduir les dades de prova.")
    report["phase"] = "credentials"
    with warnings.catch_warnings():
        warnings.simplefilter("error", getpass.GetPassWarning)
        password = keychain_password(ip, name, args.port) if args.keychain else getpass.getpass(
            "Contrasenya del compte de prova de DSM (no es mostrarà): ")
        if not password:
            raise info.ProbeError("Prova cancel·lada abans d’iniciar sessió.")
        otp = ""
        if not args.keychain or args.otp:
            otp = getpass.getpass("Codi temporal de DSM (prem Retorn si no en tens): ")
    try:
        report["phase"] = "login"
        try:
            session.login(password, otp)
        finally:
            del password, otp
        report["login"] = True
        report["session_fields"] = session.details
        report["phase"] = "file_station_info"
        capabilities = session.call("get", {})
        if capabilities.get("is_manager") is not False:
            raise info.ProbeError("No s’ha pogut confirmar que el compte no sigui administrador.")
        report["non_admin"] = True
        if prior and isinstance(prior[1], dict):
            report["sample_directory"] = prior[0]
            verify_separate(session, report, root + "/" + prior[0], prior[1])
            report["same_after_logout"] = True
        elif prior:
            recheck_sample(session, report, root, prior)
            if args.compare_metadata:
                compare_metadata(session, report, root, prior)
        else:
            exercise(session, report, root, args.write, args.separate)
        report["phase"] = "logout"
    finally:
        if session.auth:
            report["logout"] = False
            session.logout()
            report["logout"] = True
    report["phase"] = "complete"


def main():
    os.environ.pop("SSLKEYLOGFILE", None)
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--ip", required=True, help="IPv4 privada autoritzada")
    parser.add_argument("--host", help="Nom del certificat si no cobreix la IP")
    parser.add_argument("--port", type=int, default=5001)
    parser.add_argument("--ca-file", help="Autoritat privada de confiança en PEM")
    parser.add_argument("--home", action="store_true", help="Usa /home del compte de prova")
    parser.add_argument("--keychain", action="store_true",
                        help="Llegeix la clau de laboratori del Clauer del Mac per a aquesta destinació")
    parser.add_argument("--otp", action="store_true", help="Demana un segon factor efímer amb el Clauer")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--write", action="store_true", help="Crea i comprova només una mostra nova")
    parser.add_argument("--separate", action="store_true",
                        help="Comprova dues aportacions en subcarpetes separades amb --write")
    mode.add_argument("--recheck", metavar="INFORME", help="Rellegeix una mostra pròpia sense escriure")
    parser.add_argument("--compare-metadata", action="store_true",
                        help="Contrasta les metadades per GET i POST després de --recheck")
    parser.add_argument("--upload-version", type=int, choices=(2, 3), default=2,
                        help="Versió anunciada de la pujada per a aquest assaig")
    args = parser.parse_args()
    if args.compare_metadata and not args.recheck:
        parser.error("--compare-metadata requereix --recheck")
    if args.separate and not args.write:
        parser.error("--separate requereix --write")
    report = {"write_requested": args.write, "phase": "setup", "profile": "cookie-header-get-v2"}
    directory = LOCAL
    if directory.is_symlink():
        raise SystemExit("La carpeta de resultats no pot ser un enllaç simbòlic.")
    directory.mkdir(mode=0o700, exist_ok=True)
    try:
        run(args, report)
    except DSMError as exc:
        report["dsm_code"] = exc.code
        print(exc, file=sys.stderr)
    except HTTPStatusError as exc:
        report["http_status"] = exc.status
        print(exc, file=sys.stderr)
    except info.ProbeError as exc:
        report["reason"] = str(exc)
        print(exc, file=sys.stderr)
    except ssl.SSLCertVerificationError:
        report["failure"] = "tls"
        print("Certificat no vàlid. Prova aturada.", file=sys.stderr)
    except (OSError, EOFError, http.client.HTTPException, ValueError, getpass.GetPassWarning, KeyboardInterrupt) as exc:
        report["failure"] = type(exc).__name__
        print("Prova interrompuda. No es reintentarà automàticament.", file=sys.stderr)
    with tempfile.NamedTemporaryFile(mode="w", dir=directory, suffix=".json", prefix="prova-",
                                     encoding="utf-8", delete=False) as out:
        json.dump(report, out, indent=2)
        out.write("\n")
        print("Informe local desat a .local/" + Path(out.name).name)
    if report.get("logout") is False:
        print("No s’ha pogut confirmar el tancament. Revisa la sessió de prova a DSM.")
    if report["phase"] != "complete":
        print("La prova s’ha aturat a la fase", report["phase"])
        return 2
    print("Prova completada i sessió tancada.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
