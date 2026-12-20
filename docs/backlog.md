# Treball prioritzat

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

Els identificadors ST corresponen a unitats de treball. Els codis P identifiquen [proves de concepte](proof-of-concepts.md) i els B, [proves de càrrega](benchmarking.md). Les jornades es comptabilitzen per [fase](development-plan.md). Les tasques de sota en formen part. Els codis M corresponen a les [proves de marca](branding.md).

## Des del primer canvi

SynoTransfer es prepara com a [repositori públic de codi obert](../CONTRIBUTING.md). La separació entre el codi públic i les dades d’instal·lació s’aplica també als assaigs de F0. Triar llicència i canal privat de seguretat abans de publicar. Els dos nivells de marca formen part dels criteris del primer pilot.

## Prioritat 0. Resoldre abans d’invertir en producció

| ID | Responsable proposat i feina | Depèn de | Evidència per tancar |
|---|---|---|---|
| ST01 | Operacions. Inventari de NAS, versions, xarxa, còpies, grups de discos i treball habitual. | Accés a dades tècniques i laboratori. | Fitxa d’equip, espai de proves i B01. |
| ST02 | Integració. [Consulta local de versions](local-api-lab.md), esquemes oficials, activació de peticions de Drive 4 i compatibilitat amb File Station. | ST01 | Contracte per mètode, origen, versió, error i política de desactivació. Definir els casos comparables de B02. |
| ST03 | Identitat. Comparar entrada nativa, SSO i factor independent. | ST02 | P01–P02. Cap sessió d’accés amb un sol factor. |
| ST04 | Seguretat. Mesurar drets després del tancament, baixa, canvi d’ACL i renovació tècnica. | ST02, ST03 | P03–P07. Decisió separada per a bústia, carpeta personal i originals. |
| ST05 | Integració. Provar exploració i identitat d’objecte, flux i rangs. | ST02, ST04 | P08–P11 i P20 de lectura segons el perfil. Llista d’arrels elegibles. |
| ST06 | Integració. Comparar recepció amb carpeta exclusiva per aportació i petició nativa de Drive a la carpeta d’exemple. Verificar conflictes, cobertura de l’antivirus i confirmació. | ST04, ST05 i aïllament de ST08 | P12–P13 i P19–P20. Cap accés aliè, duplicació o parcial visible. |
| ST07 | Motor. Validar tusd, client, registre durable, resums i represa local. | ST01 i P22 de ST08 per al reinici | P14, P23 i P25 sobre el banc mínim. Cost d’adaptació actualitzat. |
| ST08 | Infraestructura. Provar separació de xarxes, xifratge, claus i restauració. | ST01 i ST03 per a la base, també ST04 per al perfil NAS | P21–P22. Cap accés general a DSM ni dependència circular de claus. |
| ST09 | Rendiment. Mesurar cues, saturació, ZIP i sessions llargues al banc. | ST05–ST08 per a cada via | P15–P18, P23–P25 i B02–B05 preliminars per via admesa. Límits i modes descartats. |
| ST10 | Responsable de producte i equip tècnic. Aprovar l’abast, inclosos els dos nivells de marca. | ST01–ST09 | ADR actualitzats, riscos acceptats, perfils bloquejats i nova estimació. |

Les comprovacions negatives utilitzen el mateix entorn i proves positives equivalents. Si una dependència de Synology queda descartada, tancar el resultat amb l’exclusió explícita i continuar pels camins independents.

## Prioritat 1. Primer ús de cada modalitat

