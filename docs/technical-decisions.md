# Decisions d’arquitectura

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

Registre inicial del 20 de desembre de 2026. Els requisits provenen de l’encàrrec. Les propostes s’han de validar al laboratori. Una decisió condicionada exigeix evidència abans d’habilitar la funció. En resoldre una decisió cal afegir data, responsable, versions i resultats de les [proves](proof-of-concepts.md). Si una decisió canvia, conservar-la i enllaçar la que la substitueix.

## ADR-01. Producte propi amb motor existent

**Estat.** Proposta.

**Context i decisió.** SynoTransfer comparteix originals que no li pertanyen i rep fitxers en carpetes corporatives. Fer interfície, autorització i integració pròpies i reutilitzar el protocol tus, tusd i Uppy. És l’opció D de l’[anàlisi de codi i costos](open-source-analysis.md).

**Alternatives.** Un fork de Pingvin Share X estalvia vistes i correus però obliga a canviar propietat, esborraments, sessions, muntatge dels fitxers i separació pública. A la via B, SynoTransfer ha d’implementar el protocol amb biblioteques de baix nivell. La C afegeix també client i compatibilitat des de zero.

**Conseqüència i revisió.** Es manté un adaptador propi que s’ha de validar a cada actualització. Tornar a B si P14, P23 o P25 descarten la durabilitat o la possibilitat d’intervenir abans de confirmar.

## ADR-02. Accés als fitxers permanents

**Estat.** L’accés per API és obligatori i el proveïdor depèn dels resultats de laboratori.

**Context i decisió.** Els originals i les recepcions definitives són del NAS. Només connectors amb API autoritzada. Començar amb File Station en arrels ordinàries. Per a les carpetes d’equip contrastar l’API de peticions de Drive 4 amb el lliurament autenticat abans de triar proveïdor.

**Alternatives.** Es descarten muntatges de carpetes corporatives, accés a bases internes, ús d’interfícies privades no documentades i còpia preventiva d’originals. Tampoc es canvia d’API per eludir una denegació.

**Conseqüència i revisió.** Limitar arrels i funcions a les versions verificades. Si P03, P09, P13 o P20 fallen, queda inhabilitada la funció corresponent. [Inventari de capacitats](synology-api.md).

## ADR-03. Identitat i autenticació reforçada

**Estat.** L’MFA és obligatori i l’arquitectura híbrida depèn de les proves d’identitat.

**Context i decisió.** OIDC de Synology per identificar el personal si és compatible, amb prova fiable del factor addicional o WebAuthn de SynoTransfer. Identitat interna vinculada i sessió de fitxers separada. Primer assaig amb Better Auth i comprovació central després de l’entrada.

**Alternatives.** El SID personal com a únic mecanisme no dona permanència. L’autenticació pròpia amb segon factor és l’alternativa si falla l’SSO, però no concedeix els permisos de DSM. No tractar un grup de l’ID token com una ACL contínua.

**Conseqüència i revisió.** Cal gestionar l’alta, la baixa i la reutilització del nom. P01–P02 han de demostrar el factor en tots els camins, inclosa la recuperació. [Comparativa i flux](authentication.md).

## ADR-04. Accés després de tancar sessió

**Estat.** Condicionada per tipus de mandat.

**Context i decisió.** Titular, operació, destinació i dret vigent es comproven separadament de la sessió tècnica. Prioritzar delegació documentada o arrel amb drets controlats i font autoritativa actual. Per a la bústia institucional, mandat corporatiu explícit i compte propi.

**Alternatives.** Desar la contrasenya personal, allargar indefinidament un SID o usar un administrador global acumula drets excessius. Replicar l’herència de totes les ACL a PostgreSQL introduiria una segona autoritat difícil de mantenir actualitzada.

**Conseqüència i revisió.** P03–P07 i P20 poden excloure peticions específiques i originals. En aquest cas, només temporals i una bústia independent si se’n demostra la viabilitat. [Regles de decisió](permissions.md).

## ADR-05. Frontera pública i autorització

**Estat.** Proposta.

**Context i decisió.** Pàgina estàtica pública, panell privat en un altre origen, motor de dades i control amb contractes i identitats independents. Connectors diferenciats de lectura i recepció. Només el control decideix autorització de negoci i el connector en verifica l’abast al NAS.

**Alternatives.** Un únic procés amb dues rutes o dos noms DNS comparteix privilegis després d’una intrusió. Un servei independent per entitat afegeix xarxa sense crear noves fronteres de confiança.

**Conseqüència i revisió.** Hi ha més processos i un salt de dades addicional. Mesurar B03 i P21. Una simplificació només és acceptable si conserva permisos, cancel·lació i aïllament. [Diagrama i contractes](architecture.md).

## ADR-06. Enllaços i sessions de dades

**Estat.** Proposta.

**Context i decisió.** Enllaços propis, secret opac d’alta entropia amb resum al servidor i bescanvi sense transmetre’l com a paràmetre. Concessions per operació, permís curt d’inici i revalidació al llarg del flux. Comptabilitzar usos lògics fins i tot si hi ha reintents.

