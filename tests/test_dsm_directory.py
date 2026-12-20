import io
import json
from contextlib import redirect_stdout, redirect_stderr
from pathlib import Path
import re
import subprocess
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

from scripts import configure
from scripts import dsm_directory as directory


def record(user, uid, groups="(100) users", kind="AUTH_LOCAL", expired="false"):
    return f"""User Name   : [{user}]
User Type   : [{kind}]
User uid    : [{uid}]
Primary gid : [100]
Fullname    : [A private field]
User Dir    : [/var/services/homes/{user}]
User Shell  : [/bin/sh]
Expired     : [{expired}]
User Mail   : [person@example.invalid]
Alloc Size  : [82]
Member Of   : [{len(groups.splitlines())}]
{groups}
"""


class Directory(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.path = self.root / "config.local.json"
        self.snapshot = self.root / directory.FILENAME
        self.config = json.loads(Path("deploy/installation.example.json").read_text())
        self.config["team"] = {"editor": {"admin": True}, "retired": {"disabled": True}}
        self.nas = self.config["nas"]
        self.nas["service"] = "svc"
        self.nas["directory"] = {
            "file": "/run/synotransfer/dsm-users.json",
            "excludeUsers": ["backup"],
            "excludeGroups": ["Maintenance"],
        }
        self.path.write_text(json.dumps(self.config))
        self.path.chmod(0o600)
        self.accounts = {
            "editor": record("editor", 1066),
            "Joana Ferré": record("Joana Ferré", 1071, "(100) users\n(2000) Disseny"),
            "renamed": record("renamed", 1024),
            "disabled": record("disabled", 1072, expired="true"),
            "administrator": record("administrator", 1073, "(100) users\n(101) administrators"),
            "operator": record("operator", 1074, "(101) admins"),
            "privileged": record("privileged", 1075, "(2010) ADMINISTRATORS"),
            "scanner": record("scanner", 1076, "(100) users\n(2001) maintenance"),
            "app": record("app", 100223),
            "domain": record("domain", 1700, kind="AUTH_DOMAIN"),
        }

    def run_cli(self, command, **kwargs):
        self.assertEqual(command[0], "/usr/syno/sbin/synouser")
        self.assertNotIn("shell", kwargs)
        self.assertEqual(kwargs["stdin"], subprocess.DEVNULL)
        self.assertEqual(kwargs["stderr"], subprocess.DEVNULL)
        self.assertEqual(command[1], "--get")
        self.assertEqual(len(command), 3)
        self.assertIn(command[2], self.accounts)
        data = self.accounts[command[2]]
        return subprocess.CompletedProcess(command, 0, stdout=data.encode())

    def local_records(self):
        names = {"admin": 1024, "guest": 1025, "SVC": 1200, "retired": 1201, "Backup": 1202}
        for user, data in self.accounts.items():
            match = re.search(r"User uid\s*:\s*\[(\d+)\]", data)
            names[user] = int(match[1]) if match else 1500
        return [SimpleNamespace(pw_name=u, pw_uid=i) for u, i in names.items()]

    def invoke(self, *args):
        messages = io.StringIO()
        with (
            patch("sys.argv", ["dsm_directory.py", str(self.path), *args]),
            patch.object(directory.subprocess, "run", self.run_cli),
            patch.object(directory.pwd, "getpwall", self.local_records),
            redirect_stdout(messages),
            redirect_stderr(messages),
        ):
            code = directory.main()
        for value in ["Joana", "person@", "editor", "Maintenance", str(self.root)]:
            self.assertNotIn(value, messages.getvalue())
        return code

    def test_check_and_export(self):
        configure.check(self.config)
        self.assertEqual(self.invoke("--check"), 0)
        self.assertFalse(self.snapshot.exists())
        self.assertEqual(self.invoke(), 0)
        result = json.loads(self.snapshot.read_bytes())
        self.assertEqual(set(result), {"version", "generatedAt", "users"})
        self.assertEqual(result["version"], 1)
        self.assertEqual([u["name"] for u in result["users"]], ["editor", "Joana Ferré"])
        self.assertEqual(result["users"][1], {
            "name": "Joana Ferré", "uid": 1071, "groups": ["users", "Disseny"],
            "email": "person@example.invalid",
        })
        self.assertEqual(self.snapshot.stat().st_mode & 0o777, 0o600)
        self.assertEqual(self.snapshot.stat().st_uid, self.path.stat().st_uid)
        self.assertEqual(json.loads(self.path.read_bytes()), self.config)
        self.assertEqual(set(self.root.iterdir()), {self.snapshot, self.path})

    def test_corruption_preserves_old_copy(self):
        self.assertEqual(self.invoke(), 0)
        original = self.snapshot.read_bytes()
        for bad in [
            "partial", record("different", 1070),
            record("partial", 1066), record("partial", 1070, expired="unknown"),
            record("partial", 1070).replace("Member Of   : [1]", "Member Of   : [2]"),
            record("partial", 1070).replace("User Mail", "Something Else"),
            record("partial", 1070).replace("User Type", "User Name"),
        ]:
            self.accounts["partial"] = bad
            self.assertEqual(self.invoke(), 1)
            self.assertEqual(self.snapshot.read_bytes(), original)
        del self.accounts["partial"]
        with patch.object(directory.os, "replace", side_effect=OSError("test")):
            self.assertEqual(self.invoke(), 1)
        self.assertEqual(set(self.root.iterdir()), {self.snapshot, self.path})
        self.assertEqual(self.snapshot.read_bytes(), original)

    def test_uid_changed_between_enumeration_and_get(self):
        records = self.local_records()
        next(u for u in records if u.pw_name == "editor").pw_uid += 500
        with patch.object(self, "local_records", return_value=records):
            self.assertEqual(self.invoke(), 1)
        self.assertFalse(self.snapshot.exists())

    def test_group_ids_with_padding(self):
        self.accounts["Joana Ferré"] = record("Joana Ferré", 1071, "(  100) users\n( 2000 ) Disseny")
        self.assertEqual(self.invoke(), 0)
        self.assertEqual(json.loads(self.snapshot.read_bytes())["users"][1]["groups"], ["users", "Disseny"])

    def test_disabled_administrator_blocks_initial_activation_only(self):
        self.accounts["editor"] = record("editor", 1066, expired="1")
        self.assertEqual(self.invoke("--check"), 1)
        self.assertFalse(self.snapshot.exists())
        self.assertEqual(self.invoke(), 0)
        self.assertEqual([u["name"] for u in json.loads(self.snapshot.read_bytes())["users"]], ["Joana Ferré"])

    def test_permissions_and_dangerous_names(self):
        for label in ["../bad", "--get", "A\tB", "a\\b", "EDITOR"]:
            self.accounts[label] = record(label, 1337)
            self.assertEqual(self.invoke(), 1)
            del self.accounts[label]
        self.path.chmod(0o644)
        self.assertEqual(self.invoke(), 1)
        self.path.chmod(0o600)
        self.snapshot.symlink_to(self.path)
        self.assertEqual(self.invoke(), 1)
        self.assertEqual(json.loads(self.path.read_bytes()), self.config)
        self.assertTrue(self.snapshot.is_symlink())

    def test_configure_rejects_unknown_fields_and_paths(self):
        for value in [
            None, {}, {"file": "dsm-users.json"}, {"file": "/run/synotransfer/nas.key"},
            {**self.nas["directory"], "extra": True}, {**self.nas["directory"], "excludeUsers": "wrong"},
        ]:
            self.nas["directory"] = value
            with self.assertRaises(SystemExit):
                configure.check(self.config)
