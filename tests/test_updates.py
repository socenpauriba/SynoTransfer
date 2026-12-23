import json
import os
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

from scripts import update

if __package__:
    from .docker_updates import established_peers
else:
    from docker_updates import established_peers


def image(ch, schema="a"):
    return update.Image("sha256:" + ch * 64, ch * 40, schema * 64)


class UpdateTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.addCleanup(os.chdir, Path.cwd())
        os.chdir(tmp.name)
        update.PRIVATE.mkdir(mode=0o700)
        (update.PRIVATE / "runtime.env").write_text("ST_UID=10001\n")
        self.before = image("1")
        self.after = image("2")
        update.record(update.PIN, self.before.tag)
        self.service = {
            "Id": "c" * 64,
            "Image": self.before.id,
            "State": {"Status": "running", "Health": {"Status": "healthy"}},
        }

        def replace(obj, name, **kwargs):
            item = patch.object(obj, name, **kwargs)
            self.addCleanup(item.stop)
            return item.start()

        self.cmd = replace(update, "command", return_value="ready")
        self.pull = replace(update, "pull", side_effect=lambda: self.after)
        self.inspect = replace(
            update.Image,
            "inspect",
            side_effect=lambda ref: self.before
            if ref in (self.before.id, self.before.tag)
            else self.after,
        )
        self.container = replace(update, "container", return_value=self.service)
        self.wait = replace(update, "wait_healthy")
        self.backup = replace(update, "backup")

    def calls(self, *prefix):
        return [c.args for c in self.cmd.call_args_list if c.args[: len(prefix)] == prefix]

    def test_idle_only(self):
        self.cmd.return_value = "busy"
        update.update()
        self.assertEqual(update.PIN.read_text().strip(), self.before.tag)
        self.assertFalse(update.PENDING.exists())
        self.assertFalse(self.calls("docker", "stop"))
        self.wait.assert_not_called()

    def test_stopped_service_and_disabled_scheduler(self):
        self.service["State"]["Status"] = "exited"
        update.update()
        self.pull.assert_not_called()
        self.cmd.assert_not_called()

    def test_download_only(self):
        update.update(check=True)
        self.assertEqual(update.PIN.read_text().strip(), self.before.tag)
        self.cmd.assert_not_called()

    def test_same_id_is_a_noop(self):
        self.after = self.before
        update.update()
        self.cmd.assert_not_called()

    def test_green(self):
        update.update()
        self.assertEqual(update.PIN.read_text().strip(), self.after.tag)
        self.assertEqual(update.PIN.stat().st_mode & 0o777, 0o600)
        self.wait.assert_called_once_with("app", self.after)
        self.backup.assert_not_called()
        (stop,) = self.calls("docker", "stop")
        self.assertEqual(stop[-1], self.service["Id"])
        (up,) = self.calls(update.COMPOSE, "up")
        self.assertEqual(up[-1], "app")
        self.assertIn("--no-deps", up)
        self.assertIn("--no-build", up)
        self.assertNotIn("db", up)
        self.assertFalse(update.PENDING.exists())

    def test_bad_release_is_not_retried_on_every_run(self):
        self.wait.side_effect = [update.UpdateError("health"), None]
        with self.assertRaisesRegex(update.UpdateError, "recuperat"):
            update.update()
        self.assertEqual(update.PIN.read_text().strip(), self.before.tag)
        self.wait.assert_called_with("app", self.before)
        self.assertFalse(update.PENDING.exists())
        with self.assertRaisesRegex(update.UpdateError, "retry"):
            update.update()
        self.assertEqual(len(self.calls("docker", "stop")), 1)
        self.wait.side_effect = None
        update.update(retry=True)
        self.assertFalse(update.FAILED.exists())

    def test_database_change_requires_snapshot(self):
        self.after = image("2", "b")
        self.backup.side_effect = update.UpdateError("disk")
        with self.assertRaisesRegex(update.UpdateError, "recuperat"):
            update.update()
        self.wait.assert_called_once_with("app", self.before)
        self.assertEqual(update.PIN.read_text().strip(), self.before.tag)

    def test_no_blind_database_restore(self):
        self.after = image("2", "b")
        self.wait.side_effect = update.UpdateError("health")
        with self.assertRaisesRegex(update.UpdateError, "migració"):
            update.update()
        self.backup.assert_called_once()
        journal = json.loads(update.PENDING.read_text())
        self.assertEqual(journal["from"], self.before.tag)
        self.assertEqual(journal["to"], self.after.tag)
        self.assertEqual(journal["backup"], str(self.backup.call_args.args[0]))
        with self.assertRaisesRegex(update.UpdateError, "inacabat"):
            update.update()
        self.assertEqual(len(self.calls(update.COMPOSE, "up")), 1)

    def test_registry_error_does_not_stop_application(self):
        self.pull.side_effect = update.UpdateError("registry")
        with self.assertRaisesRegex(update.UpdateError, "registry"):
            update.update()
        self.cmd.assert_not_called()

    def test_manual_install_cannot_overwrite(self):
        with self.assertRaisesRegex(update.UpdateError, "ja té"):
            update.update(install=True)
        self.cmd.assert_not_called()

    def test_no_wrong_pin(self):
        update.record(update.PIN, self.after.tag)
        with self.assertRaisesRegex(update.UpdateError, "coincideix"):
            update.update()
        self.pull.assert_not_called()

    def test_unexpected_or_failed_gate_does_not_restart(self):
        self.cmd.return_value = "unknown"
        with self.assertRaisesRegex(update.UpdateError, "confirmat"):
            update.update()
        self.assertFalse(self.calls("docker", "stop"))
        self.assertFalse(update.PENDING.exists())


