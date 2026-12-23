# Actualitzacions de SynoTransfer al NAS

El canal [`main`](https://github.com/socenpauriba/SynoTransfer/pkgs/container/synotransfer) segueix els canvis de la branca principal que superen les proves. El NAS consulta el registre de GitHub i descarrega la imatge. Pots fer-ho sense donar a GitHub accés a la xarxa del NAS ni desar-hi cap clau de GitHub.

## Primera instal·lació

Prepara els comptes, els noms HTTPS i `installation.json` segons la [guia d’instal·lació](installation.md). Fes servir una carpeta privada en un volum persistent. Només les persones que administren el desplegament han de poder modificar el codi, el perfil o els scripts. L’accés al [motor de Docker](https://docs.docker.com/engine/security/) permet controlar el servidor.

Des de la carpeta que conté `compose.yaml`, comprova que tens accés a Docker, Docker Compose v2 i Python 3.10 o posterior. El paquet admet Linux amd64 i arm64. Les dues primeres ordres de configuració només calen si encara no has creat `private/`.

```sh
python3 -B scripts/configure.py --check installation.json
python3 -B scripts/configure.py installation.json
scripts/compose config --quiet
python3 -B scripts/update.py --install
scripts/compose ps
scripts/compose run --rm app enroll-code NOM
scripts/compose run --rm app check
```

`--install` baixa la imatge de `main`, comprova el perfil i arrenca PostgreSQL i l’aplicació. Quan l’aplicació respon, desa la referència de la imatge local a `private/image.ref`. Fes servir `scripts/compose` per gestionar aquest projecte. El fitxer `compose.yaml` tot sol no llegeix aquesta referència ni els identificadors d’usuari del perfil.

Substitueix `NOM` pel teu compte d’administració. L’ordre `enroll-code` mostra el codi que cal per configurar el segon factor en el primer accés.

L’última ordre obre una sessió tècnica a File Station i consulta la bústia. Abans de compartir l’accés, comprova la recepció d’un fitxer petit, el rebut i cada domini HTTPS configurat. Desa una [còpia recuperable de les dades i les claus](operations.md). Si ja tens una instal·lació compilada a mà, conserva-la mentre prepares la migració. `--install` rebutja un projecte amb una aplicació existent.

## Verificació de la signatura

El procés de publicació signa cada imatge amb [Cosign](https://docs.sigstore.dev/cosign/verifying/verify/) i la identitat del workflow de `main`. `scripts/update.py` comprova aquesta signatura abans d’executar res de la imatge. Fa servir un contenidor de Cosign fixat pel seu resum i necessita accés a `ghcr.io` i als serveis de Sigstore. Si la verificació falla, es manté la versió en execució.

L’actualització automàtica no canvia els scripts de l’amfitrió. L’actualitzador nou rebutja les imatges anteriors a la primera publicació signada.

## Canvis en una instal·lació existent

**Atura les actualitzacions automàtiques abans de fusionar el canvi a `main`.** L’actualitzador anterior podria instal·lar la imatge sense verificar la signatura. Si la mateixa tasca exporta el [directori de DSM](dsm-directory.md), mantén aquesta part en funcionament. Quan la llista té més de 45 minuts es bloqueja l’accés al tauler i als enllaços dels comptes afectats.

1. Comprova que no hi hagi transferències en curs. Reserva una finestra de manteniment i impedeix noves entrades durant el canvi.
2. Amb l’aplicació aturada i PostgreSQL actiu, [fes i verifica una còpia](operations.md#còpia-coherent). Conserva una còpia separada i protegida de `private/`, dels scripts i de la configuració anterior. Mantén l’aplicació aturada fins al pas 6.
3. Quan s’hagi publicat i verificat la imatge signada, actualitza `compose.yaml` i `scripts/` des del mateix commit. Conserva els ajustos locals, els permisos, el nom del projecte i la referència de la imatge. Si la tasca valida els fitxers contra un paquet anterior, adapta també el paquet i els resums que comprova abans de reactivar-la.
4. Comprova que `172.30.84.0/24` no coincideixi amb cap xarxa ni ruta en ús. Si cal, defineix `ST_SUBNET` i `ST_GATEWAY` a `private/runtime.env`. La passarel·la ha de pertànyer a la subxarxa escollida.
5. Si el proxy de l’amfitrió sobreescriu `X-Real-IP`, afegeix la seva passarel·la a `trustedProxies` de `private/app/config.local.json`. El valor predeterminat és `172.30.84.1`. Revisa `scripts/compose config --quiet` i `python3 -B scripts/update.py --check`. Si falla la signatura, atura el canvi.
6. Executa `scripts/compose down` **sense `-v`** i `scripts/compose up -d`. Espera que els serveis estiguin sans i executa `python3 -B scripts/update.py`. El canvi a la migració 009 comporta una altra còpia verificada. Confirma la versió i l’estat dels serveis. Si hi ha errors, segueix la [guia de recuperació](#si-el-canvi-falla).
7. Crea un [codi d’alta](operations.md#incidències-habituals) per a cada persona que encara no hagi configurat el segon factor. La resta hi entra com fins ara.
8. Prova l’accés, puja un fitxer petit i compara’l amb la baixada. Si hi ha un avís `untrusted_proxy`, verifica l’origen real i la substitució de la capçalera abans de corregir `trustedProxies`.
9. Revisa el bloqueig automàtic de DSM i l’hora de l’última sincronització de l’equip. Reactiva la tasca amb l’actualitzador verificat i comprova la primera execució.

## Programació a DSM

Prova una vegada aquesta ordre des de la carpeta del projecte. `--check` descarrega la imatge del canal i indica si hi ha cap canvi. Manté el servei en execució.

```sh
python3 -B scripts/update.py --check
```

1. Obre el [Programador de tasques de DSM](https://kb.synology.com/index.php/es-es/DSM/help/DSM/AdminCenter/system_taskscheduler?version=7) i crea una tasca programada amb un script definit per l’usuari.
2. Tria un compte autoritzat a executar Docker i llegir el directori privat. Comença amb una comprovació cada 15 minuts i activa l’avís si la tasca falla.
3. Adapta la ruta de l’exemple al teu volum. Comprova amb `command -v docker` i `command -v python3` on són els dos programes. Ajusta el `PATH` si cal.
4. Executa la tasca una vegada i revisa el resultat. Pots desactivar-la en qualsevol moment. L’aplicació continuarà amb la darrera imatge instal·lada.

```sh
set -eu
export PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin
cd /volume1/docker/synotransfer
exec python3 -B scripts/update.py
```

El NAS instal·la la versió validada més recent que troba a cada comprovació. Si hi ha hagut diversos canvis entre dues comprovacions, pot saltar-se versions intermèdies. Si l’aplicació està aturada o ja s’executa una altra comprovació, la tasca la deixa com està.

## Transferències durant el canvi

- La descàrrega i la validació del perfil es fan amb el servei actiu. Si el registre falla, es conserva la versió en execució.
- L’aplicació ajorna el canvi si atén peticions, verifica o desa fitxers, envia correu o ha rebut activitat d’una pujada durant els últims dos minuts. El control es fa dins del contenidor. Si el canvi no arriba a començar, l’aplicació torna a admetre peticions al cap de 90 segons.
- Quan queda lliure, el servei rebutja peticions noves breument. La tasca substitueix només `app` amb [Docker Compose](https://docs.docker.com/reference/cli/docker/compose/up/). Les peticions que coincideixin amb el reinici poden necessitar un reintent.
- Si canvien les migracions, la tasca atura l’aplicació i fa una còpia verificada de PostgreSQL i dels temporals a `backups/`. Reserva espai per a aquesta còpia. La pausa depèn del volum de dades. Els originals del NAS i les claus de `private/` necessiten una còpia pròpia.

## Si el canvi falla

| Resultat | Què cal revisar |
|---|---|
| S’ha recuperat la versió anterior | Comprova `scripts/compose ps` i els registres del servei. La tasca evita repetir la mateixa imatge fallida. Després de corregir el problema pots executar `python3 -B scripts/update.py --retry`. Una imatge nova també permet un altre intent. |
| Hi ha un canvi inacabat | Desactiva la tasca i revisa `private/update.pending`. Hi consten les dues imatges i la ruta de la còpia si hi havia una migració. Mantén l’accés públic tancat fins a verificar la base i el servei. |
| Ha fallat l’arrencada després d’una possible migració | Conserva la base actual i els temporals. Segueix la [guia de recuperació](operations.md) en una destinació buida. La tasca evita arrencar codi antic sobre una base que podria haver canviat. |

Revisa periòdicament l’espai que ocupen les còpies i les imatges locals. El programa no esborra els volums, les còpies ni les imatges anteriors. Tampoc actualitza PostgreSQL, el fitxer de Compose ni els scripts de l’amfitrió. Revisa els canvis d’aquests fitxers quan actualitzis el paquet d’instal·lació.

## Publicació de les imatges

[GitHub Actions](../.github/workflows/test.yml) executa les proves a les propostes de canvi i a `main`. Cada compilació de la branca principal té una etiqueta `sha-<commit>`. El procés executa les imatges amd64 i arm64 i en comprova el codi font. Després signa el resum, instal·la la candidata en un projecte nou i comprova que correspon al resum signat. Només mou l’etiqueta `main` si la instal·lació funciona i el commit encara és l’últim de la branca.

Una versió publicada com `v0.1.0-beta.1` afegeix l’etiqueta `0.1.0-beta.1` a la mateixa imatge. A la [pàgina de versions](https://github.com/socenpauriba/SynoTransfer/releases) hi ha el codi, els paquets per a `docker load`, el resum de la imatge i els SHA-256 dels fitxers. Per comprovar una versió concreta, contrasta la referència de `image.txt` amb la del registre.
