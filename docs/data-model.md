# Model de dades preliminar

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

PostgreSQL propi per a identitat, decisions, inventari i feines. Els fitxers només viuen a l’espai de SynoTransfer o a Synology. Una referència al NAS no es pot convertir en una ordre d’eliminació. La clau de cada ordre de neteja exigeix un objecte temporal i una generació.

## Relacions principals

### Titulars i recursos

```mermaid
erDiagram
    ACCOUNT ||--o{ IDENTITY : vincula
    ACCOUNT ||--o{ PRIVATE_SESSION : inicia
    ACCOUNT ||--o{ TRANSFER : gestiona
    NAS_CONNECTION ||--o{ ROOT : delimita
    ROOT ||--o{ NAS_REFERENCE : agrupa
    ROOT ||--o{ DESTINATION : admet
    ACCOUNT o|--o{ ROLE_BINDING : rep
```

### Contingut, compartició i peticions

```mermaid
erDiagram
    TRANSFER ||--o{ MANIFEST : versiona
    MANIFEST ||--o{ ITEM : inclou
    TEMP_OBJECT o|--o{ ITEM : alimenta
    NAS_REFERENCE o|--o{ ITEM : identifica
    MANIFEST ||--o{ SHARE : publica
    DESTINATION ||--o{ FILE_REQUEST : rep
    FILE_REQUEST ||--o{ SUBMISSION : agrupa
    SUBMISSION ||--o| SUBMISSION_DIRECTORY : reserva
    DESTINATION ||--o{ SUBMISSION_DIRECTORY : delimita
    TRANSFER ||--o| SUBMISSION : materialitza
    SHARE o|--o{ PUBLIC_LINK : ofereix
    FILE_REQUEST o|--o{ PUBLIC_LINK : obre
```

### Identitat visual

```mermaid
erDiagram
    BRAND_REVISION ||--o{ BRAND_PUBLICATION : origina
    SHARE o|--o{ BRAND_PUBLICATION : presenta
    FILE_REQUEST o|--o{ BRAND_PUBLICATION : presenta
    BRAND_PUBLICATION ||--o{ BRAND_RESOURCE : utilitza
    BRAND_ASSET ||--o{ BRAND_RESOURCE : aporta
    BRAND_PUBLICATION o|--o{ NOTIFICATION : identifica
```

Cada publicació pertany a un sol enviament (`share`) o a una sola sol·licitud (`file_request`). Es vincula a l’element que es publica, perquè un mateix manifest pot alimentar dos enviaments amb marques diferents.

### Autoritzacions, transferències i feines

```mermaid
erDiagram
    PUBLIC_LINK ||--o{ PUBLIC_SESSION : limita
    PUBLIC_LINK o|--o{ TRANSFER_GRANT : origina
    TRANSFER_GRANT ||--o{ GRANT_ITEM : permet
    ITEM ||--o{ GRANT_ITEM : restringeix
    ITEM ||--o{ UPLOAD_SESSION : carrega
    ITEM ||--o{ DELIVERY : lliura
    TRANSFER_GRANT ||--o{ DOWNLOAD : autoritza
    DOWNLOAD ||--o{ DOWNLOAD_PART : serveix
    ITEM ||--o{ DOWNLOAD_PART : representa
    TRANSFER ||--o{ OPERATION : requereix
    OPERATION ||--o{ JOB_ATTEMPT : intenta
```

Els diagrames comparteixen les entitats amb el mateix nom i ometen relacions auxiliars. `ITEM` té exactament un origen, temporal o referència de NAS. `PUBLIC_LINK` apunta a una compartició o una petició, mai a totes dues. Una petició rep moltes aportacions. Cada aportació té el seu lot i el seu propi control de represa. L’empleat responsable del lot no representa la identitat del remitent extern.

### Convencions

