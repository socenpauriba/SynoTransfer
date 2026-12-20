# Rendiment i dimensionament

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

Encara no sabem quin Synology hi ha, com estan configurats els discos ni quin cabal real ofereix la connexió. Els càlculs següents donen ordres de magnitud i condicions d’admissió. Cap xifra és un resultat del NAS de la instal·lació.

## Quant dura la xarxa com a mínim

Per a un volum decimal `V` en GB i un cabal sostingut de dades útils `B` en Mbit/s, el temps en segons és `8.000 × V / B`. Si s’utilitza la velocitat nominal de l’enllaç, el resultat és un mínim ideal sense cap sobrecàrrega. GB i TB són decimals. MiB i GiB són binaris.

| Dades | 20 Mbit/s | 100 Mbit/s | 300 Mbit/s | 1 Gbit/s | 2,5 Gbit/s |
|---|---:|---:|---:|---:|---:|
| 100 GB | 11 h 06 min 40 s | 2 h 13 min 20 s | 44 min 27 s | 13 min 20 s | 5 min 20 s |
| 500 GB | 2 d 07 h 33 min 20 s | 11 h 06 min 40 s | 3 h 42 min 14 s | 1 h 06 min 40 s | 26 min 40 s |
| 200 × 5 GB | 4 d 15 h 06 min 40 s | 22 h 13 min 20 s | 7 h 24 min 27 s | 2 h 13 min 20 s | 53 min 20 s |

En una baixada pública compten la **pujada de la seu** i la baixada del destinatari. En una recepció compten les direccions contràries. A 2 Mbit/s, 500 GB ja superen els 23 dies. Cal informar-ne abans de començar i ajustar el calendari, el suport de recuperació i l’espai que quedaria ocupat.

