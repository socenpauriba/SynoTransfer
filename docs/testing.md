# Proves de la beta

## Límits i segon factor

Les [proves de límits](../limits_test.go) comproven que la contrasenya no permet configurar el segon factor sense un codi, que les esperes creixen i que un navegador conegut no queda bloquejat. També comproven el repartiment de l’espai i de les transferències, el tancament de les connexions aturades i les lectures al NAS quan es repeteixen visites.

## Enllaços sense caducitat

Les [proves de caducitat](../permanent_test.go) comproven les polítiques de cada modalitat, el canvi de termini sense canviar l’adreça, la revocació, la conservació de les còpies i la represa després del segon factor. Simulen el pas del temps a PostgreSQL i els canvis de permisos al NAS de proves. El [connector](../internal/nas/synology_test.go) rep respostes simulades de File Station. Aquestes proves no mesuren quant de temps manté una sessió cada versió de DSM.

## Detecció de carpetes compartides

Al perfil de proves, l’administrador i el compte de servei tenen accés de lectura a `/Clients`. A **Administració → Emmagatzematge**, activa la detecció d’originals, exclou `/Clients/Intern` i desa els canvis. A **Comparteix originals**, tria `/Clients`. El destinatari només ha de veure `Clients/cataleg.txt`. A **Demana fitxers**, la carpeta no ha d’aparèixer entre les destinacions.

Les [proves dels originals](../originals_test.go) comproven les altes de carpetes sense reinici i la retirada de permisos durant una baixada. Les [proves del connector](../internal/nas/synology_test.go) simulen File Station. Per validar una instal·lació real, repeteix el recorregut amb una carpeta de proves i comprova l’enllaç després de retirar l’accés a cadascun dels comptes per separat.

## Lliuraments privats

Les [proves de recepció](../received_test.go) comproven la bústia de correu local, els lots amb resultats diferents, la represa de la cua i els permisos. Proven les baixades parcials, els ZIP amb subcarpetes i els fitxers desats abans de l’actualització. També retiren la sessió i els permisos durant la lectura per comprovar que s’atura la transmissió.

## Actualització de contenidors

Les [proves de l’actualitzador](../tests/test_updates.py) comproven les decisions abans de reiniciar un servei i els límits de la recuperació. A Linux, les [proves de l’aplicació](../updates_test.go) comproven també el canal local de control. Una resposta HTTP oberta, una pujada recent o una verificació en curs ajornen el canvi.

En un entorn aïllat de GitHub, [la prova amb Docker Compose](../tests/docker_updates.py) instal·la una imatge en un projecte temporal. Obre una connexió HTTP des de l’amfitrió al port 8480 i comprova dins la xarxa del contenidor que l’origen és `172.30.84.1`. Després substitueix la imatge, força una fallada d’arrencada i comprova que torna la versió anterior. Un canvi simulat de l’identificador de les migracions activa una còpia real de PostgreSQL i de la carpeta temporal. També es comprova que el contenidor de la base de dades continua sent el mateix i que es respecta una aturada manual.

Abans de canviar l’etiqueta `main`, el procés de publicació instal·la la imatge del registre en un projecte nou. Fa servir dades fictícies, sense connectar-se a cap NAS. La verificació de l’accés a File Station correspon a cada instal·lació.

## Execució aïllada

Calen Go 1.26.12 o posterior, Python 3.10 o posterior, PostgreSQL 16 amb `psql` i un rol local que pugui crear esquemes dins una base de proves. Executa les ordres des de l’arrel del repositori. Mantén les credencials de la base al mecanisme privat d’autenticació de PostgreSQL. Els exemples fan servir una connexió local per sòcol.

```sh
make all check
createdb synotransfer_test
export PGDATABASE=synotransfer_test
export ST_TEST_DSN="dbname=$PGDATABASE"
make test
go test -race -count=1 ./...
python3 -B tests/acceptance.py
python3 -B tests/acceptance.py --only load
```

El nom de la base ha d’acabar en `_test`. Les proves de Go creen esquemes efímers. Si omets `ST_TEST_DSN`, les proves que necessiten PostgreSQL se salten. `tests/acceptance.py` crea un esquema i una carpeta temporal per cas, arrenca el binari als ports locals 18770 i 18771 i els tanca en acabar. La prova de reinici atura bruscament el procés que acaba de crear. Les proves no necessiten el NAS ni un compte de correu extern.

