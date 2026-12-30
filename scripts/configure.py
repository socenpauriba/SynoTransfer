#!/usr/bin/env python3
"""Bootstrap a private, rootless Compose installation. Never print secrets."""

import argparse
from getpass import getpass
import ipaddress
import json
import os
from pathlib import Path
import secrets
from urllib.parse import urlparse


def prompt(label):
    value = getpass(label + "  ")
    if not value or any(c in value for c in "\x00\r\n"):
        raise SystemExit("El valor és buit o conté salts de línia.")
    return value


def check(config):
    if (
        config["mode"] != "synology"
        or config["private"] != "0.0.0.0:8480"
        or config["public"] != "0.0.0.0:8481"
        or config["staging"] != "/var/lib/synotransfer"
    ):
        raise SystemExit("Cal conservar les rutes i els ports interns del model de Compose.")
    nas = config["nas"]
    if any(not isinstance(nas.get(k, False), bool) for k in ("sharedInbox", "discoverShares")):
        raise SystemExit("Els valors de sharedInbox i discoverShares han de ser true o false.")
    if not ipaddress.ip_address(nas["ip"]).is_private or not nas["host"] or not nas["service"]:
        raise SystemExit("Comprova la IP privada, el certificat i el compte de servei.")
    urls = [config["publicURL"]]
    if "panelURL" in config:
        urls.append(config["panelURL"])
    hosts = set()
    for value in urls:
        if not isinstance(value, str):
            raise SystemExit("Revisa les URL HTTPS de la instal·lació.")
        v = urlparse(value)
        if (
            v.scheme != "https"
            or not v.hostname
            or v.username is not None
            or value != "https://" + v.netloc
            or any(c.isspace() for c in value)
        ):
            raise SystemExit("Introdueix una URL HTTPS sense ruta ni barra al final.")
        host = v.hostname.rstrip(".")
        if host in hosts:
            raise SystemExit("Omet panelURL per utilitzar un sol domini.")
        hosts.add(host)
    if not any(m.get("admin") and not m.get("disabled") for m in config["team"].values()):
        raise SystemExit("Falta un administrador de SynoTransfer.")
    if any(n.casefold() == nas["service"].casefold() for n in config["team"]):
        raise SystemExit("El compte tècnic ha de quedar fora de l’equip.")
    base = "/run/synotransfer/"
    if "directory" in nas:
        directory = nas["directory"]
        keys = {"excludeUsers", "excludeGroups", "publishGroups"}
        if (
            not isinstance(directory, dict)
            or directory.get("file") != base + "dsm-users.json"
            or set(directory) - keys - {"file"}
            or any(
                not isinstance(directory.get(k, []), list)
                or not all(isinstance(s, str) and s.strip() for s in directory.get(k, []))
                for k in keys
            )
        ):
            raise SystemExit("Revisa la ruta i les llistes de nas.directory.")
    if "virusTotal" in config and config["virusTotal"] != {"keyFile": base + "virustotal.key"}:
        raise SystemExit("Revisa la ruta de virusTotal.keyFile.")
    smtp, ses = config["mail"].get("smtp", {}), config["mail"].get("ses", {})
    for key, name in [
        (config["databaseFile"], "database"),
        (config["masterKeyFile"], "master"),
        (nas["passwordFile"], "nas"),
        (smtp.get("passwordFile", base + "smtp.key"), "smtp"),
        (ses.get("credentialsFile", base + "ses.key"), "ses"),
    ]:
        if key != base + name + ".key":
            raise SystemExit("Conserva els noms de fitxer del model per als secrets.")
    if smtp.get("host") and smtp.get("tls") not in ("tls", "starttls"):
        raise SystemExit("El servidor SMTP ha d’admetre TLS o STARTTLS.")


def create(config, directory, uid, gid, ask=prompt):
    check(config)
    if uid <= 0 or gid <= 0:
        raise SystemExit("L’aplicació necessita un UID i un GID diferents de zero.")
    if os.getuid() and (uid != os.getuid() or gid != os.getgid()):
        raise SystemExit("Cal utilitzar l’UID i el GID del teu usuari.")
    if directory.exists() or directory.is_symlink():
        raise SystemExit("La carpeta privada ja existeix. No s’ha modificat cap fitxer.")
    db_role = secrets.token_urlsafe(36)
    data = {
        "config.local.json": json.dumps(config, indent=2, ensure_ascii=False) + "\n",
        "master.key": secrets.token_urlsafe(32),
        "database.key": "host=db dbname=synotransfer user=st_app sslmode=disable password="
        + db_role,
        "nas.key": ask("Contrasenya del compte de servei del NAS"),
    }
    smtp, ses = config["mail"].get("smtp", {}), config["mail"].get("ses", {})
    if smtp.get("host") and smtp.get("user"):
        data["smtp.key"] = ask("Contrasenya SMTP")
    if ses.get("region"):
        data["ses.key"] = json.dumps(
            {
                "AccessKeyID": ask("Identificador de la clau d’Amazon SES"),
                "SecretAccessKey": ask("Clau secreta d’Amazon SES"),
            }
        )
    if "virusTotal" in config:
        data["virustotal.key"] = ask("Clau de l’API de VirusTotal")
    directory.mkdir(mode=0o700)
    for sub in ("app", "spool", "db"):
        (directory / sub).mkdir(mode=0o700)

    def write(path, content, mode):
        with path.open("x", encoding="utf-8") as f:
            f.write(content)
            f.flush()
            os.fsync(f.fileno())
        path.chmod(mode)

    for name, value in data.items():
        write(directory / "app" / name, value, 0o600)
    # The postgres user in the DB container reads each read-only secret bind.
    # The enclosing host directories are private (0700).
    write(directory / "db/bootstrap.key", secrets.token_urlsafe(36), 0o444)
    write(directory / "db/role.key", db_role, 0o444)
    write(directory / "runtime.env", f"ST_UID={uid}\nST_GID={gid}\n", 0o600)
    if os.getuid() == 0:
        for path in [*(directory / "app").iterdir(), directory / "app", directory / "spool"]:
            os.chown(path, uid, gid, follow_symlinks=False)


if __name__ == "__main__":
    os.umask(0o077)
    parser = argparse.ArgumentParser()
    parser.add_argument("spec", type=Path)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--uid", type=int, default=os.getuid() or 10001)
    parser.add_argument("--gid", type=int, default=os.getgid() or 10001)
    args = parser.parse_args()
    settings = json.loads(args.spec.read_text(encoding="utf-8"))
    check(settings)
    if args.check:
        print("El model és vàlid per a Compose.")
    else:
        if any(
            "example.org" in str(settings.get(key, ""))
            for key in ["team", "mail", "nas", "panelURL", "publicURL"]
        ):
            raise SystemExit("Substitueix les dades fictícies del model abans de crear el perfil.")
        create(settings, Path("private"), args.uid, args.gid)
        print(
            "Perfil privat creat. El correu queda en mode de proves fins que l’activis al tauler."
        )
