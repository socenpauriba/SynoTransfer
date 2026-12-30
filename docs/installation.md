# Instal·lació de SynoTransfer

## Requisits

El servidor utilitza File Station directament. Només cal un compte tècnic amb permisos sobre les destinacions i un compte personal de Synology per membre de l’equip. Crea comptes sense privilegis d’administració del NAS. Comença amb una carpeta dedicada a les proves.

Prepara un nom cobert per un certificat de confiança vigent, la IP privada del NAS i el port HTTPS de DSM. El connector fixa l’adreça de connexió i verifica el certificat pel nom. Si fas servir una autoritat pròpia, incorpora-la al magatzem de confiança del procés que executa SynoTransfer. La [guia de File Station](https://global.download.synology.com/download/Document/Software/DeveloperGuide/Package/FileStation/All/enu/Synology_File_Station_API_Guide.pdf) descriu els mètodes de fitxers. El connector de la beta utilitza la ruta `/webapi/entry.cgi`.

Prepara un domini amb HTTPS. Per defecte, l’arrel obre el tauler i cada enllaç porta directament a una pàgina de recepció o de descàrrega. La pantalla d’inici de sessió és accessible des de la mateixa xarxa que els enllaços. Mantén PostgreSQL, File Station i DSM a la xarxa privada.

## Permisos de File Station

Per defecte, SynoTransfer només admet els noms de DSM que figuren a `team`. Si el servei s’executa al NAS, pots [sincronitzar els comptes, els grups i els correus de DSM](dsm-directory.md). En tots dos casos, File Station valida les credencials i els permisos de cada persona.

`email` és la bústia on es reben els avisos. `publish` permet compartir originals als quals la persona té accés. `admin` permet administrar SynoTransfer. Aquests dos permisos no amplien els de les carpetes del NAS. Després de canviar `private/app/config.local.json`, reinicia només el servei `app` quan no hi hagi transferències en curs.

| Identitat | Permisos necessaris |
|---|---|
| Compte personal | Lectura a les carpetes que podrà explorar. Per rebre material també cal poder crear-hi fitxers i subcarpetes. |
| Compte de servei | Lectura per detectar originals. A les destinacions de recepció també cal poder crear subcarpetes, escriure i tornar a llegir els fitxers per verificar-los. |
| Administrador de SynoTransfer | Compte personal amb `admin` al fitxer de configuració. Per resoldre un lliurament ha de poder escriure a la carpeta original. |

Revisa els permisos heretats. La llista `nas.roots` defineix les rutes fixes. A l’administració pots restringir-la i triar quines carpetes admeten recepcions. Fes servir rutes de File Station, com `/Studio/Inbox`.

### Bústia comuna i altres destinacions

Per defecte, SynoTransfer comprova que tant el membre de l’equip com el compte de servei puguin escriure a la destinació. Pots ajustar dues opcions de `nas` al fitxer d’instal·lació.

- Amb `"sharedInbox": true`, el membre de l’equip només necessita lectura a `nas.inbox` per demanar-hi fitxers. El servei els desa en una carpeta nova per a cada lot. La regla s’aplica mentre aquesta ruta exacta sigui la bústia predeterminada. Si tries una altra destinació, fins i tot una subcarpeta, cal que tots dos comptes hi puguin escriure.
- Amb `"discoverShares": true`, pots configurar per separat la detecció de destinacions i la d’originals a **Administració → Emmagatzematge**. Per triar una destinació nova, tant l’usuari com el compte de servei hi han de poder escriure.

Tothom amb lectura de la bústia pot veure els lliuraments dels altres. Mantén les dades temporals i els fitxers pendents en carpetes privades fora de la bústia. Comprova els permisos amb un compte normal abans d’obrir el servei.

### Compartir originals de carpetes noves

La detecció d’originals està desactivada per defecte, també si ja detectaves destinacions. Si `nas.discoverShares` ja és `true`, pots fer els passos següents sense reiniciar el contenidor.

1. A DSM, dona accés de lectura a la carpeta nova al compte de servei i a les persones que hi compartiran originals. Aquestes persones han de tenir permís per publicar a SynoTransfer.
2. A **Administració → Emmagatzematge → Detecció de carpetes compartides**, activa l’opció per compartir originals i desa els canvis. Pots excloure rutes senceres, com `/Projectes/Privat`, una per línia. L’exclusió també afecta les subcarpetes.
3. Torna a obrir el selector de **Comparteix originals**. SynoTransfer consulta File Station en aquell moment. Quan afegeixis més carpetes, només hauràs de donar els permisos a DSM i tornar a obrir el selector.

Les dues opcions de detecció ometen `home`, `homes`, `docker` i les carpetes compartides que ja tenen alguna ruta a `nas.roots`. Per exemple, si hi consta `/Estudi/Bústia`, la detecció no obre la resta d’`/Estudi`. Les rutes fixes conserven les seves regles. Les exclusions d’originals no afecten les recepcions.

SynoTransfer llegeix els originals amb el compte personal. Si un dels dos comptes perd l’accés a una ruta detectada, els enllaços existents deixen de servir aquell contingut. Desactivar la detecció també n’atura l’accés. Per retirar definitivament un enllaç, revoca’l.

## Docker Compose

Calen Docker Compose v2 en un amfitrió Linux, Python 3.10 o posterior per configurar el perfil i espai per a PostgreSQL, les còpies temporals i una reserva de disc. El model preveu 10 GiB de fitxers temporals i 2 GiB lliures. Ajusta `capacity` i `minFree` en bytes abans de crear el perfil. El directori temporal conté els fitxers sense xifratge propi. Situa’l en un volum privat i protegit.

Per rebre l’última imatge validada de `main`, prepara el perfil amb els tres primers passos i segueix la [guia d’actualitzacions al NAS](updates.md). El quart pas mostra com compilar la imatge localment si prefereixes gestionar tu mateix les versions.

1. Copia `deploy/installation.example.json` com a `installation.json`. És un fitxer local exclòs de Git.
2. Posa el domini a `publicURL`, per exemple `https://send.example.org`, sense barra al final. Per separar el tauler, afegeix `"panelURL": "https://team.example.org"`. Aquest segon domini és opcional. Canvia la IP del NAS, el nom del certificat, l’usuari de servei, les arrels, la bústia i els comptes personals. Mantén les adreces d’escolta internes. Substitueix les adreces de correu o deixa-les buides.
3. Deixa `sourceURL` buit per servir el codi font del paquet. Si el substitueixes per un URL HTTPS, fes-lo apuntar al codi exacte de la versió desplegada, incloses les modificacions.
4. Genera el perfil des de l’arrel del repositori. L’eina demana localment la clau del compte tècnic i les dels proveïdors que hagis configurat. Protegeix `private/` i guarda una còpia separada de les claus.

```sh
python3 -B scripts/configure.py --check installation.json
python3 -B scripts/configure.py installation.json
scripts/compose config --quiet
scripts/compose build app
scripts/compose up -d db
scripts/compose run --rm app validate-config
scripts/compose run --rm app check
scripts/compose up -d app
scripts/compose ps
```

El perfil s’executa amb l’UID i el GID de qui l’ha creat. Si fas la preparació com a superusuari, l’aplicació utilitza els identificadors 10001 per defecte. Pots escollir uns altres identificadors sense privilegis amb `--uid` i `--gid`. L’arrencada inicial de PostgreSQL crea el rol restringit `st_app`. El compte de preparació de la base de dades queda separat.

La [configuració de Compose](../compose.yaml) manté la base de dades en una [xarxa interna](https://docs.docker.com/compose/how-tos/networking/) i passa les claus de PostgreSQL com a [secrets de Compose](https://docs.docker.com/compose/how-tos/use-secrets/). El procés de l’aplicació llegeix els seus secrets del muntatge de només lectura `/run/synotransfer`. Només necessita escriptura a `/var/lib/synotransfer` i a la seva base de dades.

## Proxy i HTTPS

Amb un sol domini, configura una única regla HTTPS del port 443 a `http://127.0.0.1:8480`. El tauler s’obre a `/` i fa servir `/team/api/`. Les pàgines dels enllaços són a `/l/…` i fan servir `/api/`. Cada sessió té una galeta amb un nom i una ruta propis. Les dues pàgines comparteixen origen al navegador. L’aplicació només escolta al primer port.

Si defineixes `panelURL`, envia el trànsit d’aquest altre domini a `127.0.0.1:8480` i el de `publicURL` a `127.0.0.1:8481`. Pots limitar el primer a la xarxa de l’equip o la VPN. Les instal·lacions anteriors amb dos dominis conserven les rutes.

Adapta el [model per a Nginx](../deploy/nginx.example.conf). Conserva `Host` i `Origin` i permet `HEAD`, `PATCH`, intervals de descàrrega i fragments de 4 MiB. Evita registrar els cossos de les peticions, les rutes dels enllaços i les galetes. Revisa les [directives de proxy](https://nginx.org/en/docs/http/ngx_http_proxy_module.html) i les [regles d’accés](https://nginx.org/en/docs/http/ngx_http_access_module.html).

Per defecte, els límits per adreça s’apliquen a la connexió directa. Si hi ha un proxy, indica a `trustedProxies` només les IP privades exactes del darrer salt que sobreescriu `X-Real-IP`. Si l’origen no és de confiança, s’ignora aquesta capçalera. Mantén els ports locals fora de l’abast d’altres clients.

Comprova `/healthz` a cada domini. Sense sessió, `/team/api/me` ha de retornar 401 amb un sol domini. Amb dos dominis, comprova que `/api/me` retorna 401 al tauler. En tots dos casos, `/api/admin` ha de retornar 404 a `publicURL`. Verifica el codi font a `/source` i la llicència a `/license`.

## SMTP i Amazon SES

Deixa el proveïdor en mode de proves fins que hagis verificat el remitent i una bústia autoritzada. La bústia de proves no envia res a l’exterior. En una instal·lació HTTPS cal activar un proveïdor real per crear enllaços amb codi o invitacions. Els codis capturats només es poden consultar des d’una instal·lació de proves vinculada al bucle local.

- Per a SMTP, indica `mail.from`, `smtp.host`, `smtp.port` i `smtp.tls`. Tria `tls` per a TLS directe o `starttls` per exigir l’actualització. Si el servidor requereix autenticació, estableix `smtp.user` i desa la contrasenya a `smtp.key`.
- Per a Amazon SES, indica la regió i el remitent autoritzat. `ses.key` és un objecte JSON d’una línia amb `AccessKeyID` i `SecretAccessKey`. També admet `SessionToken`. Limita la credencial a l’enviament des del remitent necessari. El connector utilitza [SendEmail de SES v2](https://docs.aws.amazon.com/ses/latest/APIReference-V2/API_SendEmail.html).

Des del tauler d’administració, tria el proveïdor, envia una prova a l’adreça de l’administrador i comprova-la abans de desar el canvi. El tauler diferencia els missatges acceptats dels que han fallat o tenen un resultat incert.

## Detecció de malware

SynoTransfer pot consultar l’empremta SHA-256 de cada fitxer a [VirusTotal](https://docs.virustotal.com/reference/file-info). Només envia l’empremta. El contingut, el nom i les dades de qui l’ha pujat es queden al servidor.

1. Crea un compte a VirusTotal i copia la clau de l’API del teu perfil.
2. Desa-la en una sola línia a `private/app/virustotal.key`, amb permisos `600` i el mateix propietari que la resta de claus.
3. Afegeix aquest bloc al primer nivell de `private/app/config.local.json`. En una instal·lació nova, posa’l a `installation.json` i `configure.py` et demanarà la clau.

```json
"virusTotal": {"keyFile": "/run/synotransfer/virustotal.key"}
```

4. Reinicia el servei `app` quan no hi hagi transferències en curs. A **Administració → Polítiques**, prova la connexió.

Amb la clau configurada es comproven els fitxers rebuts. La comprovació dels fitxers que puges per enviar s’activa a part. Els originals que comparteixes des del NAS no es comproven.

| Resultat | Fitxers rebuts | Fitxers per enviar |
|---|---|---|
| Algun motor hi detecta una amenaça | Queda retingut a **Lliuraments pendents**. Un administrador en pot obrir l’informe, autoritzar-lo o descartar-lo. | Es bloqueja. Cal tornar a crear l’enviament sense aquest fitxer. |
| VirusTotal no el coneix | Es lliura i s’indica que és desconegut. | S’accepta i s’indica que és desconegut. |
| No s’ha pogut comprovar | Es lliura i s’indica que no s’ha comprovat. | S’accepta i s’indica que no s’ha comprovat. |

L’empremta només identifica fitxers que VirusTotal ja ha vist. Un fitxer desconegut pot contenir malware, també si és una variant d’un de conegut. Mantén l’antivirus dels ordinadors que obren el material.

La [clau pública](https://docs.virustotal.com/reference/public-vs-premium-api) admet 4 consultes per minut i 500 al dia, i no es pot fer servir en productes o serveis comercials ni en processos d’empresa que no aportin fitxers nous. SynoTransfer espera 16 segons entre consultes, de manera que un lot de 100 fitxers pot trigar uns 27 minuts. Els fitxers que haurien d’esperar més de dues hores es lliuren sense comprovar. Si el servei falla dues vegades seguides, les consultes s’aturen deu minuts i els lliuraments continuen.

## Execució nativa

Si tens el codi font, executa `make all` des de l’arrel. Si disposes d’un paquet compilat, verifica els resums de `SHA256SUMS` amb `sha256sum -c SHA256SUMS` a Linux o `shasum -a 256 -c SHA256SUMS` a macOS des de la carpeta que conté tots els paquets. Comprova la procedència del fitxer de resums per separat. Els resums detecten canvis però no identifiquen qui els ha generat.

Descomprimeix el paquet de la teva plataforma en una carpeta buida. `linux-amd64` correspon a x86-64, `linux-arm64` a AArch64 i `darwin-arm64` als Mac amb Apple Silicon. Entra a la carpeta `synotransfer`. Executa `bin/synotransfer version` i `bin/synotransfer languages`. Per executar el binari precompilat cal una base PostgreSQL i els certificats de confiança del sistema.

Copia el model a un fitxer privat i adapta les rutes dels secrets al sistema local. Per treballar en bucle local, posa `127.0.0.1:8480` a `private` i `127.0.0.1:8481` a `public`. Utilitza `http://127.0.0.1:8480` com a `publicURL`. Si vols separar els dos serveis locals, trasllada aquesta adreça a `panelURL` i utilitza `http://127.0.0.1:8481` com a `publicURL`. Posa una cadena de connexió de PostgreSQL en una línia a `databaseFile`. Crea la clau mestra una sola vegada amb `bin/synotransfer keygen` dins un fitxer privat. El paràmetre `nas.passwordFile` accepta un fitxer protegit o `-` per llegir el secret per l’entrada estàndard sense salt de línia.

```sh
export ST_CONFIG="$PWD/private/app/config.local.json"
bin/synotransfer validate-config
bin/synotransfer migrate
bin/synotransfer check
bin/synotransfer serve
```

Arrenca el binari al costat de `synotransfer-source.tar.gz` o configura `sourceURL`. Per provar el producte sense cap connexió a un NAS, segueix la [guia de proves locals](testing.md).
