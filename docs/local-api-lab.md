# Proves locals de File Station

La consulta anònima identifica quines versions anuncia el NAS. El client amb sessió comprova els camps i els permisos de la carpeta de proves. L’escriptura s’activa per separat i només fa servir material sintètic.

## 1. Comprovar el client sense NAS

Des de l’arrel del repositori, amb Python 3.10 o posterior i la biblioteca estàndard.

```sh
python3 -B -m unittest discover -s tests -v
python3 -B lab/syno_info.py --help
```

Les proves simulen el transport, el Clauer i les respostes de DSM. Cobreixen errors de certificat i sessió, conflictes, lectures parcials i comparacions de contingut. No contacten amb cap equip.

## 2. Consultar versions amb autorització

Confirma la IP privada, el port HTTPS de DSM i un nom que figuri al certificat i apunti al servei correcte. Al Mac es pot identificar un servidor de fitxers amb Bonjour des de Xarxa al Finder. El nom que anuncia pot ser diferent del nom del certificat. No cal habilitar accés remot ni obrir ports al router.

Exemple amb dades fictícies. Substitueix els valors només al terminal local. Fes la prova exclusivament a l’equip autoritzat.

```sh
python3 -B lab/syno_info.py --ip 10.0.0.25 --host nas.example.org --port 5001
```

