# SynoTransfer

SynoTransfer permet enviar fitxers des de l’ordinador, compartir originals d’un NAS Synology i demanar material amb un enllaç. L’equip entra al tauler amb el compte de Synology i un segon factor. Els destinataris fan servir la pàgina de l’enllaç sense entrar a DSM.

La versió `0.1.0-beta.1` funciona amb File Station i PostgreSQL. Es pot instal·lar en un entorn propi. La interfície i els correus estan disponibles en català i anglès.

| Operació | Què passa amb els fitxers |
|---|---|
| Enviar | SynoTransfer conserva una còpia temporal fins que caduca o es retira l’enllaç. Només es publica el lot complet i verificat. |
| Demanar | Cada fitxer es desa a la bústia o a la carpeta escollida. El remitent pot consultar els rebuts i reintentar només els fitxers que han fallat. |
| Compartir | Es llegeixen els originals del NAS. Es pot exigir una aprovació per als canvis i excloure els fitxers nous de cada carpeta. |

L’administrador defineix la marca de la instal·lació i els límits dels enllaços. L’equip pot adaptar l’aspecte i el missatge de cada enviament o sol·licitud. El correu admet SMTP i Amazon SES. Fins que se selecciona un proveïdor, els missatges es queden a la bústia de proves.

## Instal·lació

La [guia d’instal·lació](docs/installation.md) explica com preparar els comptes, generar els secrets, arrencar Docker Compose i separar els dos orígens HTTPS. Per executar el servidor directament calen Go 1.26 o posterior i PostgreSQL. Les utilitats de configuració i proves requereixen Python 3.10 o posterior.

```sh
make all
bin/synotransfer version
make test
```

`make all` genera el binari i el paquet de codi font que serveix `/source`. Per crear paquets amb el binari, el codi i els avisos de llicència per a Linux (amd64 i arm64) i macOS (Apple Silicon), executa `make dist`. La [guia de proves](docs/testing.md) permet executar els tres circuits amb fitxers de mostra en una instal·lació local aïllada.

## Ús i manteniment

- [Funcionament, rols i límits de la beta](docs/beta.md)
- [Operacions, incidències i restauració](docs/operations.md)
- [Proves executades i validacions pendents](docs/testing.md)
- [Contribucions i traduccions per PR](CONTRIBUTING.md)
- [Comunicació privada d’incidències de seguretat](SECURITY.md)

La prova amb un NAS real ha cobert aportacions simultànies, lectures amb la sessió personal tancada i baixades parcials. Encara cal mesurar lots de centenars de gigabytes, validar el desplegament amb Docker al dispositiu de destinació i comprovar els proveïdors de correu amb comptes autoritzats. L’[estudi inicial](docs/initial-overview.md) es conserva com a antecedent tècnic.

## Llicència

El projecte es distribueix amb la [GNU AGPLv3](LICENSE) (`AGPL-3.0-only`). Els [avisos de tercers](licenses/README.md) acompanyen el paquet de codi font. SynoTransfer és un projecte independent de Synology.
