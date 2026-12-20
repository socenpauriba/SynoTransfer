# Instal·lació de SynoTransfer

## Requisits

El servidor utilitza File Station directament. Només cal un compte tècnic amb permisos sobre les destinacions i un compte personal de Synology per membre de l’equip. Crea comptes sense privilegis d’administració del NAS. Comença amb una carpeta dedicada a les proves.

Prepara un nom cobert per un certificat de confiança vigent, la IP privada del NAS i el port HTTPS de DSM. El connector fixa l’adreça de connexió i verifica el certificat pel nom. Si fas servir una autoritat pròpia, incorpora-la al magatzem de confiança del procés que executa SynoTransfer. La [guia de File Station](https://global.download.synology.com/download/Document/Software/DeveloperGuide/Package/FileStation/All/enu/Synology_File_Station_API_Guide.pdf) descriu els mètodes de fitxers. El connector de la beta utilitza la ruta `/webapi/entry.cgi`.

Prepara dos noms HTTPS diferents. Reserva el del tauler a la xarxa de l’equip o la VPN. Destina l’altre nom a les persones que obren els enllaços. El servidor de PostgreSQL, File Station i DSM queden a la xarxa privada.

## Permisos de File Station

| Identitat | Permisos necessaris |
|---|---|
| Compte personal | Lectura a les carpetes que podrà explorar. Per rebre material també cal poder crear-hi fitxers i subcarpetes. |
| Compte de servei | Lectura, creació de subcarpetes i escriptura només dins les destinacions habilitades. Necessita tornar a llegir el resultat per verificar-lo. |
| Administrador de SynoTransfer | Compte personal amb `admin` al fitxer de configuració. Per resoldre un lliurament ha de poder escriure a la carpeta original. |

Revisa els permisos heretats. La llista `nas.roots` limita l’explorador i el compte de servei. A l’administració pots restringir-la i triar quines carpetes admeten recepcions. Tria arrels amb rutes de File Station, com `/Studio/Inbox`. Una ruta del sistema de fitxers del contenidor no és una ruta de File Station.

## Docker Compose

Calen Docker Compose v2 en un amfitrió Linux, Python 3.10 o posterior per configurar el perfil i espai per a PostgreSQL, les còpies temporals i una reserva de disc. El model preveu 10 GiB de fitxers temporals i 2 GiB lliures. Ajusta `capacity` i `minFree` en bytes abans de crear el perfil. El directori temporal conté els fitxers sense xifratge propi. Situa’l en un volum privat i protegit.

Per rebre l’última imatge validada de `main`, prepara el perfil amb els tres primers passos i segueix la [guia d’actualitzacions al NAS](updates.md). El quart pas mostra com compilar la imatge localment si prefereixes gestionar tu mateix les versions.

1. Copia `deploy/installation.example.json` com a `installation.json`. És un fitxer local exclòs de Git.
2. Canvia els dos orígens, la IP, el nom del certificat, l’usuari de servei, les arrels, la bústia i els comptes personals. Mantén les adreces d’escolta internes. Substitueix les adreces de correu o deixa-les buides si encara no disposes de proveïdor.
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

El [model per a Nginx](../deploy/nginx.example.conf) conté dues entrades separades. Adapta els noms, la xarxa autoritzada i els certificats. El tauler utilitza `127.0.0.1:8480` i els enllaços `127.0.0.1:8481` a l’amfitrió de Compose. Conserva `Host` i `Origin` i permet `HEAD`, `PATCH` i les capçaleres de pujada. Evita registrar els cossos de les peticions, les rutes dels enllaços i les galetes. Revisa les [directives de proxy](https://nginx.org/en/docs/http/ngx_http_proxy_module.html) i les [regles d’accés](https://nginx.org/en/docs/http/ngx_http_access_module.html).

Per defecte, els límits per adreça s’apliquen a la connexió directa. Si hi ha un proxy, indica a `trustedProxies` només les IP privades exactes del darrer salt que sobreescriu `X-Real-IP`. Si l’origen no és de confiança, s’ignora aquesta capçalera. Mantén els ports locals fora de l’abast d’altres clients.

Abans de donar accés, comprova que `/healthz` respon als dos orígens, que el domini públic retorna 404 a `/api/admin` i que el tauler sense sessió retorna 401 a `/api/me`. Verifica que `/source` respon amb el codi i que `/license` retorna la llicència.

## SMTP i Amazon SES

Deixa el proveïdor en mode de proves fins que hagis verificat el remitent i una bústia autoritzada. La bústia de proves no envia res a l’exterior. En una instal·lació HTTPS cal activar un proveïdor real per crear enllaços amb codi o invitacions. Els codis capturats només es poden consultar des d’una instal·lació de proves vinculada al bucle local.

- Per a SMTP, indica `mail.from`, `smtp.host`, `smtp.port` i `smtp.tls`. Tria `tls` per a TLS directe o `starttls` per exigir l’actualització. Si el servidor requereix autenticació, estableix `smtp.user` i desa la contrasenya a `smtp.key`.
- Per a Amazon SES, indica la regió i el remitent autoritzat. `ses.key` és un objecte JSON d’una línia amb `AccessKeyID` i `SecretAccessKey`. També admet `SessionToken`. Limita la credencial a l’enviament des del remitent necessari. El connector utilitza [SendEmail de SES v2](https://docs.aws.amazon.com/ses/latest/APIReference-V2/API_SendEmail.html).

Des del tauler d’administració, tria el proveïdor, envia una prova a l’adreça de l’administrador i comprova-la abans de desar el canvi. El tauler diferencia els missatges acceptats dels que han fallat o tenen un resultat incert.

## Execució nativa

Si tens el codi font, executa `make all` des de l’arrel. Si disposes d’un paquet compilat, verifica els resums de `SHA256SUMS` amb `sha256sum -c SHA256SUMS` a Linux o `shasum -a 256 -c SHA256SUMS` a macOS des de la carpeta que conté tots els paquets. Comprova la procedència del fitxer de resums per separat. Els resums detecten canvis però no identifiquen qui els ha generat.

Descomprimeix el paquet de la teva plataforma en una carpeta buida. `linux-amd64` correspon a x86-64, `linux-arm64` a AArch64 i `darwin-arm64` als Mac amb Apple Silicon. Entra a la carpeta `synotransfer`. Executa `bin/synotransfer version` i `bin/synotransfer languages`. Per executar el binari precompilat cal una base PostgreSQL i els certificats de confiança del sistema.

Copia el model a un fitxer privat i adapta les rutes dels secrets al sistema local. Per treballar en bucle local es poden utilitzar `127.0.0.1:8480` i `127.0.0.1:8481` amb els orígens respectius `http://127.0.0.1:8480` i `http://127.0.0.1:8481`. Posa una cadena de connexió de PostgreSQL en una línia a `databaseFile`. Crea la clau mestra una sola vegada amb `bin/synotransfer keygen` dins un fitxer privat. El paràmetre `nas.passwordFile` accepta un fitxer protegit o `-` per llegir el secret per l’entrada estàndard sense salt de línia.

```sh
export ST_CONFIG="$PWD/private/app/config.local.json"
bin/synotransfer validate-config
bin/synotransfer migrate
bin/synotransfer check
bin/synotransfer serve
```

Arrenca el binari al costat de `synotransfer-source.tar.gz` o configura `sourceURL`. Per provar el producte sense cap connexió a un NAS, segueix la [guia de proves locals](testing.md).