Per afegir les comprovacions de la interfície, instal·la [Playwright](https://playwright.dev/docs/ci) i axe-core en una carpeta local. Si ja tens Chrome, pots seleccionar-lo amb `ST_BROWSER_CHANNEL=chrome` i ometre la instal·lació de Chromium.

```sh
npm install --prefix .local/qa --no-save --ignore-scripts playwright@1.62.1 axe-core@4.14.1
.local/qa/node_modules/.bin/playwright install chromium
export NODE_PATH="$PWD/.local/qa/node_modules"
python3 -B tests/acceptance.py --browser
```

Per reproduir un sol cas, utilitza `--only` amb `flows`, `scenarios`, `restart`, `browser`, `resume`, `mixed`, `accessibility`, `capacity` o `load`. Si indiques un directori privat a `ST_CAPTURE_DIR`, les proves visuals hi guarden captures. Les [proves de les contribucions](../.github/workflows/test.yml) tenen una base efímera pròpia. La verificació del paquet de codi necessita que els fitxers nous estiguin a la llista pública de `.dockerignore` i a Git.

## Comprova un paquet

`make dist` comprova la llista pública, genera el codi font i compila els binaris des d’una còpia extreta d’aquest mateix codi. La carpeta `dist/<versió>` conté cada paquet, el codi font separat i els resums SHA-256. No sobreescriu versions anteriors. Per comprovar una única plataforma en una altra carpeta pots executar `make check` i després `python3 -B scripts/distribute.py --target linux-arm64 --out .local/paquets`.

Extreu el paquet i repeteix les proves amb `tests/acceptance.py` des de la carpeta extreta. A la màquina de destinació, obre `/source` i compara el contingut amb el fitxer de codi de la distribució abans de donar accés al servei.

## Prova manual amb dades fictícies

Fes servir una altra base buida per conservar l’estat entre sessions.

```sh
createdb synotransfer_sandbox
export ST_SANDBOX_DSN="dbname=synotransfer_sandbox"
python3 -B scripts/sandbox.py --binary bin/synotransfer .local/sandbox
export ST_CONFIG="$PWD/.local/sandbox/config.local.json"
bin/synotransfer serve
```

Obre `http://127.0.0.1:8480`. El compte `admin` té la contrasenya generada al fitxer privat `.local/sandbox/admin.key`. Abans d’entrar, executa `bin/synotransfer enroll-code admin` amb el mateix `ST_CONFIG` i fes servir el codi per configurar el segon factor. Repeteix-ho per a cada compte que vulguis provar. Els comptes `editor`, `reader` i `publisher` tenen fitxers propis. El lector no pot escriure i el segon administrador té l’accés restringit a `Privada`. El servei no té accés a `SenseServei`. Utilitza una finestra privada diferent per provar la part del destinatari. Per defecte, els enllaços també utilitzen el port 8480. Amb `--separate-panel`, el generador reserva el port 8481 als enllaços.

La prova `python3 -B tests/acceptance.py --only single-domain` obre el tauler i un enllaç en pestanyes de la mateixa sessió. També hi accedeix com a destinatari sense sessió d’equip i comprova les rutes de les galetes.

Per repetir la prova interactiva, arrenca només el servidor amb el mateix `ST_CONFIG`. El generador rebutja sobreescriure un perfil existent. Fes servir una carpeta i una base separades per crear una altra instal·lació.

## Comprovacions executades

| Àmbit | Què s’ha comprovat |
|---|---|
| Accés | Segon factor, separació dels portals, propietat dels rebuts, permisos personals i del compte tècnic, límits d’ús i revocació. |
| Pujada | Fragments incomplets, pèrdua de la resposta, reinici forçat, represa i rebuig d’un altre fitxer amb el mateix nom, mida, inici i final. |
| Recepció | Fitxers desats, fallits i pendents al mateix lot. Reintent selectiu, aprovació d’un sol lliurament i conservació quan la resposta és incerta. |
| Espai | Més de 8 MiB en quatre fitxers a través d’un volum temporal limitat a 4 MiB. Pausa manual, represa automàtica i alliberament de les reserves. |
| Originals | Quatre combinacions de revisions i incorporacions, substitució amb el mateix nom, canvi durant la baixada, aprovació obsoleta i represa amb una versió anterior. |
| Web | Chrome amb finestres de 320 a 1.440 píxels, teclat, textos llargs, identificació de fitxers i comprovacions automàtiques amb axe-core en 23 vistes. Resta pendent una revisió manual amb lectors de pantalla. |
| Llengües i marca | Català i anglès, simulació d’un catàleg addicional, claus repetides, plurals, variables, marca general i personalització d’un sol enllaç. |
| Correu | Bústia de proves, codis d’un sol ús i rebuts per a adreces verificades. SMTP amb TLS directe i STARTTLS i API de SES amb receptors de prova locals. |
| Recuperació | Instal·lació nova, migració, comprovació del resum de cada versió, còpia aturada, bloqueig de còpies en calent i restauració en una base buida. |

## Mesures del laboratori

Les xifres corresponen a execucions individuals el 20 de desembre de 2026. La prova de volum petit utilitza l’adaptador local en un Mac amb PostgreSQL. Els 1.000 fitxers d’1 KiB repartits en deu carpetes van generar 1.000 rebuts diferents. La primera confirmació es va observar als 0,25 segons i l’última als 8,09 segons. La comprovació final va comparar els bytes de tots els fitxers i les reserves van tornar a zero.

**Proves amb File Station en un NAS real.** Es van utilitzar tres comptes sense privilegis d’administració, una carpeta de laboratori i material sintètic. Es van comprovar els permisos diferenciats, el bloqueig del lector en crear sol·licituds i l’exclusió de la carpeta sense accés del servei. Després de tancar el tauler es van poder lliurar fitxers i baixar un original autoritzat. També es van provar dues aportacions simultànies amb noms iguals, carpetes niades, fitxers buits i una lectura parcial HTTP 206. Amb el tauler tancat es va afegir un segon fitxer a una carpeta compartida. En els quatre casos es van verificar tant la llista com el contingut del ZIP. Els dos enllaços amb les incorporacions desactivades van conservar un sol fitxer. Amb les incorporacions activades, la modalitat automàtica va afegir la mostra de seguida i la manual va esperar l’aprovació. Es va verificar cada mostra abans de retirar-la.

En desconnectar l’autorització de File Station des del tauler es van rebre dos fitxers complets que van quedar pendents. No es va crear la carpeta de l’aportació i el lector no va poder autoritzar-ne el lliurament. L’administrador va recuperar l’accés, va revocar l’enllaç i va aprovar els fitxers d’un en un. Es van verificar els dos rebuts i els bytes del NAS. No es va repetir cap pujada ni es va reactivar l’enllaç.

Amb una descàrrega en curs de 20.971.641 bytes del NAS es va substituir la mostra per una altra del mateix nom i mida. La transmissió es va interrompre als 4.194.304 bytes i tot el prefix rebut corresponia a la primera mostra. Els quatre enllaços van rebutjar la represa amb la versió antiga (HTTP 412). Amb les incorporacions desactivades es va ocultar la substitució. Amb les incorporacions activades es va poder baixar el nou contingut de seguida en mode automàtic i després de l’aprovació en mode manual.

També es van pujar revisions d’una mostra de 66.381 bytes a la mateixa ruta. File Station va canviar la data de creació en tornar a pujar-la amb substitució. En dues proves separades es va comparar aquest resultat amb una pujada que conservava la data original mitjançant el [paràmetre `crtime` de File Station](https://global.download.synology.com/download/Document/Software/DeveloperGuide/Package/FileStation/All/enu/Synology_File_Station_API_Guide.pdf#page=69). En conservar-la, els dos enllaços amb actualització automàtica van mostrar la revisió. Els dos manuals van suspendre la baixada fins que es va aprovar. Quan canviava la data de creació s’aplicaven les regles d’incorporació. La pujada normal de SynoTransfer omet l’opció de sobreescriptura.

| Operació amb una mostra de 128 MiB | Temps observat |
|---|---:|
| Client de proves local fins al servidor de SynoTransfer | 1,29 s |
| Lliurament a File Station i lectura de verificació | 4,55 s |
| Temps total fins al rebut | 5,84 s |
| Preparació de la compartició de l’original | 1,59 s |
| Baixada per SynoTransfer amb comprovació dels bytes | 2,19 s |

El procés de SynoTransfer va arribar a uns 35,8 MiB de memòria resident durant aquesta prova. La mesura no inclou el client, PostgreSQL ni els altres processos. En una prova anterior de l’API directa de File Station al mateix entorn, la pujada va trigar 2,52 segons i la baixada 1,61 segons. Les proves es van fer en moments diferents i el temps directe de pujada no inclou la lectura de verificació.

## Validació a cada instal·lació

Abans de donar accés als clients, comprova el certificat vigent, cada domini HTTPS configurat, els permisos efectius, la versió de DSM i la recuperació des de còpia. Prova la imatge de Docker al dispositiu de destinació. Fes servir un remitent i una bústia de proves autoritzats per validar els proveïdors reals de correu.

Reserva espai i una finestra de càrrega per a les proves de 100 i 500 GB i els 200 fitxers de 5 GB. Registra el temps fins al primer rebut i l’últim, les reserves de disc, el consum de memòria i els bytes retransmesos després de tallar la connexió. Compara les mesures amb una transferència directa feta en condicions equivalents. Les mostres petites no permeten estimar amb fiabilitat aquests temps.