L’[eina](../lab/syno_info.py) obre una sola connexió a la IPv4 privada indicada, sense fer cap cerca DNS del nom ni utilitzar el proxy del sistema. Admet els tres blocs de l’[RFC 1918](https://www.rfc-editor.org/rfc/rfc1918.html). No descobreix equips. La xarxa local ha de tenir una ruta de confiança fins a la IP.

- El nom de `--host` s’utilitza tant per validar TLS com per indicar el servei HTTP. Si s’omet, el certificat ha de cobrir la IP. Per a una autoritat privada ja verificada es pot indicar `--ca-file` amb el seu certificat públic en PEM. [Validació amb Python](https://docs.python.org/3/library/ssl.html#ssl.create_default_context).
- Es demana `SYNO.API.Info` v1, `method=query`, a `/webapi/entry.cgi` segons la [guia de DSM](https://kb.synology.com/en-us/DG/DSM_Login_Web_API_Guide/2). El paràmetre `query` enumera `SYNO.API.Auth` i 14 API de File Station. Cap d’aquestes 15 operacions s’executa. No es demanen credencials, no s’envien galetes i no se segueixen redireccions.
- La sortida mostra els rangs anunciats, les rutes CGI reconegudes i el format JSON quan s’indica. S’ometen les dades inesperades i es marquen les API absents a `not_announced`. L’absència no identifica la causa. El programa no escriu cap informe ni fa una segona petició.

| Si passa això | Com interpretar-ho |
|---|---|
| Error TLS, codi de sortida 3 | Atura la prova. Revisa el nom, la cadena, les dates i el certificat assignat al servei a [DSM](https://kb.synology.com/en-us/DSM/help/DSM/AdminCenter/connection_certificate). No hi introdueixis credencials. |
| Error de connexió, codi 4 | Comprova l’adreça, la ruta local, el port i l’autoritat configurada. |
| 404, redirecció o HTML, codi 2 | Revisa que el nom i el port portin a DSM. Un servidor intermediari pot adreçar la petició a un altre servei. La guia de [File Station](https://global.download.synology.com/download/Document/Software/DeveloperGuide/Package/FileStation/All/enu/Synology_File_Station_API_Guide.pdf#page=16) també descriu `query.cgi`. L’eina no canvia de ruta pel seu compte. |
| JSON amb error o esquema invàlid, codi 2 | Conserva només el codi i la fase. Una resposta HTTP 200 no acredita que `success` sigui cert. |
| Catàleg llegible, codi 0 | Interseca els rangs amb les versions documentades i provades. Un rang anunciat no acredita l’autorització d’un mètode ni la seva semàntica. |

El paràmetre de consulta és una llista tancada. No s’utilitza `query=all`. Els resultats reals, inclosos els noms de domini i les combinacions de versions, es queden en un espai privat com `.local/`. Per compartir un error, reprodueix-lo amb una [resposta fictícia](../tests/test_syno_info.py).

## 3. Compte temporal i metadades

El [client autenticat](../lab/syno_files.py) requereix un compte temporal de laboratori, autorització i un certificat vigent. La guia de [creació d’usuaris de DSM](https://kb.synology.com/en-us/DSM/help/DSM/AdminCenter/file_user_create) descriu els permisos de grup, les quotes i els [privilegis d’aplicació](https://kb.synology.com/en-eu/DSM/help/DSM/AdminCenter/application_appprivilege?version=7).

1. Crear `example_transfer_test` sense administració, amb accés a File Station i una sola carpeta de proves. Comprovar els permisos efectius del compte, inclosos els heretats. No canviar els drets del grup general per habilitar la prova.
2. Escollir la carpeta personal del compte temporal (`--home`) si està habilitada. Sense aquesta opció, el client utilitza una carpeta compartida de laboratori preexistent anomenada `/TransferTestArea`. No accepta una ruta arbitrària.
3. Començar amb la consulta de metadades. Sense `--write` ni `--recheck`, el client verifica el catàleg, obre una sessió, comprova que `is_manager` sigui fals, consulta `getinfo` de la carpeta exacta i demana `logout`. No enumera el contingut de l’arrel.

```sh
python3 -B -m lab.syno_files --ip 10.0.0.25 --host nas.example.org --home
```

El client usa [`SYNO.API.Auth` v6](https://kb.synology.com/en-us/DG/DSM_Login_Web_API_Guide/3) amb `session=FileStation`, `format=cookie` i `enable_syno_token=yes`. La contrasenya i el segon factor es demanen al terminal. L’inici de sessió es fa amb POST. La galeta `id` i la capçalera `X-SYNO-TOKEN` viatgen per HTTPS i només es mantenen en memòria. La capçalera és una opció observada al [client Python de referència](https://github.com/N4S4/synology-api/blob/41e2a0456977ac5759095146b76f20d6553fe633/synology_api/auth.py#L817-L839) i provada localment. La guia de DSM també descriu el paràmetre `SynoToken`. No es desen dispositius de confiança ni es reintenta una contrasenya rebutjada.

### Clauer opcional al Mac

Amb autorització per conservar una clau de laboratori, es pot utilitzar el [Clauer de macOS](https://support.apple.com/guide/keychain-access/what-is-keychain-access-kyca1083/mac). La clau queda associada al nom, port, adreça IP i usuari exactes. Valida primer l’equip amb la consulta anònima. Adapta els valors ficticis a la teva instal·lació i mantén `-w` al final perquè l’eina del sistema demani la clau sense incloure-la a l’ordre.

```sh
/usr/bin/security add-generic-password -s 'org.synotransfer.lab/nas.example.org:5001/10.0.0.25' -a example_transfer_test -l 'SynoTransfer · Compte NAS de laboratori' -w
python3 -B -m lab.syno_files --ip 10.0.0.25 --host nas.example.org --home --keychain
```

El client comprova el certificat amb la confiança predeterminada abans de llegir aquesta entrada. Amb `--keychain` no s’admet `--ca-file`. Si hi ha MFA, afegeix `--otp` i introdueix el codi efímer al terminal. El Clauer no substitueix el segon factor. No executis contribucions sense revisar amb un compte de laboratori actiu. Quan es retiri el compte, elimina’n l’entrada a Accés a Clauers.

### Camps esperats segons la guia

Aquesta taula descriu el [contracte de `list`](https://global.download.synology.com/download/Document/Software/DeveloperGuide/Package/FileStation/All/enu/Synology_File_Station_API_Guide.pdf#page=31) i el de [`getinfo`](https://global.download.synology.com/download/Document/Software/DeveloperGuide/Package/FileStation/All/enu/Synology_File_Station_API_Guide.pdf#page=35). Els camps són hipòtesis per contrastar amb cada instal·lació.

| Camp | Tipus o forma a comprovar | Què permet decidir |
|---|---|---|
| `data.total`, `data.offset` i `data.files` | Dos enters i una llista a `list`. `getinfo` retorna `files`. | Si es pot paginar sense carregar tota la carpeta. |
| `files[].name`, `path`, `isdir` | Dues cadenes i un booleà. | Com representar fitxers i carpetes a l’explorador. Una ruta no és una identitat estable. |
| `additional.size`, `additional.type` | Mida en bytes i extensió quan pertoqui. | Com calcular la mida del lot i mostrar-ne el tipus. L’extensió no valida el contingut. |
| `additional.time` | `atime`, `mtime`, `ctime`, `crtime` quan estiguin disponibles. | Quines dates pot mostrar el panell. La data de modificació no demostra la versió immutable. |
| `additional.perm` | `posix`, `is_acl_mode` i `acl`, amb `read`, `write`, `append`, `del` i `exec` si hi són. | Què declara la sessió actual. No prova els drets d’un altre usuari ni el dret de compartir després de tancar sessió. |

## 4. Escriptura i conflicte de nom

Només quan estigui autoritzada l’escriptura sobre el compte temporal, executa una prova amb `--write`. Per defecte s’utilitza `Upload` v2. Si el catàleg anuncia la v3 també es pot assajar per separat amb `--upload-version 3`.

```sh
python3 -B -m lab.syno_files --ip 10.0.0.25 --host nas.example.org --home --write
```

En el mode ordinari es creen **una carpeta nova i una mostra de 4 KiB**. Es comprova que la carpeta és buida i que el compte pot crear el fitxer. La pujada envia `create_parents=false` i omet `overwrite`. El client compara la mida, la baixada sencera i un interval interior. A continuació intenta enviar contingut diferent **només amb el nom de la mostra pròpia** i torna a llegir l’original, fins i tot si la resposta s’ha perdut. No hi ha cap instrucció per esborrar, moure o compartir fitxers.

Els [errors generals i específics de File Station](synology-api.md) s’han d’interpretar al cos de la resposta. Un HTTP 200 pot acompanyar un 414 de DSM. Un temps d’espera esgotat no és ni un èxit ni un permís per repetir automàticament una escriptura. El resultat distingeix la conservació dels bytes de la confirmació del conflicte.

### Dues aportacions amb el mateix nom

La combinació `--write --separate` crea dues subcarpetes d’aportació dins d’un directori nou. Les dues mostres tenen 4 KiB, contingut diferent i el mateix nom. Cada aportació té el seu fitxer. Es fan dues pujades amb connexions separades de la mateixa sessió. El client verifica la mida i el resum de cada resultat. L’informe identifica si les operacions s’han solapat al client.

```sh
python3 -B -m lab.syno_files --ip 10.0.0.25 --host nas.example.org --home --write --separate --upload-version 3
```

El motiu de separar les aportacions és una observació local. Quan dues operacions coincidien en un sol camí, ambdues van indicar èxit però només va quedar una entrada. En separar-les, les dues mostres es van recuperar íntegres, també en obrir una sessió nova.

Aquesta comprovació és petita i acotada. No acredita simultaneïtat interna al servidor, exclusió entre comptes, comportament en carpetes d’equip o resistència a un tall de corrent.

## 5. Represa amb una sessió nova

El client genera un informe a `.local/`. Per comprovar una mostra pròpia ja verificada, substitueix el nom de l’exemple pel nom de l’informe original que té el resum SHA-256. Aquesta modalitat és incompatible amb `--write`.

```sh
python3 -B -m lab.syno_files --ip 10.0.0.25 --host nas.example.org --home --recheck prova-exemple.json --compare-metadata
```

En una nova sessió, el client comprova la carpeta generada, el nom exacte, la mida i el resum. Per a un informe de `--separate`, omet `--compare-metadata`. En aquest cas només es validen els dos continguts de forma independent. Per a una mostra individual, el client comprova també els rangs. Assaja inici, tram intermedi, final, sufix, posició fora de límit i [`If-Range`](https://www.rfc-editor.org/rfc/rfc9110.html#section-13.1.5) amb el validador rebut i un altre de diferent. Una resposta completa de 200 amb un validador diferent s’ha de tractar com una baixada nova. Amb `--compare-metadata` també es contrasten els camps de `getinfo` per GET i POST.

Els informes no contenen contrasenyes, identificadors de sessió o valors de negoci dels fitxers. Sí que identifiquen la mostra sintètica i poden incloure’n el resum. Són privats. En sortir, comprova `logout` i revisa els resultats, especialment `sample_preserved`, `conflict_confirmed`, `range.verified` i `range_contract`. Si es perd la connexió, no pressuposis que s’ha tancat la sessió. Les mostres queden disponibles per a la inspecció posterior del responsable del laboratori.

## Evidència inicial i límits

En una instal·lació, totes dues versions de pujada han conservat la mostra quan s’ha repetit el nom després d’acabar la primera operació. L’API ha retornat l’error general 414. També s’han pogut reconstruir mostres de 4 KiB per intervals en una altra sessió, i `getinfo` ha retornat els mateixos camps i tipus amb GET i POST. Els resultats descriuen un compte temporal i una carpeta personal. No acrediten una escriptura exclusiva sota concurrència ni la represa de pujades grans.

Les API de Drive tenen un [contracte diferent](synology-api.md). El catàleg de File Station no demostra si les sol·licituds natives de Drive estan disponibles.

## Validacions pendents

L’inventari és només una part de ST02 del [pla de treball](backlog.md). Cal repetir P08 i P09 en arrels autoritzades representatives i comprovar canvis de permisos i de versió. [P03–P07 i P09–P13](proof-of-concepts.md) tracten per separat drets, identitat, baixada i recepció. Les proves de càrrega van en un [banc aïllat](benchmarking.md).