class NetworkTest(unittest.TestCase):
    def test_established_proxy_connections(self):
        def word(address):
            return int.from_bytes(bytes(address), sys.byteorder).to_bytes(4, "big").hex()

        peer = word([172, 30, 84, 1])
        mapped = "0" * 16 + word([0, 0, 255, 255]) + peer
        other = word([172, 30, 84, 4])
        table = f"""sl local_address rem_address st
  1: 00000000:2120 {peer}:AF10 01
  2: 00000000000000000000000000000000:2120 {mapped}:AF20 01
  3: 00000000:2120 {other}:AF30 06
  4: 00000000:2121 {other}:AF40 01"""
        self.assertEqual(list(established_peers(table, 8480)), ["172.30.84.1", "172.30.84.1"])
        self.assertEqual(list(established_peers(table, 8481)), ["172.30.84.4"])


class ImageTest(unittest.TestCase):
    def test_provenance_fields(self):
        img = image("c")
        labels = {
            "org.opencontainers.image.source": update.SOURCE,
            "org.opencontainers.image.revision": img.revision,
            "io.synotransfer.schema": img.schema,
        }
        with patch.object(update, "command") as cmd:
            cmd.return_value = json.dumps([{"Id": img.id, "Config": {"Labels": labels}}])
            self.assertEqual(update.Image.inspect(update.CHANNEL), img)
            for key in labels:
                cmd.return_value = json.dumps(
                    [{"Id": img.id, "Config": {"Labels": {**labels, key: "wrong"}}}]
                )
                with self.assertRaises(update.UpdateError):
                    update.Image.inspect(update.CHANNEL)

    def test_only_a_signed_digest_is_accepted(self):
        img = image("c")
        repository = update.CHANNEL.rsplit(":", 1)[0]
        good, other = (repository + "@sha256:" + c * 64 for c in "de")
        info = {
            "Id": img.id,
            "RepoDigests": ["example.org/copy@sha256:" + "f" * 64, other, good],
            "Config": {
                "Labels": {
                    "org.opencontainers.image.source": update.SOURCE,
                    "org.opencontainers.image.revision": img.revision,
                    "io.synotransfer.schema": img.schema,
                }
            },
        }
        valid = {good}
        checked = []

        def docker(*args, **kwargs):
            if args[:3] == ("docker", "image", "inspect"):
                return json.dumps([info])
            if args[:2] == ("docker", "run"):
                self.assertIn("@sha256:", args[args.index("verify") - 1])
                self.assertIn(
                    "--certificate-identity=https://github.com/socenpauriba/SynoTransfer"
                    "/.github/workflows/test.yml@refs/heads/main",
                    args,
                )
                self.assertIn("--certificate-oidc-issuer=https://token.actions.githubusercontent.com", args)
                checked.append(args[-1])
                if args[-1] not in valid:
                    raise update.UpdateError("cosign")
            return ""

        with patch.object(update, "command", side_effect=docker):
            self.assertEqual(update.pull(), img)
            self.assertEqual(checked, [other, good])
            with patch.object(update.Image, "inspect", side_effect=[img, image("e")]):
                with self.assertRaisesRegex(update.UpdateError, "canviat"):
                    update.pull()
            valid.clear()
            with self.assertRaisesRegex(update.UpdateError, "signatura"):
                update.pull()
            info["RepoDigests"] = ["example.org/copy@sha256:" + "f" * 64]
            with self.assertRaisesRegex(update.UpdateError, "resum"):
                update.pull()

    def test_refuse_another_compose_project(self):
        cid = "b" * 64
        labels = {
            "com.docker.compose.service": "app",
            "com.docker.compose.project.working_dir": "/somewhere-else",
        }
        with patch.object(
            update, "command", side_effect=[cid, json.dumps([{"Config": {"Labels": labels}}])]
        ):
            with self.assertRaisesRegex(update.UpdateError, "altra"):
                update.container()
