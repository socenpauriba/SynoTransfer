[![SynoTransfer. Envia i demana fitxers amb el teu NAS Synology.](docs/cover-ca.png)](docs/installation.md)

<p align="center">
  <a href="https://github.com/socenpauriba/SynoTransfer/stargazers"><img alt="Estrelles a GitHub" src="https://img.shields.io/github/stars/socenpauriba/SynoTransfer?style=for-the-badge&amp;label=Estrelles&amp;labelColor=0c4036&amp;color=a5d595"></a>
  <a href="https://github.com/socenpauriba/SynoTransfer/forks"><img alt="Forks a GitHub" src="https://img.shields.io/github/forks/socenpauriba/SynoTransfer?style=for-the-badge&amp;label=Forks&amp;labelColor=0c4036&amp;color=a4f3d5"></a>
  <a href="https://github.com/socenpauriba/SynoTransfer/graphs/contributors"><img alt="Contribuïdors a GitHub" src="https://img.shields.io/github/contributors/socenpauriba/SynoTransfer?style=for-the-badge&amp;label=Contribu%C3%AFdors&amp;labelColor=0c4036&amp;color=ffb26f"></a>
  <a href="README.md"><img alt="Read in English" src="docs/english.svg"></a>
</p>

**SynoTransfer** permet enviar i demanar fitxers des del teu propi servidor. Pots enviar a un client un enllaç de descàrrega o demanar-li que pugi material a la carpeta d’un projecte del NAS Synology. Només li cal un navegador. Pot fer-ho sense tenir compte a DSM.

| Què vols fer? | Com funciona? |
|---|---|
| Enviar fitxers de l’ordinador | Pots compartir el lot quan s’han verificat tots els fitxers. Les còpies es conserven fins que l’enllaç caduca o el revoques. |
| Demanar fitxers | Tria la bústia o una carpeta on tant tu com el compte de servei pugueu escriure. SynoTransfer torna a llegir cada fitxer del NAS i en comprova el resum SHA-256 abans de generar el rebut. El remitent pot reintentar només els que han fallat. |
| Compartir originals del NAS | Pots publicar els canvis automàticament o aprovar-los abans. Per defecte s’hi inclouen els fitxers nous. Pots canviar aquesta opció a cada enllaç. |

Cada membre de l’equip entra amb el seu compte de Synology i un segon factor. L’administrador defineix els permisos, els límits dels enllaços i la imatge de marca. L’equip pot adaptar el disseny i el missatge de cada enviament o sol·licitud. Pots indicar qui hi té accés a `team` o [sincronitzar els comptes personals, els grups i els correus de DSM](docs/dsm-directory.md).

A **Administració → Polítiques** pots permetre enllaços sense caducitat per separat per als enviaments, les sol·licituds i les comparticions. Qui crea un enllaç actiu en pot [canviar la durada](docs/beta.md#caducitat-dels-enllaços) sense canviar-ne l’adreça.

El tauler, les pàgines públiques i els correus estan disponibles en català i anglès. Per enviar correus pots triar SMTP o Amazon SES. Per defecte, els missatges es queden a la bústia de proves.

## Instal·lació

La **[guia d’instal·lació amb Docker Compose](docs/installation.md)** explica com configurar File Station, PostgreSQL i HTTPS. Per defecte, el tauler s’obre a l’arrel del domini i els destinataris reben enllaços amb la ruta `/l/…`. Si vols reservar el tauler a la xarxa privada o a una VPN, afegeix un segon domini amb `panelURL`.

La [imatge de Docker](https://github.com/socenpauriba/SynoTransfer/pkgs/container/synotransfer) funciona a Linux amd64 i arm64. Pots [actualitzar el NAS amb els canvis validats de `main`](docs/updates.md) o descarregar una [versió concreta](https://github.com/socenpauriba/SynoTransfer/releases).

La versió `0.1.0-beta.1` és una beta. Les proves amb un NAS real han cobert pujades simultànies, lectures amb la sessió del tauler tancada i descàrregues parcials. Encara cal provar lots de centenars de gigabytes, el desplegament al NAS de destinació i l’enviament de correus amb comptes autoritzats.

## Compilació i proves

Calen Go 1.26.12 o posterior i Python 3.10 o posterior. El servidor utilitza PostgreSQL.

```sh
make all
bin/synotransfer version
make test
```

`make all` genera el binari i el paquet de codi font que serveix `/source`. Per crear paquets amb el binari, el codi i els avisos de llicència per a Linux (amd64 i arm64) i macOS (Apple Silicon), executa `make dist`.

## Documentació i contribucions

- [Funcionament, permisos i límits de la beta](docs/beta.md)
- [Operacions, incidències i restauració](docs/operations.md)
- [Proves locals i mesures amb el NAS](docs/testing.md)
- [Contribucions i traduccions](CONTRIBUTING.md)
- [Comunicació privada d’incidències de seguretat](SECURITY.md)
- [Estudi tècnic inicial](docs/initial-overview.md)

Per afegir una llengua, copia [locales/ca](locales/ca) en una carpeta nova. Tradueix els valors, conserva les variables i afegeix els fitxers a la [llista pública](.dockerignore). Executa `make all` i `go test -run TestCatalogs .` abans d’obrir una proposta de canvi.

## Llicència

SynoTransfer és un projecte independent de Synology. Es distribueix amb la [GNU AGPLv3](LICENSE) (`AGPL-3.0-only`). Els [avisos de tercers](licenses/README.md) acompanyen el paquet de codi font.
