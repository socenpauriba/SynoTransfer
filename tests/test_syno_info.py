"""Proves sense xarxa. Les respostes es construeixen en memòria."""

import io
import json
import ssl
import unittest
from unittest.mock import MagicMock, patch
from urllib.parse import parse_qs, urlsplit

from lab import syno_info as probe

LIST = "SYNO.FileStation.List"
ENTRY = {"path": "entry.cgi", "minVersion": 1, "maxVersion": 2, "requestFormat": "JSON"}
IP = "10.0.0.25"
HOST = "nas.example.org"


def catalog(data):
    return json.dumps({"success": True, "data": data}).encode()


class CatalogTests(unittest.TestCase):
    def test_allowed_fields_only(self):
        row = dict(ENTRY, secret="synthetic", owner="synthetic")
        result = probe.summarize(catalog({LIST: row, "unexpected": row}))
        self.assertEqual(result["announced"], {LIST: ENTRY})
        self.assertIn("SYNO.API.Auth", result["not_announced"])
        self.assertNotIn(LIST, result["not_announced"])
        self.assertNotIn("synthetic", json.dumps(result))

    def test_untrusted_routes_and_missing_format(self):
        row = {"path": "//example.org/data", "minVersion": 3, "maxVersion": 7}
        data = probe.summarize(catalog({"SYNO.API.Auth": row}))
        self.assertEqual(data["announced"]["SYNO.API.Auth"], {"minVersion": 3, "maxVersion": 7})

    def test_versions(self):
        for lo, hi in [(0, 1), (3, 2), (True, 3), (2, "3"), (1, None)]:
            with self.subTest(lo=lo, hi=hi), self.assertRaises(probe.ProbeError):
                probe.summarize(catalog({LIST: dict(ENTRY, minVersion=lo, maxVersion=hi)}))

    def test_unusable_response(self):
        for data in [b"{}", b"null", b"<html>", b"\xff", catalog({}), catalog({LIST: []})]:
            with self.subTest(data=data), self.assertRaises(probe.ProbeError):
                probe.summarize(data)

    def test_errors_do_not_echo_response(self):
        with self.assertRaisesRegex(probe.ProbeError, "105") as caught:
            probe.summarize(b'{"success":false,"error":{"code":105,"detail":"synthetic"}}')
        self.assertNotIn("synthetic", str(caught.exception))


class TransportTests(unittest.TestCase):
    def setUp(self):
        tcp = patch("lab.syno_info.socket.create_connection")
        self.connect = tcp.start()
        self.addCleanup(tcp.stop)
        wrapped = patch("lab.syno_info.ssl.SSLContext.wrap_socket", autospec=True)
        self.wrap = wrapped.start()
        self.addCleanup(wrapped.stop)
        self.sock = MagicMock()
        self.wrap.return_value = self.sock

    def reply(self, body, status=200, mime="application/json"):
        head = (f"HTTP/1.1 {status} Message\r\nContent-Type: {mime}\r\n"
                f"Content-Length: {len(body)}\r\nLocation: https://example.org/\r\n\r\n")
        self.sock.makefile.return_value = io.BytesIO(head.encode() + body)

    def test_one_request_for_named_versions_only(self):
        self.reply(catalog({LIST: ENTRY}))
        result = probe.query(IP, HOST)
        self.assertEqual(result["announced"][LIST], ENTRY)
        self.connect.assert_called_once_with((IP, 5001), timeout=8)
        self.assertEqual(self.wrap.call_args.kwargs["server_hostname"], HOST)
        context = self.wrap.call_args.args[0]
        self.assertTrue(context.check_hostname)
        self.assertEqual(context.verify_mode, ssl.CERT_REQUIRED)
        self.assertGreaterEqual(context.minimum_version, ssl.TLSVersion.TLSv1_2)
        self.sock.sendall.assert_called_once()
        raw = bytes(self.sock.sendall.call_args.args[0]).decode("ascii")
        line, headers = raw.split("\r\n", 1)
        verb, target, _ = line.split()
        self.assertEqual(verb, "GET")
        self.assertIn(f"Host: {HOST}:5001\r\n", headers)
        self.assertNotRegex(headers.lower(), r"authorization|cookie|synotoken")
        url = urlsplit(target)
        self.assertEqual(url.path, "/webapi/entry.cgi")
        self.assertEqual(parse_qs(url.query), {
            "api": ["SYNO.API.Info"], "method": ["query"], "version": ["1"],
            "query": [",".join(probe.APIS)],
        })
        self.assertEqual(len(probe.APIS), 15)
        self.assertNotIn("all", probe.APIS)

    def test_reject_unsafe_destinations_before_connecting(self):
        for ip, name, port in [
            ("127.0.0.1", None, 5001), ("169.254.1.1", None, 5001),
            ("203.0.113.1", None, 5001), ("host", HOST, 5001),
            (IP, "u:p@nas", 5001), (IP, "nas/path", 5001), (IP, "10.0.0.2", 5001),
            (IP, "host\r\nX: v", 5001), (IP, HOST, 0), (IP, HOST, 65536),
        ]:
            with self.subTest(ip=ip, name=name, port=port), self.assertRaises(probe.ProbeError):
                probe.query(ip, name, port)
        self.connect.assert_not_called()

    def test_certificate_failure_stops_before_http(self):
        self.wrap.side_effect = ssl.SSLCertVerificationError("synthetic")
        with self.assertRaises(ssl.SSLCertVerificationError):
            probe.query(IP)
        self.sock.sendall.assert_not_called()

    def test_no_redirect_or_retry(self):
        for status in (301, 302, 307, 401, 403, 404, 502):
            self.reply(b"", status=status)
            with self.subTest(status=status), self.assertRaisesRegex(probe.ProbeError, str(status)):
                probe.query(IP)
            self.connect.assert_called_once()
            self.connect.reset_mock()

    def test_size_limit(self):
        self.reply(b"x" * (probe.MAX_BODY + 1))
        with self.assertRaisesRegex(probe.ProbeError, "256"):
            probe.query(IP)

    def test_reject_login_page(self):
        self.reply(b"<html>", mime="text/html")
        with self.assertRaisesRegex(probe.ProbeError, "servei"):
            probe.query(IP)
