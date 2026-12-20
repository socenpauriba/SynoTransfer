# Estudi de viabilitat de SynoTransfer

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

**Dictamen del 20 de desembre de 2026.** Aconsello passar a una validació tècnica en un entorn aïllat. L’opció amb menys incertesa és l’enviament de temporals amb represa. Rebre materials directament a una carpeta de projecte és viable com a disseny, però encara s’han de demostrar el dret d’escriptura fora de sessió i la publicació sense substituir fitxers. La compartició persistent d’originals presenta el risc més alt.

## Decisions de producte

SynoTransfer es desenvoluparà com a projecte independent de codi obert en un [repositori Git públic](../CONTRIBUTING.md). Des del primer pilot es podrà definir una [marca general i personalitzar cada enviament o sol·licitud](branding.md). Les decisions ADR-15 i ADR-16 en fixen l’abast. La plataforma no pressuposa un domini, un compte ni una identitat gràfica concrets.

## Conclusions per a la decisió

1. Escolliria l’opció D, amb interfície i integració de SynoTransfer i motor existent. El [recorregut del codi de Pingvin Share X](open-source-analysis.md) mostra que, malgrat la proximitat de la interfície, mantenir-ne un fork obligaria a canviar la propietat dels fitxers, la finalització, la política d’esborrament i l’autenticació. La diferència d’esforç estimada és incerta. La raó principal és reduir el risc d’aplicar una operació de temporal a un original.
2. Provar l’entrada amb OpenID Connect (OIDC) de Synology i autenticació multifactor (MFA) verificable. SynoTransfer conservaria una identitat interna i les regles pròpies del servei. L’usuari conserva els drets de DSM quan opera amb la seva sessió personal. No s’ha acreditat una traducció automàtica de l’SSO a una sessió delegada de File Station. Un compte tècnic restringit tampoc prova que el titular encara tingui permís. [Comparativa d’autenticació](authentication.md).
3. Fer servir Go amb tusd i un registre de fragments sincronitzat al disc. Uppy gestionaria la cua del navegador. Els fitxers circularien sense passar per Next.js ni PostgreSQL. Rebre i verificar cada fitxer abans de lliurar-lo per l’API del NAS. Una interrupció del segon tram pot requerir repetir la còpia local. El fitxer íntegre de SynoTransfer es conserva fins a la comprovació final. [Motor](transfer-engine.md).
4. Fer el primer assaig amb Docker Compose al NAS, Nginx dedicat, panell per xarxa privada, PostgreSQL independent i pg-boss. El mateix amfitrió redueix els trajectes de xarxa, però comparteix la fallada física. [Coolify és l’alternativa](deployment.md) si fallen la segregació o els pressupostos de recursos.
5. Preveure 14–24 jornades de validació pendents abans d’autoritzar la construcció. L’[estimació de l’MVP](development-plan.md) de 101–175 jornades de persona ja les inclou. L’abast de les deu fases puja a 125–219 si es confirmen les hipòtesis. No hi ha una data de lliurament fiable sense conèixer el NAS, el personal disponible i els assaigs llargs.

## Viabilitat per modalitat

| Modalitat | Judici tècnic | Condicions mínimes d’obertura | Si fallen |
|---|---|---|---|
| Temporal des de l’ordinador | Favorable per disseny. La durabilitat completa encara depèn de l’adaptador i del volum. | Represa i integritat P14, P23 i P25, límits i sessions P15–P17 i P24, eliminació segura i descàrrega provada. | Reduir el perfil de capacitat si el problema és físic. Si es perden bytes confirmats, no obrir. |
| Bústia genèrica | Condicionada, amb menys dependència de la identitat personal. | Mandat institucional sobre una carpeta fixa, escriptura de creació, verificació limitada, conflictes i exclusió demostrats. | Conservar exclusivament els temporals de sortida. |
| Petició a una carpeta específica | Prioritat funcional i principal prova d’integració. | Selecció privada, dret personal vigent quan arriba l’aportació, destinació immutable, control de noms, publicació i rebut P03–P07, P13 i P19–P21. | No redirigir una aportació. Oferir només una nova petició institucional si està habilitada. |
| Original del NAS sense còpia | Condicionada a l’autoritat i a la identitat del contingut. | Provar que es conserva el dret abans i durant l’obertura, que la versió no se substitueix, que no hi ha còpia intermèdia i que es pot revocar. | Restringir a àrees on es demostrin les garanties o retirar l’opció. La manca exclusiva de rangs es pot tractar per separat. |
| Carpeta dinàmica | Ajornada. Pot incloure fitxers encara desconeguts pels responsables. | Dret sobre altes futures, política de canvis i enumeració segura a cada consulta. | Llista tancada d’originals admesos. |

