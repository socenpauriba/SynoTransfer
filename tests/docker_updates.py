"""Exercise Compose on a fresh GitHub-hosted runner with disposable credentials."""

from http.client import HTTPConnection
import ipaddress
import json
import os
from pathlib import Path
import secrets
import struct
import subprocess
import sys
from unittest.mock import patch

from scripts import backup, configure, update


def require(ok):
    if not ok:
        raise RuntimeError("Unexpected state in the isolated Compose project")


def build(tag, revision, schema, broken=False):
    # Reuse the already tested application. Only metadata changes between the
    # fixtures. The failure fixture exits on startup but passes validate-config.
    source = (
        "FROM st-local:test\n"
        f"LABEL org.opencontainers.image.source={update.SOURCE}\n"
        f"LABEL org.opencontainers.image.revision={revision * 40}\n"
        f"LABEL io.synotransfer.schema={schema * 64}\n"
    )
    if broken:
        source += 'CMD ["version"]\n'
    subprocess.run(
        ["docker", "build", "--no-cache", "-t", tag, "-"], input=source, text=True, check=True
    )
    return update.Image.inspect(tag)


def switch(image, **kwargs):
    # Substitute only the remote pull. All health checks, pins, container
    # transitions, Postgres dumps and recovery steps use the real Docker daemon.
    with patch.object(update, "pull", return_value=image):
        update.update(**kwargs)


def established_peers(table, port):
    # Linux lists each 32-bit word in host byte order, including IPv4-mapped IPv6.
    for row in table.splitlines():
        fields = row.split()
        if len(fields) < 4 or fields[3] != "01" or not fields[1].endswith(f":{port:04X}"):
            continue
        raw = fields[2].split(":")[0]
        addr = ipaddress.ip_address(
            b"".join(struct.pack("=I", int(raw[i : i + 8], 16)) for i in range(0, len(raw), 8))
        )
        yield str(getattr(addr, "ipv4_mapped", None) or addr)


def check_proxy(config):
    app = update.container()
    gateway = "172.30.84.1"
    require(config["trustedProxies"] == [gateway])
    network = app["NetworkSettings"]["Networks"][os.environ["COMPOSE_PROJECT_NAME"] + "_frontend"]
    require(network["Gateway"] == gateway and network["IPPrefixLen"] == 24)
    # Keep a real HTTP connection open through the host's published port. Read
    # only the app network namespace using the already pulled Alpine image.
    client = HTTPConnection("127.0.0.1", 8480, timeout=10)
    try:
        client.request("GET", "/healthz", headers={"Host": "send.example.org", "X-Real-IP": "192.0.2.5"})
        response = client.getresponse()
        require(response.status == 200 and json.loads(response.read())["ok"])
        table = update.command(
            "docker", "run", "--rm", "--network=container:" + app["Id"],
            "--user=65532:65532", "--cap-drop=ALL", "--security-opt=no-new-privileges",
            "--entrypoint=/bin/cat", update.container("db")["Image"],
            "/proc/net/tcp", "/proc/net/tcp6",
        )
        peers = list(established_peers(table, 8480))
        if peers != [gateway]:
            raise RuntimeError(f"Expected a connection from {gateway}, got {peers}")
        print(f"Host proxy connection received from {gateway} on port 8480.", flush=True)
    finally:
        client.close()


def main():
    require(
        os.getenv("GITHUB_ACTIONS") == "true" and os.getenv("RUNNER_ENVIRONMENT") == "github-hosted"
    )
    require(not Path("private").exists() and not Path("backups").exists())
    project = "st-check-" + secrets.token_hex(6)
    for name in ("synotransfer", project):
        require(
            not update.command(
                "docker", "ps", "-aq", "--filter", "label=com.docker.compose.project=" + name
            )
        )
    os.environ["COMPOSE_PROJECT_NAME"] = project
    config = json.loads(Path("deploy/installation.example.json").read_text())
    configure.create(
        config,
        Path("private"),
        os.getuid() or 10001,
        os.getgid() or 10001,
        lambda _: "local-fixture-only",
    )
    if sys.argv[1:] == ["--candidate"]:
        # Pull the real multi-platform candidate through the same Docker path
        # as the NAS. This worker has no access to the other job's local images.
        update.CHANNEL = os.environ["IMAGE"] + ":sha-" + os.environ["GITHUB_SHA"]
        update.SOURCE = os.environ["GITHUB_SERVER_URL"] + "/" + os.environ["GITHUB_REPOSITORY"]
        update.update(install=True)
        current = update.container()
        actual = update.Image.inspect(current["Image"])
        expected = os.environ["IMAGE"] + "@" + os.environ["DIGEST"]
        require(expected in update.published_digest(update.CHANNEL))
        require(update.Image.inspect(expected) == actual and update.signed(expected))
        require(actual.revision == os.environ["GITHUB_SHA"])
        require(actual.schema == os.environ["SCHEMA"])
        require(update.PIN.read_text().strip() == actual.tag)
        check_proxy(config)
        update.update()
        require(update.container()["Id"] == current["Id"])
        print("Registry candidate installed, healthy and unchanged on second check.")
        return
    require(len(sys.argv) == 1)
    first = build("st-local:first", "a", "1")
    second = build("st-local:second", "b", "1")
    broken = build("st-local:broken", "c", "1", broken=True)
    migration = build("st-local:migration", "d", "2")
    switch(first, install=True)
    check_proxy(config)
    db = update.container("db")["Id"]
    app = update.container()["Id"]
    switch(first)
    require(update.container()["Id"] == app)
    switch(second)
    require(update.container()["Image"] == second.id and update.container()["Id"] != app)
    try:
        switch(broken)
    except update.UpdateError:
        require(update.FAILED.read_text().strip() == broken.id)
    else:
        raise RuntimeError("Broken app passed the health check")
    require(update.healthy(update.container()) and update.container()["Image"] == second.id)
    switch(migration)
    require(update.container()["Image"] == migration.id)
    require(update.container("db")["Id"] == db)
    require(update.PIN.read_text().strip() == migration.tag and not update.PENDING.exists())
    (folder,) = Path("backups").iterdir()
    backup.verify(folder)
    update.command(update.COMPOSE, "stop", "app")
    switch(first)
    require(not update.container() and update.container(stopped=True)["Image"] == migration.id)
    print("Compose update, rollback, migration backup and stopped service verified.")


if __name__ == "__main__":
    main()
