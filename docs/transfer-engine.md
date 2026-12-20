# Motor de transferències

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

El candidat és un procés Go que incorpora el gestor de tusd v2.10.4 i un adaptador d’emmagatzematge limitat al volum de SynoTransfer. Uppy gestiona la selecció, la cua i els controls al navegador. L’autorització és externa al protocol. Tota lectura permanent i tot lliurament a una carpeta corporativa passen pel [connector](synology-api.md).

## Elecció del protocol

| Opció | Què permet | Cost i decisió |
|---|---|---|
| [tus 1.0.0](https://tus.io/protocols/resumable-upload) | Crear un recurs, consultar el desplaçament i afegir bytes des d’aquell punt. | Adequat per a disc seqüencial i recuperació. Cal validar mètodes, durabilitat, quotes i ampliacions reals. |
| Multipart d’un formulari HTTP | Enviar camps i fitxer en una petició. | És el camí documentat de File Station. Una resposta perduda no dona una llista de fragments acceptats. |
| [S3 Multipart Upload](https://docs.aws.amazon.com/AmazonS3/latest/userguide/mpuoverview.html) | Parts independents, enumeració, confirmació o avortament. | Interessant per a un proveïdor S3 futur. Amb [10.000 parts](https://docs.aws.amazon.com/us_en/AmazonS3/latest/userguide/qfacts.html), una sola peça de 500 GB necessita almenys 50 MB per part de mitjana. No suposar aquest protocol al NAS. |
| Fragments propis fora d’ordre | Diversos escriptors del mateix fitxer. | Requereix rangs no solapats, mapa de buits, comprovacions i muntatge final. Només si les proves a xarxes de molta latència demostren una necessitat. |
| Passar els bytes directament del navegador a `Upload` | Pot reduir temps fins a destí i escriptures locals. | Sense represa o confirmació parcial del NAS, una caiguda tardana faria repetir la WAN. Inadequat com a comportament predeterminat. |

L’extensió de concatenació de tus separa fitxers parcials. En el [magatzem local de tusd](https://github.com/tus/tusd/blob/cced88dac154c159094f80e8b6dc4847f7702dfd/pkg/filestore/filestore.go#L340-L375) implica copiar-los. El primer pilot paral·lelitza **fitxers diferents**. Ni HTTP multipart ni `Transfer-Encoding: chunked` proporcionen, per si sols, una posició recuperable.

## Pujada recuperable al volum propi

```mermaid
sequenceDiagram
    actor B as Navegador
    participant M as Motor tusd
    participant A as Control
    participant T as Volum temporal
    participant Q as Cua persistent
    participant W as Treballador
    B->>M: Declara l’aportació i demana reserva
    M->>A: Comprova la petició i reserva el lot
    A-->>M: Identificadors i límits autoritzats
    M-->>B: Permís per fitxer i política de fragments
    B->>M: POST amb Upload-Length i clau de creació
    M->>A: Verifica titular, saldo, mètode i generació
    M->>T: Crea parcial exclusiu i registre de posició
    M-->>B: 201 amb Location opaca
    loop Cada fragment confirmat
        B->>M: PATCH amb posició, longitud prevista i resum
        M->>A: Valida la petició o renova el permís
        M->>T: Escriu, comprova i sincronitza
        T-->>M: Nova posició durable
        M-->>B: 204 amb Upload-Offset
    end
    opt Resposta perduda o tall
        B->>M: HEAD amb autorització vigent
        M-->>B: Posició durable i longitud total
    end
    M->>A: Notifica longitud completa, inclòs el cas buit
    A->>Q: Registra la feina amb la transició
    W->>Q: Reserva la feina
    W->>M: Demana verificar i segellar
    M-->>A: Resultat per fitxer
    M->>A: Consulta l’estat autoritzat
    A-->>M: Verificat o amb incidència
    M-->>B: Pendent de lliurament al NAS o amb incidència
```

El diagrama mostra la recepció des de la pàgina pública, amb el proxy omès. Per a un temporal del personal, el panell privat demana la reserva al control. A partir del POST de tus, els bytes segueixen el mateix circuit. En aquesta modalitat, el resultat íntegre queda pendent de publicació pel titular. Cap navegador té una ruta directa al control intern.

### Regles de protocol

- Consultar `OPTIONS` i anunciar únicament el que suporta el desplegament complet. Per al pilot, crear amb longitud coneguda i sense bytes al POST. No admetre longitud diferida, concatenació, càrrega en la creació ni cap variant experimental si no s’ha validat. Si es restringeix la superfície del gestor, filtrar també l’anunci de capacitats. Rebutjar la substitució del mètode HTTP i normalitzar la ruta abans d’autoritzar.
- Una clau d’alta per fitxer vincula reserva i ID opac. `201 Created` porta una `Location` del mateix origen, sense secret ni nom de fitxer. Si es perd, el control recupera l’únic ID associat. No reutilitzar metadades rebudes com a noms físics. En fitxers buits, verificar i segellar també la creació sense PATCH.
- `HEAD` autoritzat retorna `Upload-Offset`, `Upload-Length`, versió tus i `Cache-Control: no-store`. Fer-lo després d’un tall, mai decidir segons el percentatge local. Amb una URL de represa no es dona dret a crear un altre objecte. Cal provar la [conducta del client 4.3.1](https://github.com/tus/tus-js-client/blob/v4.3.1/lib/upload.js#L655-L701) quan el HEAD falla.
- `PATCH` amb `Tus-Resumable: 1.0.0`, `Content-Type: application/offset+octet-stream` i posició exacta. Verificar llargada del fragment, límit pendent i suma sense desbordament mentre es llegeix. Si el cursor divergeix, `409` sense escriure i nou HEAD. Per a un bloqueig transitori, respectar el codi real del gestor i el retard indicat. Per a una sessió revocada, no reintentar.
- Activar el [bloqueig exclusiu per ID de tusd](https://github.com/tus/tusd/blob/v2.10.4/pkg/handler/unrouted_handler.go#L770-L831) i comprovació complementària de generació. Un únic procés escriptor per volum al pilot. No donar accés general a GET o DELETE de tusd. Es cancel·la mitjançant una ordre del domini que també invalida permisos i programa neteja.
- El navegador ofereix pausa i represa per element i per lot. La cancel·lació d’un PATCH no confirma que el servidor no hagi persistit res. Consultar-ne la posició real fins i tot després d’una pausa voluntària.

## Mida del fragment

Començar assajant 8, 32 i 64 MiB a la LAN i afegir 1 i 4 MiB per a connexions lentes. Mantenir una mida fixa durant cada càrrega fins a validar l’adaptació. Amb un sol PATCH pendent, una aproximació del cabal és `C / (C / B + RTT + F)`, on `C` són bytes, `B` és el cabal útil sense esperes, `RTT` és el temps d’anada i tornada i `F` és l’espera extra de validació i persistència. Mesurar aquests últims termes sense comptar-los dues vegades.

A 1 Gbit/s teòric, 50 ms de RTT i 10 ms addicionals hipotètics, 8 MiB ocuparien uns 67 ms de transmissió i 60 ms d’espera. Amb 64 MiB serien uns 537 ms de transmissió per la mateixa espera. En canvi, 64 MiB a 2 Mbit/s ja superen quatre minuts. Triar el fragment més petit que assoleixi el cabal objectiu sense excedir la durada admesa per petició, la memòria del client o el cost de repetir-lo. Ajustar-lo a la propera pujada. Canviar-lo a mig fitxer només si el client, el verificador i el registre de posicions ho admeten.

## Integritat i persistència

El [magatzem estàndard](https://github.com/tus/tusd/blob/cced88dac154c159094f80e8b6dc4847f7702dfd/pkg/filestore/filestore.go#L301-L317) no prova que la posició retornada al client resisteixi un tall de corrent. Es proposa validar un adaptador de la [interfície `Upload`](https://github.com/tus/tusd/blob/cced88dac154c159094f80e8b6dc4847f7702dfd/pkg/handler/datastore.go#L86-L125) amb aquestes propietats. És la principal ampliació del motor i s’ha de provar abans d’escollir-lo definitivament.

1. Abans d’acceptar el cos, el motor obté la posició confirmada sota bloqueig, fixa la llargada autoritzada i obre un parcial exclusiu dins l’arrel pròpia. En crear-lo sincronitza també el directori quan el sistema ho requereix.
2. Escriu directament al final confirmat amb un lector limitat i càlcul incremental de SHA-256. El client de SynoTransfer ha d’enviar el resum del cos del fragment. La [norma tus](https://tus.io/protocols/resumable-upload#checksum) inclou una extensió opcional que [el gestor de tusd 2.10.4 no anuncia](https://github.com/tus/tusd/blob/v2.10.4/pkg/handler/unrouted_handler.go#L132-L143). No anunciar-la artificialment. Provar [`Content-Digest`, RFC 9530](https://www.rfc-editor.org/rfc/rfc9530.html) com a requisit del perfil privat de SynoTransfer als PATCH, amb middleware i adaptador de transport del client. Rebutjar el fragment incomplet o amb resum discrepant, sense avançar la posició.
3. En acabar un fragment vàlid, sincronitzar les dades i comprovar errors d’escriptura i tancament. Afegir al registre local durable l’ID, generació, posició inicial, llargada i resum, sincronitzar-lo i només llavors comunicar la posició nova. Si es trenca abans de confirmar, recuperar fins al darrer registre complet, validar-lo i descartar només una cua no confirmada del parcial propi. Un registre avançat respecte al disc obliga a quarantena.
4. Si el gestor considera acabada la pujada abans que es pugui comprovar el cos, interceptar aquest punt a l’adaptador. Els errors de lectura del transport també han de comptar. Provar els casos de cos curt, excés, resposta perduda i finalització sense avís. Si no es poden assegurar aquestes propietats, no acceptar el motor tal com està. [Ordre de lectura i finalització](https://github.com/tus/tusd/blob/v2.10.4/pkg/handler/unrouted_handler.go#L895-L1038).
5. Calcular el resum global de la seqüència original dels bytes, **sense concatenar resums parcials**. Es pot mantenir un càlcul incremental per a la trajectòria normal. Després d’una aturada, recalcular el prefix verificat des de disc o fer una passada final seqüencial. No persistir estats interns de biblioteques sense contracte de compatibilitat. Confrontar la mida, els resums per fragment i, quan estigui disponible, un resum global independent del remitent.
6. Comprovar de nou els bytes de disc en una passada que també serveixi per a l’anàlisi o el lliurament, si és segur. Per a temporals de sortida cal completar la verificació abans de publicar. Per a recepcions, comprovar l’objecte escrit a Synology abans de declarar-lo rebut. Si no hi ha un resum fort comparable, llegir-lo de tornada amb l’API i calcular SHA-256. Un compte verificat i restringit a la nova recepció és preferible a ampliar el compte que escriu. Sense una ruta de verificació suficient, no s’habilita el lliurament automàtic.
7. Segellar en una ubicació immutable de l’espai propi amb canvi de nom exclusiu i sincronització dels directoris afectats. La transacció que actualitza l’estat i genera la següent tasca és diferent de l’operació de disc. Cal poder refer-la. [`fsync`](https://man7.org/linux/man-pages/man2/fsync.2.html) i [`renameat2` amb `RENAME_NOREPLACE`](https://man7.org/linux/man-pages/man2/rename.2.html) descriuen primitives locals. Cal comprovar-ne el suport al volum real i no extrapolar-les a DSM via HTTP.

El registre de fragments es manté amb el parcial i es compacta després de validar-lo. PostgreSQL conserva un resum de posició i estat, actualitzat per lots. La recuperació no depèn de l’última mostra. El cost de sincronitzar cada fragment es mesura abans d’agrupar confirmacions. Una confirmació anticipada que es pugui perdre no és acceptable. Un SAI ajuda davant un tall, però no substitueix ni les proves de disc ni les còpies de seguretat.

### Dos punts crítics de la integració

Al navegador, [Uppy passa la petició i el fitxer a `onBeforeRequest`](https://github.com/transloadit/uppy/blob/b1727e554af6e757cf6654ec077bce0a4c9059f3/packages/@uppy/tus/src/index.ts#L259-L306). En el [client JavaScript de tus 4.3.1](https://github.com/tus/tus-js-client/blob/v4.3.1/lib/upload.js#L1006-L1022), aquesta funció rep la petició abans de cridar `send(body)`. No rep directament el cos que ha resultat de [tallar la font](https://github.com/tus/tus-js-client/blob/v4.3.1/lib/upload.js#L794-L856). Per evitar calcular el resum d’un tros diferent del que s’acaba transmetent, P14 ha de provar l’adaptació pública [`HttpStack` i `HttpRequest.send`](https://github.com/tus/tus-js-client/blob/v4.3.1/lib/index.d.ts#L104-L129) sobre el [transport del navegador](https://github.com/tus/tus-js-client/blob/v4.3.1/lib/browser/httpStack.js#L29-L69). Calcular sobre el `Blob` concret abans de delegar l’enviament, respectar una cancel·lació durant el càlcul i conservar el progrés. El navegador controla [`Content-Length`](https://developer.mozilla.org/en-US/docs/Glossary/Forbidden_request_header). Acordar la llargada esperada amb el motor a partir de la política i la posició, i contrastar-la amb els bytes reals fins i tot si aquesta capçalera no arriba.

Al servidor, el [lector de cos de tusd 2.10.4](https://github.com/tus/tusd/blob/v2.10.4/pkg/handler/body_reader.go#L47-L127) pot retenir un error de transport i acabar retornant fi de flux al magatzem. El [gestor](https://github.com/tus/tusd/blob/v2.10.4/pkg/handler/unrouted_handler.go#L966-L1022) consulta l’error després de `WriteChunk` i intenta finalitzar si la posició calculada arriba a la mida, fins i tot amb un error previ. El [context del magatzem](https://github.com/tus/tusd/blob/v2.10.4/pkg/handler/context.go#L37-L65) també pot retardar la cancel·lació. Implicacions per al prototip de laboratori.

- Conservar una prova independent del cos real, error de lectura i cancel·lació abans del lector intern. Validar llargada exacta, resum, dret i generació. Davant error, descartar només els bytes provisionals encara no confirmats. Si no queda cap byte nou al magatzem, retornar zero avenç i l’error. Si el resultat del disc és incert, bloquejar l’objecte i reconciliar.
- `GetInfo` ha de derivar la posició del registre confirmat. `FinishUpload` només tanca la recepció del transport amb proves íntegres. Cap notificació del gestor publica el fitxer ni crea un rebut final del NAS. Fer idempotent el cas en què la posició ja era completa i va fallar l’avís.
- Assajar l’última lectura amb dades i error simultanis, tancament prematur, mida incorrecta, cancel·lació per revocació i confirmació de disc seguida d’una pèrdua de resposta. Si l’adaptador no permet aïllar els bytes provisionals, provar una etapa temporal d’un sol fragment amb cost d’E/S mesurat. Si tampoc és segura, revisar ADR-01.

## Cost dels resums

[SHA-256 de Go](https://pkg.go.dev/crypto/sha256) és la primera opció per a la interoperabilitat. [BLAKE3](https://github.com/BLAKE3-team/BLAKE3) mereix una comparació en el processador real si el càlcul domina. No barrejar algoritmes entre extrems ni assumir què vol dir `hash` a Drive. Mesurar segons de CPU per GiB, cabal amb i sense càlcul, lectures addicionals i càrrega del navegador. Una sola relectura de 500 GB a 200 MB/s afegeix com a mínim 2.500 s si es fa en sèrie.

[`SubtleCrypto.digest`](https://developer.mozilla.org/en-US/docs/Web/API/SubtleCrypto/digest) necessita el missatge complet que se li passa. Limitar-lo a fragments acotats fora del fil de la interfície o fer servir una biblioteca incremental revisada. Un resum informat pel remitent ajuda a detectar corrupció accidental. No prova que el contingut sigui benigne. Si Uppy no pot vincular inequívocament capçalera i tros en cada reintent, usar el client tus directament per al transport, conservant Uppy per a la selecció i les cues.

## Fluxos segons la propietat

| Operació | Moviment | Condició de finalització |
|---|---|---|
| Temporal | Navegador → motor → parcial → objecte segellat propi. | Tots els elements requerits són íntegres i publicables. La caducitat retira primer referències. |
| Original del NAS | API → connector de lectura → motor → destinatari. | S’ha servit la representació autoritzada. No es mou, duplica ni elimina l’original. |
| Petició genèrica | Navegador → temporal recuperable → connector → bústia corporativa aprovada. | Existeix un rebut verificat de la versió i destinació previstes. |
| Petició específica | Mateix trajecte, amb un vincle immutable a la carpeta escollida. | Dret vigent al final i confirmació de cada fitxer. El [flux de recepció](product-flows.md) detalla els conflictes. |

No cal acumular un lot complet. El treballador pot començar a lliurar el primer fitxer segellat mentre puja el segon. Si en el futur una API documenta escriptura per parts durable, consulta de parts, verificació i confirmació exclusiva, es podrà assajar una finestra mòbil. Eliminar un fragment local abans que l’altre extrem n’hagi assumit la custòdia faria impossible recuperar-lo.