Les comprovacions comunes de MFA, aïllament, revocació, recuperació i seguretat s’apliquen a totes les modalitats. Una resposta correcta d’una API no acredita per si sola la seguretat del flux complet.

## Matriu d’evidències

S’han consultat documentació del fabricant, estàndards i codi font públic. Les revisions de GitHub i les versions amb etiqueta s’identifiquen a l’[anàlisi dels projectes](open-source-analysis.md). No s’ha iniciat sessió al portal tècnic restringit, ni s’ha utilitzat el NAS per obtenir resultats.

| Estat | Capacitat o afirmació | Evidència i límit | Decisió |
|---|---|---|---|
| Observada en una instal·lació | La [prova local](local-api-lab.md) ha permès consultar el catàleg, obrir i tancar una sessió i llegir metadades amb un compte temporal. | Els permisos observats corresponen al propi compte i a la seva carpeta personal. L’evidència de xarxa és privada. | Provar arrels representatives, drets del titular i revocació. |
| Observada en una instal·lació | Les pujades v2 i v3 han conservat els bytes de la mostra quan s’ha repetit el nom en seqüència. S’ha pogut reconstruir el contingut per intervals en una altra sessió. | [Assaigs de File Station](synology-api.md) amb 4 KiB, sense competència entre escriptors ni canvis de versió reals. | Verificar concurrència, límits i durabilitat abans d’acceptar dades d’ús real. |
| Observada en una instal·lació | Dues aportacions simultànies amb el mateix camí han donat dos èxits però una única entrada. Amb carpetes separades han persistit ambdós continguts. | [Assaig de recepció](local-api-lab.md) amb un sol compte i fitxers petits. | Exigir una subcarpeta per aportació al pilot. Comprovar-ne també l’exclusivitat i la recuperació. |
| Documentada | Descoberta de mètodes, entrada, sortida i OTP en els perfils admesos. | [Guia de DSM](https://kb.synology.com/en-global/DG/DSM_Login_Web_API_Guide/3). Les versions instal·lades són desconegudes. | Negociar el perfil i provar P01–P02. |
| Documentada | Llistat, cerca, miniatures, metadades i consulta d’escriptura de la sessió actual. | [Guia de File Station](https://global.download.synology.com/download/Document/Software/DeveloperGuide/Package/FileStation/All/enu/Synology_File_Station_API_Guide.pdf#page=24) i [CheckPermission](https://global.download.synology.com/download/Document/Software/DeveloperGuide/Package/FileStation/All/enu/Synology_File_Station_API_Guide.pdf#page=66). | Provar herència i visibilitat per persona. |
| Documentada | Pujada multipart, baixada binària, arxiu conjunt i enllaços natius. | [Upload](https://global.download.synology.com/download/Document/Software/DeveloperGuide/Package/FileStation/All/enu/Synology_File_Station_API_Guide.pdf#page=68), [Download](https://global.download.synology.com/download/Document/Software/DeveloperGuide/Package/FileStation/All/enu/Synology_File_Station_API_Guide.pdf#page=72) i [Sharing](https://global.download.synology.com/download/Document/Software/DeveloperGuide/Package/FileStation/All/enu/Synology_File_Station_API_Guide.pdf#page=74). | No inferir represa, límits, atomicitat ni ZIP64. |
| Documentada | L’API de Drive Server incorpora peticions de fitxers des de la versió 4.0.0-27877. | [Notes de versió](https://www.synology.com/en-global/releaseNote/SynologyDrive) i [catàleg](https://www.synology.com/en-global/dsm/feature/productivityapi). El [portal de peticions](https://kb.synology.com/index.php/es-es/DSM/help/SynologyDrive/drive_file_management) limita cada fitxer o carpeta a 250 GB. No està provat si el límit també s’aplica a l’API. | P12–P13 comparen petició nativa i lliurament autenticat. D2, de 500 GB, no és compatible amb el portal natiu. |
| Documentada | SSO de Synology amb OIDC. | [SSO Server](https://kb.synology.com/es-es/DSM/help/SSOServer/sso_server_service). No hi consta una garantia de delegació de File Station en el flux revisat. | Separar identitat i permís de fitxers. |
| Documentada | Represa HTTP per posició en tus i semàntica de rangs HTTP. | [tus](https://tus.io/protocols/resumable-upload) i [RFC 9110](https://www.rfc-editor.org/rfc/rfc9110.html#section-14). | Són protocols. P11 i P14 validen el desplegament real. |
| Verificada al codi | Pingvin Share X fracciona pujades, admet peticions inverses i prepara ZIP en disc local. | [Control de pujada](https://github.com/smp46/pingvin-share-x/blob/0a53c2c82be5ddeb2c0fd50ec73804e686db09cb/frontend/src/pages/upload/index.tsx#L40-L185) i [anàlisi de propietat](open-source-analysis.md). | Aprofitar els casos d’ús. Excloure el seu cicle d’esborrament per a originals. |
| Verificada al codi | El magatzem de tusd llegit calcula posició per mida i no fa una sincronització explícita a `WriteChunk`. | [Implementació local](https://github.com/tus/tusd/blob/cced88dac154c159094f80e8b6dc4847f7702dfd/pkg/filestore/filestore.go#L301-L317). | Cal adaptar i provar el punt de confirmació. |
| Verificada al codi | El client tus pot iniciar un recurs nou després d’alguns errors en recuperar-lo. | [Client 4.3.1](https://github.com/tus/tus-js-client/blob/v4.3.1/lib/upload.js#L655-L701). | Impedir duplicats al servidor. |
| Plausible | Recepció segura per fitxer amb temporal propi, verificació i pas al NAS. | Les operacions bàsiques són documentades, la garantia conjunta encara no. | P12–P14, P19 i P23. |
| Plausible | Panell privat, control intern i motor separat al mateix NAS. | [Container Manager](https://kb.synology.com/en-global/DSM/help/ContainerManager/docker_project) admet projectes. Falten recursos i proves d’aïllament efectiu. | B01–B12 i P21. |
| Hipòtesi | Drive pot resoldre identificador, versió, permisos i canvis de nom. | El [catàleg oficial](https://www.synology.com/en-global/dsm/feature/productivityapi) acredita l’API. Els detalls provenen d’una [còpia de tercers](https://github.com/mikespub/synology/blob/4f8f925a4f7a50d242d3211a46b1cfa8e1465230/tools/openapi/Synology_Drive.json#L7184-L7450). | Accedir al contracte oficial en laboratori i resoldre P03, P09 i P20. |
| Hipòtesi | El NAS comença a servir mentre llegeix, respecta rangs i sosté centenars de GB sense acumular-los. | El retorn binari i els clients en flux no ho demostren. | P10–P12 i B03–B04. |
| Hipòtesi | Hi ha una autoritat revocable per consultar permisos personals sense sessió activa. | [Permisos i alternatives](permissions.md). Un compte tècnic no cobreix aquesta prova. | P03, P06 i P07 abans de publicar originals o destins personals. |
| No compatible amb el contracte revisat | Consultar la lectura de qualsevol usuari amb `CheckPermission.write` o reprendre un `Upload` de File Station amb un desplaçament tus. | No són operacions dels mètodes publicats analitzats. No es conclou que no puguin existir en una API futura. | Comprovar drets amb autoritat adequada i reprendre al volum propi. |
| No compatible amb les garanties demanades | Canviar a un altre fitxer pel nom, garantir feina web després de tancar l’ordinador o certificar que el destinatari ha desat un GET. | [Recuperació i límits dels navegadors](recovery-and-resumability.md). | Preservar versió, explicar la reselecció i informar només del que observa el servidor. |
| Decisió pendent | NAS o servidor separat, mida i simultaneïtat, períodes de custòdia, política d’anàlisi i temps de revocació externa. | Requereixen dades del lloc i aprovació del risc. | Tancar a ST10 i revalidar a ST25. |

## Dades que falten i supòsits de treball

| Dada a obtenir sense compartir secrets | Supòsit provisional | Efecte en la decisió |
|---|---|---|
| Model, arquitectura, nuclis, RAM instal·lada i lliure en hora punta, càrrega habitual i possibilitat d’ampliació. | Un sol amfitrió amb capacitat per provar un flux. | Si falla fins i tot a un flux, valorar amfitrió privat addicional abans de descartar el producte. |
| Versions completes de DSM, File Station, Drive, SSO, Docker i Compose, mètodes i drets efectivament exposats. | Només operacions documentades a verificar. | Fixar matriu real i incompatibilitats. Sense contracte vigent de Drive, excloure’n les operacions. Confirmar l’activació de les peticions i la política d’accés extern. |
| Tipus de comptes, directori, grups, MFA, baixa, permisos heretats, excepcions i fonts de canvi. | No es dona per feta cap delegació ni sincronització d’ACL. | Delimita si es podran publicar originals i carpetes personals. |
| Arrels permeses, volums, ACL, enllaços simbòlics, Drive, muntatges, política de noms i si es pot crear una zona de preparació privada. | Bústia de laboratori i subcarpeta exclusiva d’aportació. | Determina si hi ha publicació segura i quin compte pot verificar el rebut. |
| RAID, sistema de fitxers, xifratge, claus, espai, IOPS, versions, paperera, instantànies, SAI i còpies recuperables. | Temporals i recepció poden competir pel mateix disc. | Calcular el pic físic i decidir quina pèrdua es pot assumir davant una fallada completa. |
| LAN, WAN real en ambdós sentits, RTT, DNS, IPv6, CGNAT, IP, VPN, tallafoc, proxy, certificat i pla de Cloudflare si n’hi ha. | Trànsit de laboratori privat i futura entrada directa condicionada. | Escollir topologia i límits de petició, capacitat i protecció de la línia. |
| Volums, tipus de fitxers, nombre de clients simultanis, navegadors i durada màxima útil. | Assajar 100 GB, 500 GB, 200 × 5 GB i 10.000 petits. | Derivar el cabal mínim acceptable i els límits publicables. |
| Classificació, dades personals, correu, retenció, antivirus, custòdia de claus, disponibilitat, cost d’aturada i suport. | Valors provisionals indicats a cada document. | Aprovar polítiques, resposta a incidents, còpies i condicions d’accés públic. |

## Riscos prioritzats

Probabilitat qualitativa **estimada**, sense historial del servei. "Desconeguda" vol dir que falta una dada decisiva. L’impacte crític exigeix resoldre el risc o excloure la funció.

| Risc | Probabilitat / impacte | Mesura i risc residual | Responsable |
|---|---|---|---|
| Autorització personal obsoleta | Desconeguda / crític | Bloqueig quan falta prova actual. Resta el retard de detecció extern, que cal acotar. | Identitat i NAS |
| Substitució d’original o carpeta entre comprovació i ús | Desconeguda / crític | Versions i arrels controlades amb garantia d’obertura. Excloure arbres mutables si no hi ha protecció. | Integració |
| Escriptura duplicada o sobreescriptura | Mitjana / crític | Creació exclusiva, intenció i rebut. Una resposta perduda pot requerir revisió humana. | Integració |
| Intrusió a l’entrada pública | Desconeguda / crític | Contractes separats, credencials restringides i barreres de xarxa. El motor encara pot afectar els temporals que té muntats. | Seguretat |
| Espai insuficient o degradació de Drive | Alta amb càrregues grans sense reserves / alt | Pressupost per grup físic, finestra de lliurament i admissió. Altres aplicacions poden consumir marge. | Operacions |
| Pèrdua de NAS o de claus | Desconeguda / crític | Còpies externes i simulacre. Sense rèplica, els temporals es poden perdre. | Operacions |
| Interrupció de navegador, xarxa o sessió | Alta en operacions de dies / alt | Posició durable i revalidació. Pot caldre reseleccionar, repetir el tram intern o reiniciar un ZIP. | Motor i producte |
| Fitxer maliciós o més gran que el límit d’anàlisi | Mitjana / alt | [ClamAV 1.5.1 no cobreix els fitxers de 5 a 500 GB](security.md). Fixar política per classe i quarantena. Si l’anàlisi completa és obligatòria, acreditar una altra solució o excloure aquesta mida. | Seguretat |
| Canvi de DSM, API o dependència | Mitjana / alt | Perfils versionats, proves de contracte i reversió de l’aplicació. No sempre es podrà revertir un paquet del NAS. | Manteniment |
| Cost de mantenir una bifurcació o llicència inadequada | Mitjana / mitjà a alt | Prioritzar biblioteques actualitzables i inventari d’avisos. Revisar la integració concreta abans de distribuir. | Equip tècnic |

## Decisions que requereixen aprovació

1. Acordar si un pilot limitat a temporals o a una bústia fixa és útil quan l’API no permet garantir la carpeta específica.
2. Identificar qui aprova cada arrel, quina font confirma el dret actual i quant de retard extern es tolera. Si la resposta és desconeguda, suspendre.
3. Fixar termini màxim per tipus de lot, concurrència prevista, protecció de l’entrada pública, retenció, anàlisi, rèplica de temporals, recuperació i suport. El [pla de càrrega](benchmarking.md) transforma aquests objectius en criteris de pas.
4. Delimitar les proves pendents de la fase 0 per entorn i tipus d’operació. Revisar els [16 ADR](technical-decisions.md) amb evidències del laboratori abans de comprometre l’MVP.
5. Escollir la llicència de codi obert, el titular del repositori públic i el canal privat per a avisos de seguretat.
