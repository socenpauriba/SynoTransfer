# Fluxos de dades, rangs i ZIP64

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

En una baixada individual, la memòria ha de dependre del nombre de fluxos actius i de la mida dels seus búfers. La mida del fitxer només hauria de canviar la durada. Aquesta propietat s’ha de mesurar a cada procés, inclòs el proxy i el servei de Synology.

## Camí dels bytes

- En una lectura, la demanda del destinatari determina el ritme. Si la sortida s’omple, el motor deixa de llegir del connector i aquest de DSM. En una escriptura, l’espera de disc frena la lectura del cos HTTP. No interposar canals il·limitats, `readAll`, Base64 ni files de dades binàries.
- Provar búfers de 64, 256 i 1.024 KiB reutilitzables, amb nombre màxim reservat. Si es compten bytes, s’actualitza un resum o es comprova el dret periòdicament, cal fer-ho en el mateix recorregut. [`io.CopyBuffer`](https://pkg.go.dev/io#CopyBuffer) pot delegar en `WriterTo` o `ReaderFrom` i no emprar el búfer facilitat. Verificar què passa a la ruta real.
- En cancel·lar qualsevol extrem, propagar el context, tancar el cos i els descriptors, alliberar la plaça i persistir l’última posició comprovada. Cancel·lar també temporitzadors i feines auxiliars. Un lector de control independent pot tallar una escriptura bloquejada. No tornar una connexió amb bytes pendents al conjunt reutilitzable.
- Són fluxos simultanis en dos sentits en peticions diferents. No cal una connexió dúplex que mantingui l’ordre de tots els fitxers. Reservar connexions i CPU per a revocacions i metadades encara que les cues de dades siguin plenes.
- Provar HTTP/2 entre navegador i Nginx. Multiplexar no elimina el control de flux ni la necessitat de limitar peticions actives. Per al tram intern, començar amb HTTP/1.1 persistent i provar HTTP/2 amb DSM només si es negocia correctament. Mesurar latència, finestres, connexions i reutilització. HTTP/3 queda per a xarxes mòbils si [el mòdul de Nginx](https://nginx.org/en/docs/http/ngx_http_v3_module.html) i el tallafoc ho admeten. No acceptar dades anticipades 0-RTT en accions amb efectes.
- A HTTP/1.1, `Transfer-Encoding: chunked` serveix per emmarcar cossos de longitud desconeguda. No combinar-lo amb `Content-Length`. HTTP/2 i HTTP/3 utilitzen trames pròpies. Exigir longitud total al formulari de File Station, inclosa la sobrecàrrega multipart. [RFC 9112](https://www.rfc-editor.org/rfc/rfc9112.html), [9113](https://www.rfc-editor.org/rfc/rfc9113.html) i [9114](https://www.rfc-editor.org/rfc/rfc9114.html).
- Les vies sense còpia en espai d’usuari, com `sendfile`, són candidates per a temporals immutables sense transformació. TLS, verificació en línia, ZIP i lectura remota poden impedir-les. No delegar tota la resposta en `X-Accel-Redirect` si això impedeix tallar-la en revocar. Mesurar abans d’optimitzar.

## Baixada per rangs

Per als objectes locals verificats, [`ServeContent`](https://pkg.go.dev/net/http#ServeContent) és un candidat si es pot garantir la cancel·lació i limitar els rangs. Per als originals, el connector ha de provar primer que pot obrir **la mateixa versió** en una posició determinada. Exigir identificació forta o immutabilitat demostrada, longitud coherent i prova efectiva amb rangs. [RFC 9110, condicionals i rangs](https://www.rfc-editor.org/rfc/rfc9110.html#section-14).

| Petició d’exemple per a 1.000 bytes | Resposta comprovable |
|---|---|
| `HEAD` sense rang | Sense cos. Mateixes metadades de representació que amb GET, si es coneixen. No compta com a baixada. |
| `GET` sense rang | `200` i `Content-Length: 1000` per a l’objecte conegut, `ETag` fort opac per versió si se’n pot garantir la identitat. |
| `Range: bytes=100-199` | `206`, `Content-Range: bytes 100-199/1000`, `Content-Length: 100` i exactament aquells bytes. |
| `bytes=900-` o `bytes=-100` | `206` i bytes 900 a 999. Provar també `0-0` i final superior a la mida. |
| `bytes=1000-` | `416` i `Content-Range: bytes */1000`. Per a un objecte buit, cap interval satisfactori. |
| `If-Range` que no coincideix | Si la representació actual encara està autoritzada, ignorar el rang i tornar `200` complet. El client ha de descartar el parcial. En una compartició estàtica modificada, denegar abans de resoldre el rang. |
| Diversos rangs | El pilot admet un interval per petició. Ignorar el conjunt i servir la representació sencera només si correspon i el client ho accepta, o rebutjar combinacions abusives segons la norma. No etiquetar diversos intervals com un únic `206`. |

No aplicar compressió HTTP al contingut que es vol reprendre. Publicar `Accept-Ranges: bytes` només després de P11. En cas contrari oferir una baixada completa sense represa o excloure-la quan la represa sigui requisit. Si DSM ignora el rang i torna `200`, no llegir ni descartar centenars de GB per simular la represa. Si respon amb un `206` incoherent, tallar i invalidar la capacitat del perfil.

### Respostes del NAS

Abans de transmetre capçaleres al destinatari, comprovar estat, longitud, rang, autorització i perfil de resposta. No reenviar galetes, camps `Location`, noms interns ni HTML de la pàgina d’inici de sessió. Generar `Content-Disposition: attachment` amb nom segur i alternativa codificada, `Cache-Control: private, no-store` i `X-Content-Type-Options: nosniff`. Un fitxer JSON legítim es pot assemblar a un error de DSM. No decidir només pel primer caràcter o per l’extensió. Assajar el contracte amb fitxers JSON, HTML, buits i errors d’autenticació. Si és ambigu, tancar el flux abans de publicar.

Després d’haver començat la resposta, un error del NAS no es pot convertir en un segon codi HTTP. Tallar la connexió o el flux HTTP/2 sense afegir-hi text d’error, conservar el nombre de bytes servits i indicar al gestor que la baixada és parcial. No enviar un final de cos correcte si l’origen ha fallat.

## Descàrrega conjunta

| Modalitat | Primer byte i recursos | Represa i revocació |
|---|---|---|
| Fitxers per separat | Primer byte aviat i sense còpia addicional. Una plaça per fitxer actiu. | Represa per interval si P11 passa. La interfície pot seleccionar fitxers, però el navegador controla la carpeta local i pot demanar permís per a diverses baixades. |
| ZIP64 en directe | Obrir un origen cada vegada, escriure capçalera, contingut i descriptor, i finalment directori central. Memòria proporcional també al nombre d’entrades i als noms. | Ometre `Content-Length` quan se’n desconeix la mida. No anunciar rangs. Una interrupció pot invalidar tot l’arxiu. Cancel·lar en perdre un permís i no tancar-lo com si fos complet. |
| ZIP64 temporal preparat | Feina persistent. Cost de lectura de tots els orígens, escriptura de l’arxiu i lectura posterior. Requereix reserva i temps abans de servir. | Després de verificar i segellar, admet `Content-Length`, `ETag` i rangs. Revalidar totes les fonts abans d’obrir, durant la lectura i en reprendre. Invalidar si canvia una sola autorització. |
| ZIP de DSM | [`Download`](https://global.download.synology.com/download/Document/Software/DeveloperGuide/Package/FileStation/All/enu/Synology_File_Station_API_Guide.pdf#page=72) pot agrupar i [`Compress`](https://global.download.synology.com/download/Document/Software/DeveloperGuide/Package/FileStation/All/enu/Synology_File_Station_API_Guide.pdf#page=103) crea una sortida al NAS. | Sense garantia documental de ZIP64, primer byte, represa o cancel·lació efectiva. Evitar `Compress` sobre arrels corporatives. |

La [norma ZIP](https://pkware.cachefly.net/webdocs/casestudies/APPNOTE.TXT) preveu descriptors quan no es coneix la mida inicial i camps ZIP64. [El codi de Go](https://go.dev/src/archive/zip/writer.go) tracta mides i posicions de 32 bits i el límit d’entrades de 16 bits. Provar entrades al voltant de 4 GiB, desplaçaments superiors a 4 GiB, 65.534, 65.535 i 65.536 entrades, i l’arxiu d’1 TB en lectors macOS, Windows i 7-Zip. Comprovar CRC del ZIP i SHA-256 de cada fitxer extret. El recompte d’entrades, la memòria del directori central i l’espai del receptor poden limitar abans que el format.

Per a MP4, JPEG i arxius ja comprimits, començar amb `Store`. Comparar amb Deflate ràpid sobre una mostra de text i documents. Comprimir si el temps de xarxa estalviat supera el cost i queda CPU per servir altres usuaris. Preservar directoris relatius sanejats, resoldre col·lisions abans de començar i rebutjar entrades que puguin sortir de l’arrel d’extracció. Reservar el ZIP preparat als temporals propietat de SynoTransfer. Per als originals del NAS, oferir només fitxers separats o ZIP en directe sense còpia. Si cal represa i no s’ha acreditat per a l’arxiu en directe, oferir els fitxers per separat amb rangs validats.

## Terminis de connexió i inactivitat

Els valors de pilot serveixen per provocar, observar i ajustar els límits. La condició de progrés és moure bytes útils o acabar un pas verificable, no fer circular senyals artificials. Registrar en quin tram venç cada rellotge.

| Capa | Referència i efecte | Proposta inicial |
|---|---|---|
| Navegador | Els clients, els sistemes mòbils i les xarxes poden suspendre una pestanya. No hi ha un límit total universal. | Avisar després de 30 s sense progrés i valorar reprendre després de 120 s. No tallar un POST de finalització sense consultar-ne el resultat. |
| TCP, TLS i HTTP | Distingir connexió, negociació, capçaleres, separació entre lectures i durada total. | 5 s per connectar a la LAN, 10 s per negociar, 15 s per a capçaleres del client. Reutilitzar connexions uns 30 s en repòs i limitar-les per origen. |
| [Nginx, client](https://nginx.org/en/docs/http/ngx_http_core_module.html#client_body_timeout) | `client_body_timeout` i `send_timeout` controlen intervals de lectura o escriptura. | Assajar 120 s entre operacions. `client_max_body_size` per ruta, per sobre del fragment permès amb marge justificat, molt menor per al control. |
| [Nginx, origen](https://nginx.org/en/docs/http/ngx_http_proxy_module.html#proxy_request_buffering) | `proxy_read_timeout` i `proxy_send_timeout` mesuren intervals. En la configuració documentada són 60 s per defecte. | `proxy_connect_timeout` de 5 s, enviament 120 s i lectura 180 s com a prova. Desactivar `proxy_request_buffering` i `proxy_buffering` a dades, fixar HTTP/1.1 al següent tram i validar que no hi ha fitxers intermedis. Sense reintent transparent de mutacions. |
| [Cloudflare](https://developers.cloudflare.com/fundamentals/reference/connection-limits/) | Límits de lectura i escriptura a l’origen de 125 s i 30 s a la documentació consultada. | Fer servir DNS sense proxy per a dades al pilot. [Comparativa i alternatives](deployment.md). |
| [Node.js](https://nodejs.org/api/http.html#serverrequesttimeout) i Next.js | `requestTimeout` per defecte de 300.000 ms per rebre tota la petició a la versió consultada. Distingir `headersTimeout`, `keepAliveTimeout` i límit efectiu de l’allotjament. | Només control. Objectiu de 10 s per a consultes ordinàries i 30 s per a ordres abans de retornar un ID de tasca. SSE separat amb reconnexió i autenticació. |
| [tusd](https://github.com/tus/tusd/blob/v2.10.4/pkg/handler/config.go#L189-L199) | Valors inicials del gestor de 60 s de xarxa, 20 s per adquirir bloqueig i 10 s per tancar una operació interrompuda. | Provar 90 s, 5 s i 15 s respectivament. Ordenar els terminis perquè el motor pugui respondre abans que el proxy. |
| NAS | No s’ha acreditat un temps total de sessió uniforme. L’error 1801 de la guia és una espera de dades al receptor. | Connectar en 5 s, mesurar capçaleres de lectura fins a 60 s, manca de progrés fins a 90 s i resposta després d’enviar l’últim byte fins a 120 s. El termini de resposta no comença al primer byte de pujada. Reconciliar resultats dubtosos. |
| PostgreSQL | Esperar una connexió, un bloqueig i una consulta són costos diferents. | Provar 2 s d’espera de connexió, 1 s de bloqueig i 5 s de consulta interactiva. Processos de manteniment amb perfil separat. No retenir transaccions durant transferències. |
| Tasques i drets | La reserva d’execució, el temps màxim de la feina i la vigència del permís són independents. | [Sessions](session-management.md) i [cues](queues-and-concurrency.md). Estimar el termini total per mida, cabal inferior mesurat i temps de verificació. Si es depassa, pausar i diagnosticar. |

En un PATCH lent que encara avança, mesurar també si algun intermediari exigeix una resposta abans que el motor acabi de rebre o sincronitzar. Si n’hi ha, reduir el fragment o canviar la ruta. En un client que envia uns pocs bytes periòdicament, mesurar el cabal útil per finestres i cedir la plaça quan perjudiqui la resta, sense perdre la posició confirmada.