| ID | Feina i fase | Depèn de | Acceptació |
|---|---|---|---|
| ST11 | F1. Integració contínua aïllada per a contribucions externes, imatges per arquitectura i Compose segur. | ST10 | Proves sense secrets ni NAS, imatges reproduïbles, ports i muntatges conformes a P21. |
| ST12 | F1. Esquema, rols SQL, migracions, auditoria, còpies i secrets. | ST11 | Restauració aïllada i denegació al frontal. |
| ST13 | F1. Entrada, segon factor, dispositius i recuperació. | ST12 | Cap camí privat sense factor, baixa i rotació efectives. |
| ST14 | F1. Contractes de control, enllaços, reptes, permisos breus i revocació. | ST12, ST13 | Repetir P07 amb pèrdua d’avís i ús únic concurrent. |
| ST15 | F2. Connectors separats, sessions, arrels i explorador paginat. | ST14 i perfil de ST04–ST06 | P03–P10, P12 i P20 reproduïbles. |
| ST16 | F3. Reserves, pressupost físic, admetre fluxos i gestionar torns. | ST12, ST14 | Rebuig abans del cos si no hi ha espai. Cap reserva duplicada. |
| ST17 | F3. Pujada, HEAD, resum de fragment, sincronització i verificació global. | ST07, ST16 | P14 i tall tardà de D2 amb verificació final. |
| ST18 | F3. Treballadors, intencions, rebuts, cues d’errors i reconciliació. | ST12, ST17 | P23 i P25. Una transició efectiva per generació. |
| ST19 | F3. GET, intervals, ZIP64 si està habilitat i cancel·lació. | ST14, ST16 | P10–P11, P16 i P18. Distinció entre bytes totals i únics. |
| ST20 | F5. Selecció, manifest, marca per enviament, protecció, avisos i retirada de temporals. | ST17–ST19 | Represa, publicació i caducitat sense eliminar cap objecte vigent. M02. |
| ST21 | F6. Bústia genèrica, marca per sol·licitud, camps, quotes i rebut. | ST15, ST18 | Dues aportacions aïllades amb el mateix nom, cadascuna amb un resum verificat després d’iniciar una altra sessió. M03 per a la bústia. |
| ST22 | F6. Destí específic, revalidació, reserva de subcarpeta per aportació i revisió de conflictes. | ST06, ST21 i dret personal demostrat | M03 per a carpeta específica i P13, P19 i P20 amb canvi concurrent. Si no es compleix, queda bloquejada. |
| ST23 | F1, F5 i F6. Marca general i canvis per enviament i sol·licitud. Vista prèvia, revisions, tres idiomes, accessibilitat i correus. | ST11 i ST12 per a la base, ST20–ST22 segons modalitat | M01–M06 aplicables. Pàgines i avisos coherents sense dades alienes. |
| ST24 | F1–F6. Salut, mètriques, alertes, auditoria i pantalla de suport. | Des de ST12 | Alertes provades amb fallades de B10–B11. Es pot revocar amb càrrega. |
| ST25 | F9. Validació final del perfil, prova de seguretat independent, restauració i reversió. | Totes les tasques de l’abast aprovat | Acta de verificació amb M01–M06 i decisió d’obrir, limitar o aturar. Cap funció sense validar queda accessible. |

## Prioritat 2. Ampliacions

| ID | Feina | Condició de priorització | Resultat |
|---|---|---|---|
| ST26 | F4. Originals sense còpia. | ST04 i ST05 acrediten drets, identitat i lectura. | Seleccions entre carpetes amb invalidació demostrada. |
| ST27 | F7. Biblioteca de perfils reutilitzables, plantilles compartides i correus ampliats. | ST23 i necessitat de diverses identitats visuals. | Vista prèvia segura, versió recuperable i validació multilingüe. |
| ST28 | F8. Historial avançat, exportació i estadístiques. | ST24 i política de retenció aprovada. | Comptadors verificats, accés mínim i exportació auditada. |
| ST29 | ZIP preparat de temporals. | P18 i B08 mostren necessitat de represa i hi ha espai. | Derivat temporal revocable amb rangs i neteja acreditada. |
| ST30 | Límits adaptatius, nou desplegament o nova cua. | B03, B06 o operació real mostren un coll d’ampolla identificat. | Millora repetible sense pèrdua d’aïllament o equitat. |

ST29 i ST30 són opcionals i no s’han sumat a les deu fases. La prova d’un mecanisme a F0 no implica desplegar-lo.

## Prioritat 3. Evolució possible

Valor orientatiu per a l’ús corporatiu descrit. La complexitat inclou desplegament, suport i revocació. No hi ha pressupost assignat.

