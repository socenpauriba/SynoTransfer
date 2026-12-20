"""Assaigs de File Station amb un servidor simulat en memòria."""

import json
import hashlib
import ssl
import unittest
from types import SimpleNamespace
from unittest.mock import patch
from urllib.parse import parse_qs

from lab import syno_files as files
from lab import syno_info as info

ROOT = "/home"
ARGS = SimpleNamespace(ip="10.0.0.24", host="nas.example.org", port=5001,
                       ca_file=None, home=True, write=True, keychain=False, otp=False, upload_version=2,
                       recheck=None, separate=False)
CATALOG = {"announced": {
    api: {"minVersion": version, "maxVersion": version, "path": "entry.cgi", "requestFormat": "JSON"}
    for api, version in files.ACTIONS.values()
}}


class FakeNAS:
    def __init__(self):
        self.calls = []
        self.nonempty = self.corrupt = self.unexpected = self.allow_duplicate = False
        self.saved = None

    def call(self, method, params, content=None, *, partial=False):
        self.calls.append((method, params))
        if method == "getinfo":
            return {"files": [{"path": ROOT, "isdir": True, "name": "private",
                               "additional": {"perm": {"acl": {"read": True}}, "owner": "private"}}]}
        if method == "create":
            self.folder = ROOT + "/" + params["name"][0]
            path = "/unexpected" if self.unexpected else self.folder
            return {"folders": [{"path": path, "isdir": True}]}
        if method == "list":
            if self.saved is None:
                return {"total": 1 if self.nonempty else 0, "files": []}
            return {"total": 1, "files": [{"name": files.FILE, "isdir": False,
                    "path": self.folder + "/" + files.FILE, "additional": {"size": len(self.saved)}}]}
        if method == "write":
            return {}
        if method == "upload":
            if self.saved is not None and not self.allow_duplicate:
                raise files.DSMError(1805)
            self.saved = content
            return {}
        if method == "download":
            if partial:
                return self.saved[1024:2048], {"http": 206, "content_range_ok": True}
            return b"wrong" if self.corrupt else self.saved
        raise AssertionError("Mètode no previst")


