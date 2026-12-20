"""Exercise Compose on a fresh GitHub-hosted runner with disposable credentials."""

import json
import os
from pathlib import Path
import subprocess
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


def main():
    require(
        os.getenv("GITHUB_ACTIONS") == "true" and os.getenv("RUNNER_ENVIRONMENT") == "github-hosted"
    )
    require(not Path("private").exists() and not Path("backups").exists())
    require(
        not update.command(
            "docker", "ps", "-aq", "--filter", "label=com.docker.compose.project=synotransfer"
        )
    )
    config = json.loads(Path("deploy/installation.example.json").read_text())
    configure.create(
        config,
        Path("private"),
        os.getuid() or 10001,
        os.getgid() or 10001,
        lambda _: "local-fixture-only",
    )
    first = build("st-local:first", "a", "1")
    second = build("st-local:second", "b", "1")
    broken = build("st-local:broken", "c", "1", broken=True)
    migration = build("st-local:migration", "d", "2")
    switch(first, install=True)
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