| Oportunitat | Valor | Complexitat | Dependència o decisió |
|---|---|---|---|
| Aplicació d’escriptori i gestor natiu | Alt si hi ha enviaments de dies | Alta | Contractes de represa estables, identitat de dispositiu, actualització signada i suport de Windows i macOS. |
| Transferències persistents en segon pla | Alt | Alta | Client natiu, permisos locals persistents, suspensió, reautenticació i cua xifrada. |
| Accions des del Finder i l’Explorador | Alt per a l’equip | Mitjana | Aplicació auxiliar, selecció múltiple, confirmació de ruta autoritzada i validació de versió. |
| Correspondència amb Synology Drive Client | Alt si s’acredita | Alta | Mapatge de les tasques sincronitzades i estat del fitxer local mitjançant mecanismes compatibles. |
| Extensió del navegador | Mitjà | Mitjana | Context autoritzat, permisos mínims, comunicació amb l’aplicació auxiliar i distribució controlada. |
| Enllaços profunds | Mitjà | Mitjana | Domini verificat i intenció d’un sol ús. Cap ruta, sessió o secret durador a l’URL. |
| API pública de SynoTransfer | Alt per a integracions | Alta | Contracte versionat, identitats de client, permisos per operació, quotes, idempotència i auditoria. |
| Webhooks i automatitzacions | Alt per a recepcions | Mitjana | Esdeveniments durables, subscripcions restringides, lliurament autenticat, deduplicació i protecció SSRF. |
| Peticions recurrents | Mitjà | Mitjana | Plantilla, revisió de carpeta i responsable a cada emissió, quotes i baixa conjunta. |
| Aplicacions corporatives i gestió de clients | Mitjà a alt | Alta | API i esdeveniments, correspondència de projectes, finalitat de dades i registre d’accés. No exportar contingut per defecte. |
| Plantilles avançades | Mitjà | Mitjana | ST27, editor restringit, variables tipades i aprovació de versions. |
| Múltiples NAS | Mitjà si s’amplia infraestructura | Alta | Identificadors per connexió, autoritats i comptes independents. Cap canvi automàtic de proveïdor després d’una denegació. |
| Altres proveïdors i S3 | Mitjà si manca capacitat local | Alta | Contracte de capacitats i permisos, costos de sortida i residència. Provar [multipart de S3](https://docs.aws.amazon.com/AmazonS3/latest/userguide/mpuoverview.html) i retirada de parts abandonades. |
| SFTP | Baix per al navegador, possible interès professional | Alta | Comptes o claus per client, arrels aïllades i passarel·la separada. No exposar l’SFTP del NAS per reutilitzar permisos. |
| Mode confidencial d’extrem a extrem | Alt en casos específics | Molt alta | Protocol auditat, clients compatibles, clau del destinatari i acceptació de les [funcions que es perden](encryption.md). |
| Comparticions col·laboratives i carpetes dinàmiques | Mitjà | Molt alta | Propietat compartida, drets sobre altes futures, versions i resolució de conflictes. No substituir Drive. |

### Compartir des de l’ordinador

1. A macOS, començar per una [acció ràpida del Finder amb Dreceres](https://support.apple.com/en-gb/guide/shortcuts-mac/apd163eb9f95/mac). [Finder Sync](https://developer.apple.com/library/archive/documentation/General/Conceptual/ExtensibilityPG/Finder.html) està orientat a clients de sincronització. Evitar competir amb Drive per gestionar els seus directoris. A Windows, provar una [ordre contextual empaquetada](https://learn.microsoft.com/en-us/windows/apps/desktop/modernize/integrate-packaged-app-with-file-explorer) amb [`IExplorerCommand`](https://learn.microsoft.com/en-us/windows/win32/api/shobjidl_core/nn-shobjidl_core-iexplorercommand).
2. [Drive Client](https://kb.synology.com/en-global/DSM/tutorial/How_to_sync_files_between_Synology_NAS_and_your_computer_using_Drive_desktop) admet sincronització i té variants sota demanda. La documentació revisada no acredita una API d’extensió que retorni l’ID i versió remots de qualsevol selecció local. Registrar explícitament la correspondència entre carpeta local i arrel aprovada. No llegir bases internes de Drive. Un fitxer local pot estar pendent, ser només un marcador o haver canviat.
3. L’aplicació auxiliar envia al control privat una proposta de referència dins l’arrel, mai una ordre privilegiada. El connector la resol sota els drets de la persona i mostra nom i versió remots. Si no es pot provar la coincidència, oferir nova selecció de l’original o una pujada local explícita. No copiar silenciosament l’original.
4. Per passar entre web i aplicació, usar [enllaços universals d’Apple](https://developer.apple.com/documentation/xcode/supporting-universal-links-in-your-app) o [associació web amb aplicació de Windows](https://learn.microsoft.com/en-us/windows/apps/develop/launch/web-to-app-linking). Amb una extensió, [menús de navegador](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/API/menus) i [missatgeria nativa restringida](https://developer.chrome.com/docs/extensions/develop/concepts/native-messaging). El navegador per si sol no identifica arbitriàriament un fitxer del sistema.
5. Obrir l’esborrany després de validar la persona i la intenció curta. Confirmar destinataris i caducitat, amb la mateixa política del panell. Els futurs [webhooks](https://docs.github.com/en/webhooks/using-webhooks/best-practices-for-using-webhooks) anunciaran un ID d’esdeveniment i resultat mínim. Per obtenir detalls, el receptor haurà de tenir permís propi a l’API.
