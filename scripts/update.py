#!/usr/bin/env python3
"""Install or update only the SynoTransfer Compose service on a Linux host."""

import argparse
from dataclasses import dataclass
import fcntl
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
PRIVATE = Path("private")
PIN = PRIVATE / "image.ref"
PENDING = PRIVATE / "update.pending"
FAILED = PRIVATE / "update.failed"
SOURCE = "https://github.com/socenpauriba/SynoTransfer"
CHANNEL = "ghcr.io/socenpauriba/synotransfer:main"
COMPOSE = "scripts/compose"
# The verifier is a fixed image. Its digest changes only with this script.
COSIGN = (
    "ghcr.io/sigstore/cosign/cosign:v3.1.7"
    "@sha256:14c59b6bf8c81a92558aef3628978860e0ca4997797cff8d1bb363d61266134d"
)


class UpdateError(Exception):
    pass


def require(condition, message):
    if not condition:
        raise UpdateError(message)


def command(*args, image=None, timeout=120):
    env = os.environ.copy()
    env.pop("ST_IMAGE", None)
    if image:
        env["ST_IMAGE"] = image
    try:
        # Never echo Docker inspect, configuration, logs or credentials to a DSM task.
        return subprocess.run(
            args,
            env=env,
            stdin=subprocess.DEVNULL,
            capture_output=True,
            text=True,
            timeout=timeout,
            check=True,
        ).stdout.strip()
    except (OSError, subprocess.SubprocessError) as exc:
        raise UpdateError(f"Ha fallat l’ordre {Path(args[0]).name} {args[1]}.") from exc


def record(path, value):
    with tempfile.NamedTemporaryFile(mode="w", dir=PRIVATE, delete=False) as out:
        temp = Path(out.name)
        try:
            out.write(value + "\n")
            out.flush()
            os.fsync(out.fileno())
            os.replace(temp, path)
        finally:
            temp.unlink(missing_ok=True)


@dataclass(frozen=True)
class Image:
    id: str
    revision: str
    schema: str

    @property
    def tag(self):
        # A local content-specific tag avoids re-resolving a moving channel in Compose.
        return "synotransfer:st-" + self.id.removeprefix("sha256:")

    @classmethod
    def inspect(cls, ref):
        (info,) = json.loads(command("docker", "image", "inspect", ref))
        labels = info["Config"].get("Labels") or {}
        origin = labels.get("org.opencontainers.image.source", "")
        revision = labels.get("org.opencontainers.image.revision", "")
        schema = labels.get("io.synotransfer.schema", "")
        require(
            origin.lower() == SOURCE.lower()
            and re.fullmatch("sha256:[a-f0-9]{64}", info["Id"])
            and re.fullmatch("[a-f0-9]{40}", revision)
            and re.fullmatch("[a-f0-9]{64}", schema),
            "La imatge no té les dades de publicació de SynoTransfer.",
        )
        return cls(info["Id"], revision, schema)


def published_digest(ref):
    repository = ref.rsplit(":", 1)[0]
    (info,) = json.loads(command("docker", "image", "inspect", ref))
    found = [d for d in info.get("RepoDigests") or [] if d.startswith(repository + "@")]
    # Several registry entries can share one local image. Any verified one
    # proves its content, but an unexpected list is not worth guessing about.
    require(
        found and all(re.fullmatch(".+@sha256:[a-f0-9]{64}", d) for d in found),
        "El registre no ha indicat el resum de la imatge.",
    )
    return found


def signed(ref):
    # Labels can be copied to any image. This checks that the publishing
    # workflow of the main branch, and nobody else, signed this exact digest.
    try:
        command(
            "docker",
            "run",
            "--rm",
            "--cap-drop=ALL",
            "--security-opt=no-new-privileges",
            COSIGN,
            "verify",
            "--certificate-oidc-issuer=https://token.actions.githubusercontent.com",
            f"--certificate-identity={SOURCE}/.github/workflows/test.yml@refs/heads/main",
            ref,
            timeout=300,
        )
    except UpdateError:
        return False
    return True


def pull():
    command("docker", "pull", CHANNEL, timeout=900)
    image = Image.inspect(CHANNEL)
    command("docker", "pull", COSIGN, timeout=900)
    ref = next((d for d in published_digest(CHANNEL) if signed(d)), None)
    require(ref, "No s’ha pogut verificar la signatura de la imatge. Es manté la versió actual.")
    require(Image.inspect(ref) == image, "La imatge ha canviat durant la verificació.")
    return image


def container(service="app", *, stopped=False):
    opts = ["--all"] if stopped else []
    cid = command(COMPOSE, "ps", *opts, "-q", service)
    if not cid:
        return None
    require(re.fullmatch("[a-f0-9]{12,64}", cid), "S’esperava un únic contenidor.")
    (info,) = json.loads(command("docker", "container", "inspect", cid))
    labels = info["Config"].get("Labels") or {}
    require(
        labels.get("com.docker.compose.service") == service
        and labels.get("com.docker.compose.project.working_dir") == str(ROOT),
        "El contenidor pertany a una altra instal·lació.",
    )
    return info


def healthy(info):
    return info["State"].get("Health", {}).get("Status") == "healthy"