En TCP, el producte cabal × temps d’anada i tornada orienta sobre els bytes que cal poder tenir en trànsit. A 1 Gbit/s i 50 ms són 6,25 MB. Una finestra insuficient, la pèrdua o esperar una resposta després de cada fragment poden dominar el temps fins i tot amb bons discos. [RFC 7323](https://www.rfc-editor.org/rfc/rfc7323.html) i [mida dels fragments](transfer-engine.md). Mesurar sense alterar paràmetres del nucli de DSM.

## Pressupost de temps per trajecte

| Trajecte | Què mesurar conjuntament | Què sumar si no se solapa |
|---|---|---|
| Temporal de sortida | Mínim entre lector del dispositiu, càlcul del navegador, WAN, TLS, motor i escriptura de disc. | Torn, confirmacions de fragments, sincronitzacions i verificació abans de publicar. |
| Original del NAS | Mínim entre lectura DSM, API, connector, motor, proxy i WAN de sortida. | Autorització, primer byte, obertures i canvis de fitxer. Si hi ha emmagatzematge intermedi ocult, mesurar-lo per separat. |
| Recepció d’un fitxer | Pujada recuperable i, després de segellar, lectura local cap a l’API i nova escriptura. | Verificació, comprovació del NAS per lectura si cal i confirmació final. El segon tram d’un únic fitxer no comença al primer byte. |
| Recepció d’un lot | Després del primer fitxer es poden solapar entrada, verificació i lliurament en fitxers diferents. | Mesurar temps d’omplir i buidar la cua, cabal de l’etapa més lenta i contenció al mateix conjunt de discos. |
| ZIP | Cost per obrir cada entrada, suma de lectures i sortida efectiva. | Compressió quan la CPU limita. En ZIP preparat, afegir escriptura, espera i lectura posterior. |

Exemple de planificació amb cabals **hipotètics independents**. Rebre 500 GB a 100 Mbit/s ocupa 40.000 s. Si el segon tram mou 100 MB/s i la comprovació de tornada llegeix 200 MB/s, afegeixen 5.000 i 2.500 s en sèrie. El mínim d’aquest exemple arriba a 13 h 11 min 40 s, sense altres costos. Una lectura de verificació addicional del temporal a 200 MB/s hi sumaria 41 min 40 s. Per això convé mesurar fins al rebut i aprofitar passades compatibles.

## Espai i càrrega dels discos

Mantenir un registre de reserves per **conjunt físic**, volum i quota de carpeta. Dos volums Docker en un mateix grup de discos competeixen pels mateixos recursos. La xifra d’espai lliure pot incloure capacitat que DSM, les versions de Drive o una altra aplicació necessiten aviat.

```text
Disponible per admetre = lliure observat
                        − marge imprescindible de DSM i altres serveis
                        − creixement previst fins a la pròxima revisió
                        − reserves pendents encara no materialitzades
Cost incremental = parcials i temporals nous
                 + nova ocupació permanent i preparació simultània
                 + derivats, historial, paperera i espai de treball addicional
```

Admetre només si el cost cap en cada restricció aplicable. Quan una escriptura materialitza part d’una reserva, restar-la del pendent sense tornar a comptar-la contra el lliure observat. Sincronitzar la lectura d’espai amb el comptador, utilitzar estimació conservadora entre mostres i revalidar abans de cada fase. No comptar com a alliberat l’espai que retenen instantànies o fitxers oberts.

| Cas | Ocupació incremental mínima que cal pressupostar abans dels marges |
|---|---|
| Original de 500 GB compartit sense còpia | Metadades i búfers acotats. Cap reserva de 500 GB per al contingut. Comprovar que DSM i el proxy tampoc generin fitxers intermedis. |
| Temporal de 500 GB | 500 GB per a l’objecte si el segellat és un canvi de nom al mateix volum. ZIP preparat sense compressió pot afegir uns altres 500 GB més capçaleres. |
| Entrada de 500 GB sobre el mateix conjunt | 500 GB propis i 500 GB a la recepció, almenys 1 TB de punta. Si la publicació implica una segona còpia al NAS, fins a 1,5 TB abans de versions o instantànies. |
| 200 × 5 GB de recepció | 1 TB final. Amb finestra comprovada de 4 fitxers encara presents al temporal, 20 GB transitoris addicionals com a pressupost conservador, més espai extra de DSM. Cal frenar el navegador quan s’omple la finestra. Si no es retiren fins al final, reservar fins a 2 TB més marges. |
| Milers de fitxers petits | Mesurar blocs realment assignats, metadades, directoris, sincronitzacions i índexs. La suma de longituds no és una cota suficient. |

Una finestra de quatre fitxers de 5 GB no és un límit de 20 GB per a qualsevol lot. Reservar per mida de cada element i garantir des del començament el pressupost de destinació del lot quan es promet acceptar-lo. Si la quota no es pot reservar de forma exclusiva a DSM, marcar aquesta part com a previsió i mantenir marge i revalidació. Un altre usuari pot ocupar l’espai mentre puja el client.

Una entrada amb comprovació de tornada pot escriure prop de `2 × V` i llegir `2 × V`, o `3 × V` si es rellegeix el temporal abans de lliurar-lo. És E/S lògica abans de memòria cau, redundància, instantànies i escriptures internes de DSM. Per a 500 GB són fins a 2,5 TB d’E/S lògica en aquest darrer escenari, sense comptar una còpia de publicació. Mesurar també latència p95 i p99 de disc, IOPS, cua de dispositiu i temps de sincronització.

## Maquinari que val la pena provar

Els valors són **perfils de laboratori proposats**, sense atribuir-los al NAS disponible ni a mínims oficials de Synology. La condició real és mantenir lliure el pressupost de DSM, Drive i File Station durant la càrrega combinada. La memòria instal·lada per si sola no ho acredita.

| Recurs | Punt de partida per al pilot limitat | Recomanat per caracteritzar el servei |
|---|---|---|
| CPU | AMD64 o ARM64 amb imatges natives compatibles i equivalent a 2 nuclis amb temps disponible. Començar amb un flux. | 4 o més nuclis amb marge sostingut, acceleració criptogràfica comprovada i capacitat reservada per al NAS. |
| RAM | Provar 8 GiB instal·lats només si continuen disponibles uns 4 GiB per al conjunt de SynoTransfer. Sense antivirus local pesant ni observabilitat completa. | Provar 16 GiB o més i almenys 8 GiB de marge per a servei i pics. Redimensionar si l’anàlisi o la memòria cau de disc ho exigeixen. |
| Xarxa | LAN d’1 Gbit/s estable per mesurar la referència, accés públic futur viable i WAN mesurada en ambdós sentits. | LAN de 2,5 Gbit/s o superior si el disc i l’API superen 1 Gbit/s. WAN segons el termini de servei. |
| Disc | Espai privat xifrat, sincronització i canvi de nom segur verificats. Reserva pel fitxer més gran i els trams simultanis. | Grup o dispositiu separat per a temporals o metadades si la latència de disc ho justifica. Redundància, SAI i còpia independent. |
| Programari | DSM i paquets compatibles, Container Manager amb recursos i aïllament comprovables, API habilitada i TLS vàlid. | Equip de proves representatiu i via de reversió abans d’actualitzar DSM, Drive o les imatges. |

Exemple de pressupost per iniciar la mesura, en MiB. Dos proxies 128, panell 512, control 384, treballador 256, motor 512, dos connectors 384 en total, PostgreSQL 768 i mètriques bàsiques 256. Sumen 3.200 MiB i deixen 896 MiB d’un pressupost de 4 GiB. Mesurar la memòria resident i la que carrega cada grup de control, inclosa la memòria cau. Si no hi cap, reduir funcions o separar processos en un altre host. Els valors encara s’han de mesurar abans de definir els límits de producció.

Si s’afegeix ClamAV, la [guia de desplegament en Docker](https://docs.clamav.net/manual/Installing/Docker.html) recull una orientació del 2020 de 3 GiB com a mínim i 4 GiB preferibles. La [recàrrega concurrent de signatures](https://raw.githubusercontent.com/Cisco-Talos/clamav-documentation/main/src/manual/Installing/Docker.md) pot augmentar la demanda. Amb 4 GiB addicionals, l’exemple de SynoTransfer passa a 7.296 MiB abans de marges, memòria cau i altres serveis. Mesurar la recàrrega sota càrrega i comprovar la [cobertura real per mida](security.md) abans de reservar aquest recurs.

### Derivar els límits

#### Memòria

Mesurar base en repòs, increment màxim per classe de flux, memòria de connexions, fitxers en cua, ZIP i pics. Si cada flux utilitza tres búfers de 256 KiB i n’hi ha quatre, aquests búfers ocupen 3 MiB. TLS, kernel, gestor de memòria, compressió i objectes de metadades s’hi afegeixen. La [referència de memòria de Go](https://go.dev/doc/gc-guide) descriu un límit tou. Reservar marge sota el límit real del [contenidor](https://docs.docker.com/engine/containers/resource_constraints/).

#### CPU

Mesurar segons de CPU per GiB útil i per mil obertures, per procés. A un cost observat `c` en segons de CPU per GiB i `k` nuclis disponibles, la cota teòrica és `k / c` GiB/s per a aquella barreja. Mesurar TLS, SHA-256, verificació, BLAKE3 opcional, ZIP sense compressió i amb compressió. Incloure temps de GC, estrangulament i espera de disc.

#### Descriptors

Fer inventari en repòs i per classe activa. El proxy necessita extrems de client i d’origen. El motor pot tenir sòcols, parcial, diari i directori per operació. El lector manté connexió entrant i sortint. [`worker_connections` de Nginx](https://nginx.org/en/docs/ngx_core_module.html#worker_connections) inclou connexions al servidor següent. Mesurar ús màxim, sostre `nofile` i reserva per a control i registres. HTTP/2 pot tenir més fluxos que connexions.

#### Connexions persistents

Començar assajant 6 connexions del control i 4 del treballador a PostgreSQL inclòs el client de cua quan sigui possible. Comptar també supervisió, migracions, sondes i connexions independents de biblioteques. Si cal, dividir pressupostos. Reservar accés per a administració i revocacions. [`work_mem` pot multiplicar-se per operació i sessió](https://www.postgresql.org/docs/current/runtime-config-resource.html#GUC-WORK-MEM). No associar una connexió de base a cada pujada.

#### API i client

Limitar per compte i servidor les sessions i connexions HTTP, diferenciar ordres de dades i reservar una comprovació de drets. Mesurar temps de renovació i impacte de la indexació de Drive. Al navegador, mesurar memòria de dos fragments simultanis amb resum, resposta de la interfície i cost de tornar a llegir un prefix.

El nombre admissible és el mínim dels límits per CPU, RAM, descriptors, transport, places de l’API i disc. Per a cada recurs, restar la base i la reserva necessària abans de dividir pel cost marginal observat. En càrregues mixtes, sumar el cost de totes les classes. Validar sempre el resultat amb l’assaig conjunt, perquè ni disc ni CPU escalen linealment.

## Quan canviar el desplegament

Mantenir-ho al NAS mentre conservi el marge necessari per al treball habitual, la separació de xarxa, els temps de control i el [pressupost de rendiment](benchmarking.md). Si només falta CPU per a xifratge, ZIP o antivirus, provar els serveis corresponents en una màquina privada mesurant el trànsit addicional. Si el límit és la línia de la seu, moure el control no accelera la lectura dels originals. Si fallen l’aïllament o el maquinari, comparar el [desplegament amb Coolify](deployment.md) abans de retallar garanties.