**Alternatives.** Un enllaç natiu intermedi crea un segon permís fora del control de SynoTransfer. Un enllaç signat de llarga vida sense consulta en línia no ofereix la revocació requerida. Una única sessió llarga exposa el panell.

**Conseqüència i revisió.** Perdre l’autoritat pot pausar una còpia legítima. Provar P06–P07, P16 i P24, també sense avís d’invalidació. [Política de sessions](session-management.md).

## ADR-07. Transport de dades i represa

**Estat.** Proposta condicionada a la persistència.

**Context i decisió.** Go amb tusd com a biblioteca i registre de fragments al volum propi. Escriptor únic per fitxer, confirmació després de sincronitzar, comprovació per fragment i SHA-256 global. Transport per Nginx sense retenir cossos sencers.

**Alternatives.** Un formulari únic fins a DSM exposa el remitent a repetir hores d’internet. El magatzem per defecte de tusd no demostra la durabilitat exigida. Passar pels gestors de Next.js complicaria el control de cossos i terminis. Node o Rust poden moure fluxos, però caldria justificar un altre motor.

**Conseqüència i revisió.** Sincronització i verificació tenen un cost. Si B04–B05 el fan inviable, modificar la mida dels fragments, el disc o l’adaptador sense anticipar confirmacions. [Protocol](transfer-engine.md).

## ADR-08. Publicació de recepcions

**Estat.** Subcarpeta per aportació en el pilot proposat. La publicació automàtica continua condicionada a la verificació del destí i dels drets.

**Context i decisió.** Temporal verificat per fitxer, preparació restringida a Synology, comprovació i publicació exclusiva al destí immutable. Una ordre per element i un rebut durable abans de retirar el temporal. Cada aportació es vincula a una subcarpeta nova i exclusiva sota el destí fixat. Els reintents reutilitzen aquesta vinculació després de comprovar-la.

En una [prova local](local-api-lab.md) amb dos enviaments de 4 KiB simultanis al mateix camí, el servei va indicar èxit dues vegades i només va quedar un fitxer. No s’ha acreditat quin contingut va persistir. Amb carpetes diferents s’han recuperat els dos fitxers amb els seus resums, també en una sessió posterior.

**Alternatives.** Escriure directament amb el nom definitiu pot exposar parcials. Consultar si el nom existeix i després sobreescriure introdueix una cursa. Conservar tot el lot fins a l’última pujada pot doblar l’ocupació total. La [petició de Drive](synology-api.md) podria reduir els permisos del connector, però cal descartar accessos alternatius i demostrar els límits de l’API. El portal natiu no admet el fitxer de 500 GB.

**Conseqüència i revisió.** El procés pot necessitar relectura completa i més d’una vegada la mida del fitxer en disc. P12, P13, P19, P20 i P23 són determinants. Bloquejar el lliurament automàtic quan no es pugui garantir la subcarpeta exclusiva. Només reconsiderar l’escriptura directa sota l’arrel si el proveïdor acredita creació exclusiva davant de tots els escriptors. [Flux de recepció](product-flows.md).

## ADR-09. Versions, descàrregues i ZIP

**Estat.** Proposta per perfil de fitxer.

**Context i decisió.** Manifest estàtic per a originals, autorització abans d’obrir, rangs només amb versió demostrable. ZIP64 en directe per agrupar contingut, inicialment sense compressió addicional per a audiovisuals. ZIP preparat i recuperable només per a temporals propis, amb espai reservat. Cap còpia d’originals.

**Alternatives.** Carpetes dinàmiques poden exposar altes futures. Guardar una còpia per cada selecció duplicaria originals. Un ZIP reconstruït durant la baixada no garanteix la mateixa representació per rang.

**Conseqüència i revisió.** Un canvi pot obligar a autoritzar de nou el lot. Comunicar si un ZIP s’ha de tornar a iniciar. Resoldre amb P09–P11, P18, P20 i B08. [Semàntica HTTP](streaming.md).

## ADR-10. Persistència i cues

**Estat.** Proposta.

**Context i decisió.** PostgreSQL i Prisma per a dades i transaccions curtes. pg-boss i treballador per a verificació, recepció, manteniment i notificacions. Ordres amb claus d’idempotència, transmissió de contingut fora de la cua.

**Alternatives.** La memòria del web perd feines en reiniciar. Una cua SQL pròpia exigeix construir-ne la supervisió. Redis i BullMQ comporten una altra persistència i un problema de coordinació amb la base.

**Conseqüència i revisió.** Mesurar connexions, bloquejos, creixement i efectes duplicats. Separar la cua només si B06, B07 o P25 ho justifiquen. [Cues i reserves](queues-and-concurrency.md) i [model de dades](data-model.md).

## ADR-11. Progrés i estadístiques

**Estat.** Proposta.

**Context i decisió.** Cua i progrés immediat al navegador, SSE amb canvis agregats per al servidor i consulta periòdica de reserva. Comptar intervals servits, bytes emesos, estat de recepció i resultat de cada intent.

