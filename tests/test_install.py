import json
import os
from pathlib import Path
import tempfile
import unittest

from scripts import backup, configure


class Installation(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.spec = json.loads(Path("deploy/installation.example.json").read_text())
        self.uid, self.gid = os.getuid() or 10001, os.getgid() or 10001

    def test_isolated_profile(self):
        private = self.root / "private"
        self.spec["mail"]["smtp"].update(host="mail.example.org", user="sender")
        self.spec["mail"]["ses"]["region"] = "eu-west-1"
        self.spec["virusTotal"] = {"keyFile": "/run/synotransfer/virustotal.key"}
        configure.create(self.spec, private, self.uid, self.gid, lambda _: "example-credential")
        for key in ["master", "nas", "smtp", "ses", "database", "virustotal"]:
            path = private / "app" / (key + ".key")
            self.assertEqual(path.stat().st_mode & 0o777, 0o600)
        self.assertNotIn("example-credential", (private / "app/config.local.json").read_text())
        self.assertNotEqual(
            (private / "db/bootstrap.key").read_text(), (private / "db/role.key").read_text()
        )
        with self.assertRaises(SystemExit):
            configure.create(self.spec, private, self.uid, self.gid, lambda _: "second")

    def test_config(self):
        self.spec["nas"]["service"] = "editor"
        with self.assertRaises(SystemExit):
            configure.check(self.spec)

    def test_virustotal_key_path(self):
        for value in (None, {}, {"keyFile": "/tmp/virustotal.key"}):
            self.spec["virusTotal"] = value
            with self.assertRaises(SystemExit):
                configure.check(self.spec)

    def test_optional_permissions_require_booleans(self):
        for key in ("discoverShares", "sharedInbox"):
            nas = self.spec["nas"]
            self.assertFalse(nas.pop(key))
            configure.check(self.spec)
            nas[key] = True
            configure.check(self.spec)
            for value in (1, "true", None):
                nas[key] = value
                with self.assertRaises(SystemExit):
                    configure.check(self.spec)
            nas[key] = False

    def test_domain_modes(self):
        self.assertNotIn("panelURL", self.spec)
        configure.check(self.spec)
        configure.check(dict(self.spec, panelURL="https://team.example.org"))
        for value in (
            self.spec["publicURL"], "https://SEND.example.org.:443",
            "https://team.example.org/#login", "http://team.example.org",
            "https://name@team.example.org", None, "",
        ):
            with self.assertRaises(SystemExit):
                configure.check(dict(self.spec, panelURL=value))

    def test_backup_integrity(self):
        spool = self.root / "spool"
        spool.mkdir()
        (self.root / backup.DUMP).write_bytes(b"fixture")
        key = "1" * 32
        (spool / key).write_bytes(b"bytes")
        inventory = {
            "format": 1,
            "database": backup.checksum(self.root / backup.DUMP),
            "spool": {key: backup.checksum(spool / key)},
        }
        (self.root / backup.MANIFEST).write_text(json.dumps(inventory))
        self.assertEqual(backup.verify(self.root), inventory["spool"])
        (spool / key).write_bytes(b"other")
        with self.assertRaises(SystemExit):
            backup.verify(self.root)
        (spool / key).unlink()
        (spool / key).symlink_to(self.root / backup.DUMP)
        with self.assertRaises(SystemExit):
            backup.verify(self.root)