def wait_healthy(service, expected=None):
    until = time.monotonic() + 150
    while time.monotonic() < until:
        info = container(service, stopped=True)
        require(
            info and info["State"]["Status"] in ("running", "created"),
            f"El servei {service} no s’ha iniciat.",
        )
        if expected:
            require(info["Image"] == expected.id, "Docker ha iniciat una imatge diferent.")
        if healthy(info):
            return
        require(
            info["State"].get("Health", {}).get("Status") != "unhealthy",
            f"El servei {service} no respon correctament.",
        )
        time.sleep(2)
    raise UpdateError(f"S’ha esgotat el temps d’espera de {service}.")


def activate(image):
    command(
        COMPOSE, "up", "-d", "--no-build", "--pull", "never", "--no-deps", "app", image=image.tag
    )
    wait_healthy("app", image)
    record(PIN, image.tag)


def backup(folder):
    for action in ("backup", "verify"):
        command(
            sys.executable,
            "-B",
            "scripts/backup.py",
            action,
            str(folder),
            "--compose",
            timeout=24 * 3600,
        )


def update(*, install=False, check=False, retry=False):
    require((PRIVATE / "runtime.env").is_file(), "Primer cal crear el perfil de la instal·lació.")
    require(not PENDING.exists(), "Hi ha un canvi inacabat. Revisa private/update.pending.")
    current = container(stopped=True)
    old = None
    if install:
        require(not current and not PIN.exists(), "Aquesta instal·lació ja té una aplicació.")
        container("db", stopped=True)  # Reject a different project with the same name.
    elif not check:
        if not current or current["State"]["Status"] == "exited":
            print("L’aplicació està aturada. Es manté aturada.")
            return
        require(
            healthy(current) and current["State"]["Status"] == "running",
            "Revisa l’estat de l’aplicació abans d’actualitzar-la.",
        )
        old = Image.inspect(current["Image"])
        require(
            PIN.is_file() and PIN.read_text().strip() == old.tag and old.id == current["Image"],
            "La versió en execució no coincideix amb private/image.ref.",
        )
        require(container("db") is not None, "PostgreSQL està aturat.")

    new = pull()
    short = new.revision[:12]
    if current and current["Image"] == new.id:
        print(f"SynoTransfer ja està al dia ({short}).")
        return
    if check:
        print(f"Versió disponible a main ({short}).")
        return
    if not retry and FAILED.exists() and FAILED.read_text().strip() == new.id:
        raise UpdateError(f"El canvi {short} ja ha fallat. Revisa’l abans de fer servir --retry.")

    command("docker", "image", "tag", new.id, new.tag)
    require(Image.inspect(new.tag) == new, "La imatge local ha canviat.")
    command(COMPOSE, "run", "--rm", "--no-deps", "-T", "app", "validate-config", image=new.tag)
    if install:
        command(COMPOSE, "up", "-d", "db", image=new.tag, timeout=900)
        wait_healthy("db")
        activate(new)
        print(f"SynoTransfer instal·lat ({short}). Comprova l’accés a File Station.")
        return

    require(Image.inspect(old.tag) == old, "La imatge anterior ja no es pot recuperar.")
    migration = old.schema != new.schema
    folder = Path("backups") / (time.strftime("%Y%m%d-%H%M%S") + "-" + short)
    # Pin the container ID, both to avoid switching instances and to keep the
    # local update gate closed between the last idle check and the stop.
    require(container()["Id"] == current["Id"], "Ha canviat el contenidor en execució.")
    state = command("docker", "exec", current["Id"], "/synotransfer", "prepare-update", timeout=12)
    if state == "busy":
        print("Hi ha activitat. S’ajorna l’actualització fins a la propera comprovació.")
        return
    require(state == "ready", "L’aplicació no ha confirmat que es pugui aturar.")
    record(
        PENDING,
        json.dumps({"from": old.tag, "to": new.tag, "backup": str(folder) if migration else None}),
    )
    switching = False
    try:
        command("docker", "stop", "--time", "40", current["Id"], timeout=60)
        if migration:
            backup(folder)
        switching = True
        activate(new)
    except (UpdateError, OSError, ValueError, KeyError) as exc:
        record(FAILED, new.id)
        if migration and switching:
            raise UpdateError(
                f"Revisa la migració i la còpia {folder}. No s’ha restaurat la base de dades."
            ) from exc
        activate(old)
        PENDING.unlink()
        raise UpdateError(
            f"Ha fallat {short}. S’ha recuperat la versió {old.revision[:12]}."
        ) from exc
    PENDING.unlink()
    FAILED.unlink(missing_ok=True)
    print(f"SynoTransfer actualitzat ({short}).")
    if migration:
        print(f"Còpia verificada a {folder}.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    action = parser.add_mutually_exclusive_group()
    action.add_argument("--install", action="store_true", help="Primera instal·lació")
    action.add_argument(
        "--check", action="store_true", help="Descarrega i comprova sense reiniciar"
    )
    action.add_argument("--retry", action="store_true", help="Torna a provar una versió fallida")
    args = parser.parse_args()
    os.chdir(ROOT)
    os.umask(0o077)
    require(PRIVATE.is_dir() and not PRIVATE.is_symlink(), "Falta la carpeta privada.")
    with (PRIVATE / "update.lock").open("a") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            print("Ja hi ha una comprovació en curs.")
            return
        update(**vars(args))


if __name__ == "__main__":
    try:
        main()
    except UpdateError as error:
        print(error, file=sys.stderr)
        sys.exit(1)
    except (OSError, KeyError, TypeError, ValueError) as error:
        print("Revisa la instal·lació i l’estat de Docker.", type(error).__name__, file=sys.stderr)
        sys.exit(1)