**Alternatives.** WebSocket no és necessari per a esdeveniments d’un sol sentit. Una consulta per fitxer o escriptura de base per fragment faria créixer la càrrega segons la mida del lot. El navegador no certifica que el destinatari hagi desat l’arxiu.

**Conseqüència i revisió.** Les mostres poden tenir retard. El punt de represa sempre prové de l’estat durable. Comparar cost i usabilitat a P15–P16 i B07. [Gestor de transferències](product-flows.md).

## ADR-12. Protecció de dades

**Estat.** Requisit de transport segur i proposta de custòdia.

**Context i decisió.** Xifratge natiu dels suports quan sigui possible, còpies externes protegides, xifratge autenticat dels camps sensibles, resums dels secrets d’alta entropia i Argon2id per a contrasenyes verificades localment.

**Alternatives.** Una clau desada en clar al costat de les dades no aïlla la pèrdua de la base. El xifratge d’extrem a extrem general impediria la comprovació central del contingut i el treball ordinari amb documents rebuts.

**Conseqüència i revisió.** Verificar recuperació anterior a la rotació i rendiment real a P22 i B05. Estudiar [mode confidencial](encryption.md) només amb un cas d’ús que accepti les seves limitacions.

## ADR-13. Allotjament i accés exterior

**Estat.** Condicionada al maquinari i a la xarxa.

**Context i decisió.** Container Manager i Compose al NAS com a primera opció. Entrada de dades directa amb Nginx, Cloudflare només DNS en el perfil inicial i accés privat per VPN. Durant la investigació no s’exposa cap servei.

**Alternatives.** Un proxy extern ofereix filtratge però imposa límits i implica un tercer en el tractament dels bytes. La CDN ordinària de Cloudflare requereix comprovar la cobertura contractual per a la distribució massiva. Coolify permet separar l’amfitrió amb costos de transport i custòdia. El proxy de DSM és candidat només si permet demostrar l’aïllament i el flux.

**Conseqüència i revisió.** IP visible, capacitat física compartida i avaria única. Canviar de topologia si P21, P22 o B01–B12 no acrediten seguretat, recuperació i marge per al treball corporatiu. [Comparativa de desplegaments](deployment.md).

## ADR-14. Abast de la primera versió

**Estat.** Proposta de producte.

**Context i decisió.** Prioritzar temporals i peticions, especialment la carpeta escollida pel personal. Incloure la marca general i els canvis per enviament i per sol·licitud des de la primera versió. Activar cada modalitat amb el seu perfil provat. La compartició d’originals s’incorpora després si l’autorització i la identitat de fitxer ho permeten.

**Alternatives.** Obrir totes les opcions alhora obliga a assumir que l’API resol els permisos desatesos. Esperar que cada funció futura sigui viable retardaria l’ús de les modalitats independents.

**Conseqüència i revisió.** L’abast reduït requereix nom i límits explícits. La validació de seguretat i restauració és comuna. Revisar a ST10 i ST25 del [pla de treball](backlog.md).

## ADR-15. SynoTransfer com a projecte de codi obert

**Estat.** Decisió de projecte. La llicència concreta i l’allotjament de Git estan pendents.

**Context i decisió.** SynoTransfer es dissenya des del primer canvi per a un repositori Git públic. Les instruccions, les dades fictícies i les proves locals han de servir a tercers sense exposar la infraestructura de cap instal·lació. Es mantenen privats els secrets, els resultats de xarxa, els registres i les marques de clients.

**Alternatives.** Publicar una còpia del projecte intern més endavant obligaria a revisar l’historial, els recursos gràfics i les dependències quan ja fossin difícils de separar. Mantenir una branca amb dades reals tampoc aïlla els objectes Git compartits.

**Conseqüència i revisió.** Abans de publicar, aprovar una llicència oberta, comprovar els drets sobre els materials i habilitar un canal privat d’incidències. Seguir la [guia de contribució](../CONTRIBUTING.md) i revisar cada canvi amb els mateixos criteris. Publicar el repositori no exposa la instal·lació a internet.

## ADR-16. Marca general i personalització individual

**Estat.** Dos nivells obligatoris al primer pilot. El mecanisme de revisions és una proposta.

**Context i decisió.** El panell, les pàgines públiques i els correus comparteixen una marca general. Cada enviament o sol·licitud pot substituir els camps autoritzats. Publicar-ne una revisió immutable permet reproduir una vista o un avís sense duplicar fitxers. La retirada d’un recurs i els controls d’accés prevalen sobre la revisió guardada.

**Alternatives.** Un tema únic no permet adaptar una entrega a un client. Duplicar tots els ajustos per element complica els canvis generals. Aplicar cada canvi a tots els enllaços antics alteraria comunicacions en curs. El codi d’estil lliure introdueix riscos de suplantació i accessibilitat.

**Conseqüència i revisió.** El [model de dades](data-model.md), els permisos i la vista prèvia s’incorporen abans del primer lliurament. Validar [M01–M06](branding.md) a F9. La biblioteca de perfils reutilitzables es pot afegir a F7 sense canviar els enllaços ja publicats.