- Clau primària interna opaca i estable, dates `timestamptz`, comptadors i posicions `bigint` no negatius. A l’API transmetre mides com a cadenes decimals. Cap identificador funciona com a secret. Les taules modificables tenen revisió creixent i data del darrer canvi.
- `FK` indica clau forana. Per defecte impedir l’eliminació si hi ha dependències. Esborrament en cascada només en detalls sense vida pròpia, com associacions d’una sessió caducada. Separar anul·lació, anonimització i retirada física.
- Camps amb valors tancats per a estat, classe, mètode o acció. JSON versionat i validat només per a opcions variables, mai com a substitut de relacions d’accés. [Restriccions de PostgreSQL](https://www.postgresql.org/docs/current/ddl-constraints.html). El que depèn d’altres files es valida amb claus compostes, transaccions o una operació de domini obligatòria.

## Identitat, drets i connexions

| Entitat | Camps o vincles principals | Restricció o consulta |
|---|---|---|
| `account`, `identity` | Estat, responsable, idioma, revisió de seguretat. FK a compte, proveïdor, emissor, subjecte i referència DSM confirmada si existeix. | Únic per emissor i subjecte. No fusionar per nom o correu. Una baixa incrementa la revisió. |
| `role`, `permission`, `role_permission`, `role_binding` | Capacitat, compte o grup corporatiu verificat, rol, àmbit, inici, final i atorgant. | Unicitat per vinculació i índex per subjecte i àmbit. No atorguen drets que superin els del NAS. |
| `authenticator`, `recovery_code` | Compte, tipus, clau pública o referència protegida, estat, ús i verificació. | Identificador de credencial únic, codi d’un sol ús amb consum atòmic. Coordinar amb l’esquema real de la biblioteca sense duplicar credencials. |
| `private_session`, `device` | Compte, dispositiu, resum de sessió, nivell, instant de MFA, inactivitat, límit absolut i revocació. | Resum únic i índex de sessions per compte. Comparar revisió de seguretat. |
| `nas_connection`, `service_identity` | Proveïdor, perfil d’API versionat, servidor fix aprovat, CA, funció de servei i referència de secret. | Canvis només amb MFA recent i registre. Cap contrasenya o SID a la fila. |
| `root`, `root_policy` | Connexió, referència de carpeta protegida, operacions, model de drets, revisió, responsable i última validació. | Únic per connexió i arrel comprovada. Desactivar bloqueja els descendents sense haver-los d’editar. |
| `nas_reference` | FK a arrel, proveïdor, ID remot si n’hi ha, localitzador xifrat, versió, mida, data, resum i fiabilitat de la prova. | Índex per arrel i ID disponible. Una ruta o data no equival a identitat. Conservar les versions referenciades sense reutilitzar files per a objectes nous. |
| `destination` | Arrel, referència de carpeta, revisió, política de noms, titular personal o mandat institucional i estat. | Versió immòbil. FK composta per impedir barrejar connexions i arrels. Canviar el valor per defecte crea una revisió. |

## Lots, objectes i recepció

| Entitat | Camps o vincles principals | Restricció o consulta |
|---|---|---|
| `transfer`, `manifest` | Gestor, tipus de lot, estat, mides, totals, revisió i retenció. Manifest amb versió, data de tancament i resum. | Índex per gestor, estat i data. Únic per lot i número de versió. Un manifest tancat és immutable. |
| `item` | Manifest, ordre, nom relatiu protegit, mida, FK exclusiva a `temp_object` o `nas_reference`, estat i intent actual. | Únic per manifest i ordinal. Validar l’absència de col·lisions en tancar la selecció. Distingir declaració de bytes i quantitat confirmada. |
| `temp_object` | Volum lògic, ID d’emmagatzematge generat, classe, generació, estat, mida, resum, retenció i marca de retirada. | Únic per volum i ID. Cap ruta de client. Crear la identitat en reservar, abans del parcial. Un ZIP preparat és un objecte propi amb caducitat. Totes les fonts han de ser temporals propis. |
| `object_hold`, `archive_source` | Retenció per lectura, incidència o feina. Arxiu derivat, manifest, elements, versions i configuració. | Índex per objecte i venciment. Comprovar també referències de manifest actives. Un recompte desnormalitzat sol no permet eliminar. |
| `share`, `file_request` | Manifest publicat o versió de destinació, titular, política, límits i formulari versionat. | Separar configuració, estat i enllaços. Una compartició no admet destinació d’escriptura. |
| `submission_directory` | Aportació, revisió de destinació, nom opac reservat, estat de creació, prova d’identitat i generació. | Una fila per aportació i clau única per destinació i nom normalitzat. Els reintents es vinculen a la mateixa fila. Un estat incert bloqueja la publicació. |
| `submission`, `submission_field` | Petició, enllaç, lot, identificador propi, remitent protegit, verificació de correu, respostes i estat. | FK única a lot. Vincular enllaç a la mateixa petició amb clau composta. Índex per petició i data, sense cerca pública. |
| `upload_session`, registre de fragments | Element, actor, generació, longitud, posició orientativa, últim avenç, protocol i estat. Registre local amb desplaçament, longitud i SHA-256 per fragment. | Una pujada activa per objecte. Posició dins de la longitud. El [registre durable](transfer-engine.md) governa HEAD. PostgreSQL conserva la referència i el resum de progrés. |
| `content_check` | Objecte, generació, SHA-256, política aplicable, motor, versió de signatures, data, resultat i motiu d’omissió si escau. | Relacionar amb la versió exacta dels bytes. Índex per estat i antiguitat. Si cal anàlisi completa, només un resultat conforme i amb cobertura acreditada permet publicar. |
| `delivery`, `receipt` | Element, aportació, carpeta exclusiva, destinació fixada, generació, clau d’operació, estat remot i referència final, mida i prova d’integritat. | Un sol rebut final per element i ordre lògica. Exigir correspondència entre lot, aportació i destinació de la petició. Un resultat desconegut bloqueja una nova ordre. |

## Enllaços, activitat i operacions

| Entitat | Camps o vincles principals | Restricció o consulta |
|---|---|---|
| `public_link`, `link_secret` | FK exclusiva, política, revisió, estat, venciment o permanència explícita, màxim d’usos i hash opcional de contrasenya. Resum i versió del secret aleatori. | Resum únic. Com a màxim un secret vigent per enllaç. Permanent requereix responsable i pròxima revisió. |
| `public_session`, `challenge` | Enllaç, aportació si escau, prova, resum de sessió, venciment, intents i consum de codi. | Validar coherència de l’enllaç i l’aportació. Consumir el repte una vegada. La galeta només identifica la sessió. |
| `transfer_grant`, `grant_item`, `ticket` | Actor privat o públic, mandat, revisió, elements, acció, audiència, saldo, expiració i invalidació. | Índex per enllaç, dispositiu i estat. Exactament un mandat identificable. Permís de petició breu vinculat a generació i intent. |
| `quota_bucket`, `reservation` | Àmbit, recurs, període, límit, reservat i consumit. Clau d’intent, ús, venciment i resultat. | Una reserva per intent i recurs. Actualització condicional sense excedir saldo. Registrar per separat quota de trànsit i espai físic pendent. |
| `download`, `download_part` | Concessió, intent, element o arxiu, versió, intervals confirmats, bytes bruts, inici, final i resultat. | Únic per intent, element i versió. Agrupar intervals contigus amb [rangs de PostgreSQL](https://www.postgresql.org/docs/current/rangetypes.html) o equivalent. Limitar fragmentació i no donar per servit un interval ambigu. |
| `operation`, `job_attempt` | Tipus, destinació lògica, clau única, termini, generació i estat. Intent, reserva, senyal de vida, ID pg-boss, progrés mostrat i classe d’error. | Índex per estat i pròxim intent. Un únic intent vigent. Els terminis de la cua no són els de l’enllaç. |
| `idempotency_record`, `outbox` | Actor, acció, clau, resum de la petició, referència de resultat i termini. Esdeveniment de lliurament pendent i estat. | Clau única per actor i acció. Si canvia el cos, conflicte. Guardar identificadors de resultat, sense reproduir secrets en una resposta repetida. |
| `state_event`, `audit_event` | Agregat, revisió, transició i motiu. Auditoria separada amb actor, operació, decisió i correlació. | Ordre únic per agregat i seqüència. Índex per recurs i instant. Evitar claus en cascada a comptes que es poden donar de baixa. |
| `notification`, `dispatch_attempt` | Esdeveniment, destinatari protegit, canal, idioma, versió de plantilla, publicació de marca si escau, estat i ID del proveïdor. | Una ordre per esdeveniment, canal i destinatari. Eliminar contingut efímer després de trametre’l. No guardar el correu complet a la cua. |
| `template_version`, `setting_revision` | Plantilles i paràmetres versionats, autor, àmbit i aprovació. | Secrets per referència. Variables de plantilla tipades. |

## [Marca i revisions](branding.md)

| Entitat | Camps o vincles principals | Restricció o consulta |
|---|---|---|
| `brand_revision` | Instal·lació, número de revisió, valors generals, textos traduïts, camps bloquejats, referències a recursos, responsable i data. | Una revisió activa per instal·lació. Els valors aprovats són immutables. |
| `brand_draft` | Titular, classe d’element, revisió de base i opcions per camp. | Només una de les FK a `share` o `file_request`. El valor absent s’hereta. Amagar un element opcional és una acció explícita. |
| `brand_publication` | Enviament o sol·licitud, revisió general, canvis locals, valors resultants per idioma, plantilles, versió i autor. | Una sola FK de negoci i una sola versió vigent per element. La revisió anterior es conserva per als avisos pendents i l’auditoria. |
| `brand_asset`, `brand_resource` | Imatge transformada, format, dimensions, mida, resum, estat, titular i funció en una revisió, esborrany o publicació. | Només associacions autoritzades de la mateixa instal·lació. Límit per recurs i quota conjunta. Retirar l’accés abans d’eliminar les variants sense referències. |

En publicar, comprovar la revisió general vista, la versió de l’esborrany, la del titular i els drets actuals. En una transacció, crear la publicació, assignar-la a l’element i vincular els avisos a aquella versió. Davant un canvi concurrent, retornar conflicte i refer la vista prèvia. La política de seguretat i la retirada urgent de recursos s’avaluen sempre en el moment de servir-los.

Per al pilot es proposa conservar les variants petites aprovades en una taula separada amb `bytea`, sota el rol del control. No s’hi desen originals de marca ni fitxers transferits. Mesurar l’impacte sobre les còpies i passar a un magatzem privat específic si la quota és insuficient. Els perfils reutilitzables de F7 agruparan revisions ja provades.

## Consistència sota concurrència

1. Bloquejar en ordre estable els comptadors afectats, validar enllaç, actor, termini, arrel i quotes, i inserir l’intent i les reserves. Si cal, repetir la transacció completa amb la mateixa clau després d’un conflicte de serialització. Cap accés de xarxa dins de la transacció. Les proves remotes es vinculen a una revisió amb vigència curta. [Bloquejos](https://www.postgresql.org/docs/current/explicit-locking.html).
2. Fer servir [índexs únics parcials](https://www.postgresql.org/docs/current/indexes-partial.html) per intent actiu i índexs per estat i venciment per a la neteja. Filtrar l’estat estable a l’índex i comparar la data actual a la consulta. Indexar claus foranes que s’usen per invalidar permisos. Revisar els plans amb 10.000 elements i historial representatiu.
3. En confirmar bytes, comprovar generació i evitar dobles càrrecs. Conservar les claus d’idempotència almenys mentre l’operació es pugui repetir. En la transició final, inserir resultat, esdeveniment i feina següent. Si hi ha un efecte remot sense rebut, aplicar la [reconciliació](recovery-and-resumability.md).
4. Registrar estat i resultats, sense fila per byte, PATCH o actualització visual. Un lot d’1 TB en trossos de 8 MiB implica al voltant de 119.210 trossos abans d’ajustar les fronteres per fitxer. El registre de fragments es compacta al volum després de verificar. Conservar a PostgreSQL el resum final, longitud, comptadors i posició aproximada. Per a 200 fitxers de 5 GB són 200 × 597 = 119.400 trossos.
5. Mantenir l’auditoria i la cua en esquemes separats amb límits de connexions. [Particionar per data](https://www.postgresql.org/docs/current/ddl-partitioning.html) només quan simplifiqui la retenció a escala mesurada. Provar [seguretat per fila](https://www.postgresql.org/docs/current/ddl-rowsecurity.html) com a segona barrera per al control, amb rol que no sigui propietari ni pugui ometre-la i context per transacció. El motor i el frontal no tenen credencials de base.

## Terminis proposats per al pilot

Són decisions pendents de política interna. Les dates d’autorització segueixen [les regles de sessió](session-management.md). La retenció de proves o de còpies no allarga l’accés d’un enllaç.

| Dada | Termini inicial i acció |
|---|---|
| Secret de correu pendent, OTP i tiquet | Tiquet de 60 s per iniciar. OTP de 5 min i pocs intents. Esborrar la còpia xifrada del secret en acceptar el correu o després de 15 min. Si venç, invalidar i tramitar una emissió nova. |
| Pujada parcial | Provar 48 h sense avenç abans de considerar-la abandonada. Respectar una pausa acordada vigent. Avís previ si hi ha canal. Aïllar i retirar sota bloqueig. |
| Temporal de sortida i derivat ZIP | Proposta de 7 dies per a l’enllaç temporal nou i fins a 24 h per al ZIP preparat, limitat pels drets d’origen. Retirar després de l’última referència vàlida. Revisió manual si és permanent. |
| Entrada segellada | Suprimir tan aviat com hi hagi rebut verificat i no en calgui cap altra lectura. Si no es pot completar, obrir incidència abans de 24 h i revisar cada dia. Cap purga automàtica d’una recepció incerta. |
| Quarantena | Revisió en 24 h i proposta de retirada als 7 dies amb decisió documentada. Aïllar qualsevol conservació excepcional amb responsable i data. |
| Sessions, intents i feines | Expirar accessos immediatament en arribar el termini. Retirar secrets. Provar 7 dies per a feines resoltes i 30 per a errors depurats. Conservar les intencions i rebuts necessaris per evitar duplicats. |
| Dades de formulari i estadístiques | Provar 30 dies per a camps personals ja tramitats i 90 dies d’activitat pseudonimitzada. Ometre IP completa per defecte. Agregar o eliminar quan ja no calguin. |
| Auditoria, revocacions i còpies | Provar 180 dies per a auditoria restringida i 30 dies de còpies operatives. Conservar les marques de revocació més enllà de qualsevol còpia restaurable que pugui recuperar el dret. Exigir revisió si hi ha arxiu de més durada. |
| Originals i fitxers lliurats | Política del NAS independent. Cap venciment, baixa, eliminació de lot o canvi de configuració n’ordena la supressió. |

[Protecció per camp](encryption.md) i [restauració segura](deployment.md). Si es recupera una còpia antiga, repetir baixes i supressions abans d’obrir. Sense un registre posterior fiable, invalidar els drets antics i reconstruir-los amb aprovació.
