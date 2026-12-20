"""Consulta anònima de versions de File Station a una IP privada autoritzada."""

import argparse
import http.client
import ipaddress
import json
import re
import socket
import ssl
import sys
import urllib.parse
from contextlib import closing

APIS = ("SYNO.API.Auth",) + tuple(
    "SYNO.FileStation." + name
    for name in (
        "Info", "List", "Search", "Thumb", "DirSize", "MD5", "CheckPermission",
        "Upload", "Download", "Sharing", "CreateFolder", "Rename", "CopyMove", "Compress",
    )
)
NETWORKS = tuple(map(ipaddress.IPv4Network, ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16")))
MAX_BODY = 256 * 1024
ROUTE = "/webapi/entry.cgi?" + urllib.parse.urlencode(
    {"api": "SYNO.API.Info", "version": 1, "method": "query", "query": ",".join(APIS)},
    safe=",",
)


class ProbeError(Exception):
    """Missatge que no conté dades del NAS."""


def endpoint(address, host, port):
    try:
        ip = ipaddress.IPv4Address(address)
    except ValueError:
        raise ProbeError("L’adreça ha de ser una IPv4.") from None
    if not any(ip in block for block in NETWORKS) or not 1 <= port <= 65535:
        raise ProbeError("Cal una IPv4 privada i un port entre 1 i 65535.")
    if host is None or host == str(ip):
        return str(ip), str(ip)
    label = r"[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?"
    if (len(host) > 253 or not re.search("[A-Za-z]", host)
            or not all(re.fullmatch(label, part) for part in host.split("."))):
        raise ProbeError("Escriu només el nom DNS del certificat, sense URL ni port.")
    return str(ip), host


def summarize(body):
    try:
        obj = json.loads(body.decode("utf-8"))
    except (ValueError, RecursionError):
        raise ProbeError("La resposta no és un document JSON vàlid.") from None
    if not isinstance(obj, dict) or obj.get("success") is not True:
        error = obj.get("error") if isinstance(obj, dict) else None
        code = error.get("code") if isinstance(error, dict) else None
        if type(code) is int and 0 <= code <= 99999:
            raise ProbeError(f"DSM ha retornat l’error {code}.")
        raise ProbeError("DSM no ha confirmat la consulta.")
    data = obj.get("data")
    if not isinstance(data, dict):
        raise ProbeError("Falta el catàleg d’API.")
    result = {}
    for api in APIS:
        if api not in data:
            continue
        row = data[api]
        if not isinstance(row, dict):
            raise ProbeError(f"Metadades inesperades de {api}.")
        lo, hi = row.get("minVersion"), row.get("maxVersion")
        if type(lo) is not int or type(hi) is not int or not 1 <= lo <= hi <= 999:
            raise ProbeError(f"Rang de versions invàlid per a {api}.")
        clean = {"minVersion": lo, "maxVersion": hi}
        # No es fan peticions a cap ruta retornada pel servidor.
        if row.get("path") in ("entry.cgi", "auth.cgi", "query.cgi"):
            clean["path"] = row["path"]
        if row.get("requestFormat") == "JSON":
            clean["requestFormat"] = "JSON"
        result[api] = clean
    if not result:
        raise ProbeError("No s’ha rebut cap de les API demanades.")
    return {"announced": result, "not_announced": [api for api in APIS if api not in result]}


class LocalHTTPS(http.client.HTTPSConnection):
    """Connexió directa a la IP indicada amb un únic nom per a TLS i HTTP."""

    def __init__(self, ip, name, port, context, timeout=8):
        super().__init__(name, port, timeout=timeout, context=context)
        self.ip = ip
        self.tls_context = context

    def connect(self):
        with socket.create_connection((self.ip, self.port), timeout=self.timeout) as tcp:
            self.sock = self.tls_context.wrap_socket(tcp, server_hostname=self.host)


def query(address, host=None, port=5001, ca_file=None):
    ip, name = endpoint(address, host, port)
    context = ssl.create_default_context(cafile=ca_file)
    context.minimum_version = ssl.TLSVersion.TLSv1_2
    with closing(LocalHTTPS(ip, name, port, context)) as http:
        http.request("GET", ROUTE, headers={"Accept": "application/json", "Connection": "close"})
        with http.getresponse() as response:
            if response.status != 200:
                raise ProbeError(f"HTTP {response.status}. Revisa el nom i el portal de DSM.")
            if response.headers.get_content_type() not in ("application/json", "text/plain"):
                raise ProbeError("El servei no ha retornat una resposta d’API.")
            body = response.read(MAX_BODY + 1)
            if len(body) > MAX_BODY:
                raise ProbeError("La resposta supera els 256 KiB.")
            return summarize(body)


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--ip", required=True, help="IPv4 privada del NAS")
    parser.add_argument("--host", help="Nom del certificat si no cobreix la IP")
    parser.add_argument("--port", type=int, default=5001, help="Port HTTPS de DSM")
    parser.add_argument("--ca-file", help="Fitxer PEM d’una autoritat local de confiança")
    args = parser.parse_args()
    try:
        result = query(args.ip, args.host, args.port, args.ca_file)
    except ProbeError as exc:
        print(exc, file=sys.stderr)
        return 2
    except ssl.SSLCertVerificationError:
        print("Certificat no vàlid. Revisa el nom, la cadena i les dates.", file=sys.stderr)
        return 3
    except (OSError, http.client.HTTPException, ValueError):
        print("No s’ha pogut completar la consulta HTTPS local.", file=sys.stderr)
        return 4
    print(json.dumps(result, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main())