class LabTests(unittest.TestCase):
    def setUp(self):
        self.nas = FakeNAS()
        self.report = {}

    def test_round_trip(self):
        files.exercise(self.nas, self.report, ROOT, True)
        self.assertTrue(self.report["round_trip"])
        self.assertTrue(self.report["range"]["verified"])
        self.assertTrue(self.report["sample_preserved"])
        self.assertEqual(self.report["duplicate_error"], 1805)
        self.assertEqual(self.report["verified_size"], 4096)
        self.assertNotIn("private", json.dumps(self.report))
        self.assertNotIn("owner", json.dumps(self.report))
        self.assertEqual(self.report["directory_fields"]["additional"]["perm"]["acl"]["read"], "boolean")
        self.assertRegex(self.nas.folder, "^/home/TransferTestArea-[0-9a-f]{16}$")
        for method, params in self.nas.calls:
            if method == "list":
                self.assertEqual(params["folder_path"], self.nas.folder)
            if method == "create":
                self.assertEqual(params["folder_path"], [ROOT])
                self.assertFalse(params["force_parent"])
            if method == "upload":
                self.assertEqual(params, {"path": self.nas.folder, "create_parents": "false"})
            if method == "download":
                self.assertEqual(params["path"], [self.nas.folder + "/" + files.FILE])

    @patch("lab.syno_files.send_sample")
    def test_separate_deliveries(self, send):
        saved = {}
        def result(session, folder, data):
            saved[folder] = data
            return {"accepted": True, "http": 200}, (1.0, 3.0)
        send.side_effect = result
        def call(method, params):
            if method == "create":
                return {"folders": [{"path": params["folder_path"][0]+"/"+params["name"][0], "isdir": True}]}
            if method == "list":
                path = params["folder_path"]
                if path not in saved:
                    return {"total": 0, "files": []}
                return {"total": 1, "files": [{"path": path + "/" + files.FILE, "isdir": False,
                                               "name": files.FILE, "additional": {"size": 4096}}]}
            if method == "download":
                return saved[params["path"][0].rsplit("/", 1)[0]]
            self.assertEqual(method, "write")
            return {}
        self.nas.call = call
        folder = ROOT + "/TransferTestArea-0123456789abcdef"
        files.separate_uploads(self.nas, self.report, folder)
        self.assertTrue(self.report["isolated"])
        self.assertEqual(self.report["verified_deliveries"], list(files.SLOTS))
        self.assertTrue(self.report["client_overlap"])
        self.assertEqual(len(saved), 2)
        hashes = self.report["delivery_sha256"]
        self.assertNotEqual(*hashes.values())
        saved[folder + "/" + files.SLOTS[0]] = saved[folder + "/" + files.SLOTS[1]]
        with self.assertRaises(info.ProbeError):
            files.verify_separate(self.nas, {}, folder, hashes)

    def test_reject_identical_receipts(self):
        with self.assertRaises(info.ProbeError):
            files.verify_separate(self.nas, self.report, ROOT, dict.fromkeys(files.SLOTS, "a"*64))
        self.assertEqual(self.nas.calls, [])


    def test_read_only_default(self):
        files.exercise(self.nas, self.report, ROOT, False)
        self.assertEqual([m for m, _ in self.nas.calls], ["getinfo"])

    def test_no_other_roots(self):
        with self.assertRaises(info.ProbeError):
            files.exercise(self.nas, self.report, "/homes", True)
        self.assertEqual(self.nas.calls, [])

    def test_folder_must_be_new_and_empty(self):
        for fault in ("nonempty", "unexpected"):
            nas = FakeNAS()
            setattr(nas, fault, True)
            with self.subTest(fault=fault), self.assertRaises(info.ProbeError):
                files.exercise(nas, self.report, ROOT, True)
            self.assertIsNone(nas.saved)

    def test_corruption_stops_before_second_upload(self):
        self.nas.corrupt = True
        with self.assertRaises(info.ProbeError):
            files.exercise(self.nas, self.report, ROOT, True)
        self.assertEqual([m for m, _ in self.nas.calls].count("upload"), 1)

    def test_unexpected_overwrite_detected(self):
        self.nas.allow_duplicate = True
        with self.assertRaises(info.ProbeError):
            files.exercise(self.nas, self.report, ROOT, True)
        self.assertFalse(self.report["sample_preserved"])

    def test_conflict_requires_reread(self):
        for error in (files.HTTPStatusError(409), files.info.ProbeError("synthetic"), TimeoutError()):
            nas = FakeNAS()
            call = nas.call
            def failing_upload(method, *args, **kwargs):
                if method == "upload" and nas.saved is not None:
                    raise error
                return call(method, *args, **kwargs)
            nas.call = failing_upload
            report = {}
            with self.subTest(error=type(error)):
                if isinstance(error, files.HTTPStatusError):
                    files.exercise(nas, report, ROOT, True)
                    self.assertTrue(report["conflict_confirmed"])
                else:
                    with self.assertRaises(info.ProbeError):
                        files.exercise(nas, report, ROOT, True)
                    self.assertFalse(report["conflict_confirmed"])
                self.assertTrue(report["sample_preserved"])

    def test_conflict_codes_and_status_are_distinct(self):
        for code, status, expected in ((414, 200, True), (1805, 200, True),
                                       (409, 200, False), (None, 409, True),
                                       (None, 414, False), (105, 409, False)):
            report = {"duplicate_error": code, "duplicate_http": status, "sample_preserved": True}
            with self.subTest(code=code, status=status):
                self.assertIs(files.confirmed_conflict(report), expected)
                self.assertFalse(files.confirmed_conflict({**report, "sample_preserved": False}))

    def test_multipart(self):
        mime, body = files.multipart({"path": "/home/lab", "create_parents": "false"}, b"sample")
        boundary = mime.split("boundary=")[1].encode()
        self.assertTrue(body.endswith(b"sample\r\n--" + boundary + b"--\r\n"))
        self.assertNotIn(b"overwrite", body)
        self.assertLess(body.index(b'name="path"'), body.index(b'name="file"'))

    def test_missing_api_blocks_write(self):
        with self.assertRaises(info.ProbeError):
            files.check_catalog({"announced": {}}, True)

    def test_recheck_only_local_reports(self):
        for value in ("/tmp/report.json", "../prova-sample.json", "prova-../../sample.json"):
            with self.subTest(value=value), self.assertRaises(info.ProbeError):
                files.prior_sample(value)

    def test_recheck_exact_bytes_in_new_session(self):
        name = "TransferTestArea-0123456789abcdef"
        data = bytes(range(256)) * 16
        prior = (name, hashlib.sha256(data).hexdigest())
        nas = self.nas
        nas.folder = ROOT + "/" + name
        nas.saved = data
        nas.etag = '"test"'
        original_call = nas.call
        def replay(method, params, partial=False):
            self.assertIn(method, ("list", "download"))
            if not partial:
                return original_call(method, params)
            if partial == "outside":
                return b"", {"http": 416, "content_range_ok": True}
            if partial == "different":
                return data, {"http": 200, "content_range_ok": False}
            start, end = map(int, files.RANGES[partial][1].split("-"))
            return data[start:end + 1], {"http": 206, "content_range_ok": True}
        nas.call = replay
        files.recheck_sample(nas, self.report, ROOT, prior)
        self.assertTrue(self.report["reconstructed"])
        self.assertTrue(self.report["range_contract"])
        with self.assertRaises(info.ProbeError):
            files.recheck_sample(nas, {}, ROOT, (name, "0" * 64))

    @patch("lab.syno_files.info.LocalHTTPS")
    def test_range_request_headers(self, transport):
        http = transport.return_value
        response = http.getresponse.return_value.__enter__.return_value
        response.status = 206
        response.headers.get_content_type.return_value = "application/octet-stream"
        response.getheader.side_effect = lambda key: {"Content-Range": "bytes 0-1023/4096"}.get(key)
        response.read.return_value = b"x" * 1024
        client = files.Session(ARGS.ip, ARGS.host, 5001, ssl.create_default_context())
        client.auth = {"id": "test"}
        client.etag = '"validator"'
        _, meta = client.call("download", {"mode": "download"}, partial="current")
        self.assertTrue(meta["content_range_ok"])
        headers = http.request.call_args.kwargs["headers"]
        self.assertEqual(headers["If-Range"], client.etag)
        self.assertEqual(headers["Range"], "bytes=0-1023")
        self.assertNotIn("validator", http.request.call_args.args[1])

    @patch("lab.syno_files.info.LocalHTTPS")
    def test_metadata_transport_without_session_in_url(self, transport):
        http = transport.return_value
        response = http.getresponse.return_value.__enter__.return_value
        response.status = 200
        name = "TransferTestArea-0123456789abcdef"
        path = ROOT + "/" + name + "/" + files.FILE
        response.read.return_value = json.dumps({
            "success": True, "data": {"files": [{"path": path, "isdir": False}]}
        }).encode()
        client = files.Session(ARGS.ip, ARGS.host, 5001, ssl.create_default_context())
        client.auth = {"id": "test-cookie", "SynoToken": "test-token"}
        files.compare_metadata(client, self.report, ROOT, (name, ""))
        first, second = http.request.call_args_list
        self.assertEqual(first.args[0], "GET")
        self.assertEqual(second.args, ("POST", "/webapi/entry.cgi"))
        self.assertEqual(second.kwargs["body"].decode(), first.args[1].split("?")[1])
        self.assertNotIn("test-", first.args[1])
        self.assertTrue(self.report["same_metadata_shape"])
        self.assertNotIn(name, json.dumps(self.report))

    @patch("lab.syno_files.sys.platform", "darwin")
    @patch("lab.syno_files.subprocess.run")
    def test_scoped_keychain(self, tool):
        tool.return_value = SimpleNamespace(returncode=0, stdout=b"mock value \n")
        self.assertEqual(files.keychain_password(ARGS.ip, ARGS.host, 5001), "mock value ")
        command = tool.call_args.args[0]
        self.assertIn("org.synotransfer.lab/nas.example.org:5001/10.0.0.24", command)
        self.assertIn(files.ACCOUNT, command)
        self.assertNotIn("mock", " ".join(command))
        tool.return_value = SimpleNamespace(returncode=44, stdout=b"ignored")
        with self.assertRaises(info.ProbeError):
            files.keychain_password(ARGS.ip, ARGS.host, 5001)

    @patch("lab.syno_files.info.query", side_effect=ssl.SSLCertVerificationError())
    @patch("lab.syno_files.keychain_password")
    def test_tls_failure_before_keychain(self, keychain, query):
        args = SimpleNamespace(**{**vars(ARGS), "keychain": True})
        with self.assertRaises(ssl.SSLCertVerificationError):
            files.run(args, {})
        keychain.assert_not_called()

    @patch("lab.syno_files.info.query", return_value=CATALOG)
    @patch("lab.syno_files.keychain_password", return_value="only-in-memory")
    @patch("lab.syno_files.Session")
    @patch("builtins.print")
    def test_account_must_be_non_admin(self, output, factory, keychain, query):
        args = SimpleNamespace(**{**vars(ARGS), "keychain": True})
        for value in (True, None, "false", 0):
            with self.subTest(value=value):
                client = factory.return_value
                client.reset_mock()
                client.details = {"cookie": True}
                client.call.return_value = {"is_manager": value}
                report = {}
                with self.assertRaises(info.ProbeError):
                    files.run(args, report)
                client.call.assert_called_once_with("get", {})
                client.logout.assert_called_once()
                self.assertTrue(report["logout"])
                self.assertNotIn("only-in-memory", json.dumps(report))
                self.assertNotIn("only-in-memory", repr(output.call_args_list))

    @patch("lab.syno_files.info.query")
    @patch("lab.syno_files.keychain_password")
    def test_no_custom_ca_with_keychain(self, keychain, query):
        args = SimpleNamespace(**{**vars(ARGS), "keychain": True, "ca_file": "unknown.pem"})
        with self.assertRaises(info.ProbeError):
            files.run(args, {})
        keychain.assert_not_called()
        query.assert_not_called()

    def test_refuse_version_outside_catalog(self):
        with self.assertRaises(info.ProbeError):
            files.check_catalog(CATALOG, True, upload_version=3)

    @patch("lab.syno_files.info.LocalHTTPS")
    def test_conflict_uses_dsm_status_even_with_http_200(self, transport):
        response = transport.return_value.getresponse.return_value.__enter__.return_value
        response.status = 200
        response.headers.get_content_type.return_value = "text/plain"
        response.read.return_value = b'{"success":false,"error":{"code":414,"extra":"private"}}'
        client = files.Session(ARGS.ip, ARGS.host, 5001, ssl.create_default_context(), upload_version=3)
        client.auth = {"id": "test-cookie", "SynoToken": "test-token"}
        with self.assertRaises(files.DSMError) as caught:
            client.call("upload", {"path": "/home/lab", "create_parents": "false"}, b"sample")
        self.assertEqual(caught.exception.code, 414)
        self.assertEqual(caught.exception.status, 200)
        self.assertNotIn("private", str(caught.exception))
        self.assertNotIn("test-token", json.dumps(client.last_exchange))
        self.assertIn(b'name="version"\r\n\r\n3\r\n', transport.return_value.request.call_args.kwargs["body"])

    @patch("lab.syno_files.info.LocalHTTPS")
    def test_post_secrets_and_logout(self, transport):
        http = transport.return_value
        response = http.getresponse.return_value.__enter__.return_value
        response.status = 200
        response.headers.get_all.return_value = ["id=mock-cookie; Path=/; HttpOnly; Secure", "other=ignore"]
        response.read.side_effect = [
            b'{"success":true,"data":{"sid":"mock-session","synotoken":"mock-csrf"}}',
            b'{"success":true}',
        ]
        client = files.Session(ARGS.ip, ARGS.host, 5001, ssl.create_default_context())
        client.login("mock pass+&", "mock-otp")
        client.logout()
        first, last = http.request.call_args_list
        self.assertEqual(first.args, ("POST", "/webapi/entry.cgi"))
        self.assertEqual(last.args, first.args)
        data = parse_qs(first.kwargs["body"].decode())
        self.assertEqual(data["account"], ["example_transfer_test"])
        self.assertEqual(data["format"], ["cookie"])
        self.assertNotIn("Cookie", first.kwargs["headers"])
        self.assertEqual(data["passwd"], ["mock pass+&"])
        self.assertEqual(data["otp_code"], ["mock-otp"])
        self.assertNotIn("enable_device_token", data)
        data = parse_qs(last.kwargs["body"].decode())
        self.assertEqual(data["method"], ["logout"])
        self.assertNotIn("_sid", data)
        self.assertEqual(last.kwargs["headers"]["Cookie"], "id=mock-cookie")
        self.assertEqual(last.kwargs["headers"]["X-SYNO-TOKEN"], "mock-csrf")
        self.assertNotIn("passwd", data)
        self.assertEqual(client.auth, {})

    @patch("lab.syno_files.info.LocalHTTPS")
    def test_cookie_only_and_no_session_in_url(self, transport):
        http = transport.return_value
        response = http.getresponse.return_value.__enter__.return_value
        response.status = 200
        response.headers.get_all.return_value = ["id=mock-cookie-only; HttpOnly; Path=/"]
        response.read.side_effect = [
            b'{"success":true,"data":{"synotoken":"mock-csrf"}}',
            b'{"success":false,"error":{"code":119}}',
            b'{"success":true}',
        ]
        client = files.Session(ARGS.ip, ARGS.host, 5001, ssl.create_default_context())
        client.login("mock pass+&", "")
        with self.assertRaises(files.DSMError) as caught:
            client.call("getinfo", {"path": ["/home"]})
        self.assertEqual(caught.exception.code, 119)
        client.logout()
        read, logout = http.request.call_args_list[1:]
        self.assertEqual(read.args[0], "GET")
        self.assertIn("method=getinfo", read.args[1])
        self.assertIsNone(read.kwargs["body"])
        self.assertEqual(logout.args, ("POST", "/webapi/entry.cgi"))
        for request in (read, logout):
            self.assertNotIn("mock-", request.args[1])
            self.assertNotIn("_sid", request.args[1])
            self.assertEqual(request.kwargs["headers"]["Cookie"], "id=mock-cookie-only")
            self.assertEqual(request.kwargs["headers"]["X-SYNO-TOKEN"], "mock-csrf")
        self.assertFalse(client.auth)

    @patch("lab.syno_files.info.query", return_value=CATALOG)
    @patch("lab.syno_files.sys.stdin.isatty", return_value=True)
    @patch("lab.syno_files.sys.stderr.isatty", return_value=True)
    @patch("lab.syno_files.getpass.getpass", side_effect=["mock-secret", ""])
    @patch("lab.syno_files.Session")
    @patch("builtins.print")
    def test_logout_after_error(self, _print, session, *_):
        session.return_value.details = {"cookie": True}
        session.return_value.call.side_effect = files.DSMError(105)
        with self.assertRaises(files.DSMError):
            files.run(ARGS, self.report)
        session.return_value.login.assert_called_once()
        session.return_value.logout.assert_called_once()
        self.assertTrue(self.report["logout"])
        self.assertNotIn("mock-secret", json.dumps(self.report))
