# Pla de desenvolupament i primer ús intern

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

La fase 0 ha començat amb la recerca, la inspecció de codi i [proves locals de File Station](local-api-lab.md) amb mostres de 4 KiB. S’han comprovat les metadades i les lectures per intervals. Una prova simultània ha motivat la separació per aportacions. Queden pendents els drets delegats, altres escriptors i la càrrega representativa. Abans d’escriure codi de producció convé resoldre en laboratori els límits d’autorització, durabilitat i lliurament a Synology. Cap resultat de laboratori està pressupostat com un èxit.

## MVP proposat

El primer ús corporatiu útil consisteix a enviar un lot temporal recuperable i demanar materials a un client per a una carpeta aprovada de l’organització. Prioritzar la recepció específica abans que la lectura pública d’originals. No exposar cap funció incompleta amb una advertència que deixi la seguretat en mans del destinatari.

| Àmbit | Què ha de funcionar en la primera versió |
|---|---|
| Personal | Entrada privada amb MFA, explorador limitat a les arrels efectives, gestió de dispositius, quotes, revocació, caducitat, estat i rebuts. |
| Enviament | Fitxers i carpetes locals, estructura opcional, cua, fragments verificats, pausa, represa i errors independents. Publicació després de verificar. Baixada per fitxer amb rangs i ZIP64 directe només si és segur i passa P18. |
| Peticions | Bústia genèrica i destí específic elegit per l’explorador. Remitent sense compte, formulari tipat bàsic, límits i protecció opcional. Una subcarpeta reservada per aportació, recepció sense substitució, traça i confirmació final per fitxer. |
| Enllaços i experiència | Revocables, amb caducitat i límit d’usos. Contrasenya i possibilitat de verificar el correu quan la política ho requereix. Vista adaptada a mòbil, català per defecte, castellà i anglès, avisos i correus essencials. |
| Marca | [Configuració general i canvis per enviament o sol·licitud](branding.md) en pàgina i correu. Vista prèvia, herència, restabliment, permisos i revisions. També als pilots reduïts. |
| Fiabilitat i operacions | Resums, control de recursos, sessions renovables, recuperació, quarantena segons política, estadístiques bàsiques, auditoria, alertes, còpia de seguretat restaurada i proves independents abans de l’accés públic. |

**Si només passa la bústia institucional**, es pot obrir un pilot reduït de temporals i bústia amb destí fix. Si no passa cap recepció, limitar-lo a temporals. Cap d’aquests dos resultats equival a l’MVP complet. No anunciar peticions específiques ni emular-les enviant el contingut a una destinació diferent. Els permisos, el rendiment sostingut, les còpies i la seguretat són condicions d’obertura també en un pilot reduït.

Queden fora de l’MVP els originals permanents fins a superar F4, les carpetes dinàmiques, el client d’escriptori, la biblioteca de perfils de marca reutilitzables, les previsualitzacions de formats actius i el xifratge d’extrem a extrem. Els administradors disposen des del primer ús dels controls essencials, encara que F8 n’ampliï les consultes i els informes.

## Ordre i dependències

```mermaid
flowchart TD
    F0["F0. Laboratori i decisions"] --> F1["F1. Base segura"]
    F1 --> F2["F2. Connector"]
    F1 --> F3["F3. Motor"]
    F3 --> F5["F5. Temporals"]
    F3 --> F6["F6. Recepció"]
    F2 --> F6
    F5 --> V["F9. Validació del primer abast"]
    F6 --> V
    V --> M["Pilot amb funcions aprovades"]
    M --> F4["F4. Originals si es poden autoritzar"]
    M --> F7["F7. Perfils i comunicacions ampliades"]
    M --> F8["F8. Administració avançada"]
    F4 --> R["Repetir la validació afectada de F9"]
    F7 --> R
    F8 --> R
```

La numeració conserva la correspondència amb les fases de l’encàrrec. F2 i F3 es poden solapar quan el contracte del connector és estable. F4 s’ajorna per no fer dependre la recepció de la possibilitat de provar permisos de lectura sobre qualsevol original. F9 és una barrera de publicació que es repeteix per funció.

## Fases i criteris de sortida

### F0. Recerca i validació prèvia (14–24 jornades pendents)

Saber quines modalitats admet el NAS i si el motor proposat és adequat abans de construir el producte.

| Treball de la fase | Detall |
|---|---|
| Tasques | Preparar el [repositori públic](../CONTRIBUTING.md) i separar les dades locals. Definir els dos nivells de marca. Inventariar equip i versions, contrastar el contracte de Drive, preparar identitats i volums sintètics, executar P01–P25 amb bancs mínims, calibrar el rendiment i actualitzar els [ADR](technical-decisions.md). Prioritzar les proves que poden descartar una via. |
| Dependències i riscos | Laboratori representatiu, temps de màquina, documentació oficial i persona que pugui validar l’autoritat del directori. Si manquen, queda sense acreditar el perfil corresponent. |
| Acceptació i proves | Matriu amb evidències de cada P, límits per perfil, costos de represa i B01–B05 preliminars. Casos llargs reals per a les funcions candidates. Aprovació de l’abast i dels riscos residuals. Una decisió de descartar una via també tanca una prova. |

#### Distribució de les jornades de laboratori

| Bloc de treball | Jornades | Decisió abans de continuar |
|---|---:|---|
| Entorn, inventari i referències inicials, ST01–ST02 | 2–3 | Identificar els mètodes que es poden provar i les mesures de seguretat de l’entorn. Si manca el contracte de Drive, continuar amb temporals i arrels ordinàries compatibles. |
| Identitat, baixa, aïllament i claus, ST03–ST04 i ST08 | 3–5 | Escollir l’entrada amb MFA i distingir mandat institucional de permís personal fora de sessió. Sense separació de xarxes, aturar la proposta d’entrada pública al NAS. |
| Connector, versió i lliurament a destí, ST05–ST06 | 3–5 | Per a cada arrel, decidir si es permet explorar, rebre, llegir o cap d’aquestes operacions. Si falla la prova de creació exclusiva o la de destinació, retirar la recepció afectada. |
| Motor i represa local, ST07 | 3–6 | Decidir si una extensió del magatzem de tusd permet confirmar la posició només després d’escriure i verificar. Provar la pèrdua de resposta i la represa amb una font equivocada. |
| Càrrega, recuperació i revisió, ST09–ST10 | 3–5 | Fixar els primers perfils de mida i concurrència, descartar els insegurs i tornar a estimar la implementació amb els resultats. |

Són hores de treball agrupades en jornades, sense comptar l’espera dels assaigs llargs. Es pressuposa un laboratori disponible i l’ús de clients existents, configuracions de prova i simuladors. A F0 es comprova el punt crític de cada prova amb el mínim circuit possible. Per exemple, P14 exigeix una posició recuperable després d’un tall, però no una interfície acabada. Si s’ha de desenvolupar un adaptador complet per acreditar una propietat, cal separar-ne el cost i revisar el pressupost abans d’aprovar F1. Els resultats d’un simulador no permeten obrir el servei.

#### Registre de decisió per perfil

Per a ST10, completar una fitxa independent per combinació d’arrel, proveïdor i operació. Un exemple seria "Bústia institucional, File Station, recepció de 100 GB". No extrapolar el resultat a un altre volum o a fitxers de 500 GB.

| Dada | Contingut de la fitxa |
|---|---|
| Abast | Versions, arrel codificada, identitat que autoritza, classe de material i condicions d’accés. |
| Evidència | Referències als resultats de les [proves de concepte](proof-of-concepts.md) i [càrrega](benchmarking.md), casos negatius i incerteses. Diferenciar dades mesurades de dades simulades. |
| Límits | Mida, nombre de fitxers, concurrència, pics de RAM i disc, durada fins al rebut, tall local i retard de detecció extern. |
| Decisió | Construir, restringir o descartar. Indicar què queda desactivat, risc residual, persona responsable, data i desencadenant de revisió. |

### F1. Infraestructura, marca i seguretat (16–26 jornades)

Poder autenticar, decidir i revocar abans de moure dades reals.

| Treball de la fase | Detall |
|---|---|
| Tasques | Comprovacions per a contribucions externes, imatges, Compose, control, rols SQL, migracions, sessions, MFA, arrels, límits, secrets, auditoria, còpies, registre de versions i monitoratge mínim. Establir catàlegs d’idiomes, components accessibles, editor general, revisions, permisos per camp, recursos i vista prèvia de marca. |
| Dependències i riscos | F0 i arquitectura d’entrada aprovada. Risc que alguna via permeti eludir el segon factor, que dues xarxes suposadament separades es comuniquin o que es comparteixin credencials. |
| Acceptació i proves | P01–P02, revocació local de P07, P21–P22, M01, M06 i primera restauració. Cap privilegi sense MFA, cap ruta pública d’administració o DSM i rols efectius verificats. |

### F2. Integració amb Synology (12–23 jornades)

Explorar, resoldre referències i lliurar fitxers només en contextos aprovats.

| Treball de la fase | Detall |
|---|---|
| Tasques | Descobriment per versió, clients de lectura i recepció, renovació, errors, explorador paginat, metadades, arrels, inventari de permisos, carpeta de preparació i comprovació del resultat. |
| Dependències i riscos | F1 i perfil de F0. Divergència entre Drive i File Station, permisos no consultables després de sortir o destí substituïble. |
| Acceptació i proves | P03–P13 i P19–P20 sobre els mètodes habilitats. Cas positiu i denegació equivalents. Canvis d’API aturen la capacitat afectada. Sense drets personals persistents només es continua amb l’abast restringit. |

### F3. Motor i recuperació (22–36 jornades)

Moure dades amb memòria acotada i recuperar-les sense falsos èxits.

| Treball de la fase | Detall |
|---|---|
| Tasques | Integració de tusd, registre durable, client, restriccions de protocol, resums, fluxos i rangs, cues, quotes, concessions, reintents, ZIP, neteja i reconciliació. Afegir instrumentació i protecció de saturació. |
| Dependències i riscos | F1 i contracte de F2, inicialment substituïble per un simulador. Cost d’adaptar el magatzem, sincronització de disc i compatibilitat de navegadors. |
| Acceptació i proves | P10–P11, P14–P18 i P23–P25. Exercitar el motor amb els casos de B03–B12 en un banc de proves i distingir els trams simulats. Demostrar posició durable, tall de permisos i memòria acotada. Les mesures de la cadena completa requereixen els fluxos de F5 o F6 i es validen a F9. |

### F5. Transferències temporals (11–20 jornades)

Completar el primer circuit d’enviament sense accedir als originals de Synology.

| Treball de la fase | Detall |
|---|---|
| Tasques | Selecció de carpetes i lots, gestor de transferències, publicació de manifest, protecció de l’enllaç, personalització per enviament, avisos bàsics, pàgina de baixada i eliminació per referències. |
| Dependències i riscos | F1 i F3. Pèrdua de permisos del navegador, reutilització d’un intent únic i neteja concurrent amb una lectura legítima. |
| Acceptació i proves | Lot mixt amb pausa, reselecció, errors i reintents, caducitat d’un de dos enllaços sobre el mateix temporal i revocació durant baixada. P07, P11, P14–P18 i M02. Proves de teclat, mòbil i tres idiomes. |

### F6. Peticions genèriques i específiques (15–26 jornades)

Rebre els fitxers del client al destí acordat sense exposar l’arbre corporatiu.

| Treball de la fase | Detall |
|---|---|
| Tasques | Configurar la bústia institucional. Permetre seleccionar una carpeta habilitada amb el mandat personal quan sigui viable. Formulari i correu personalitzables per sol·licitud, reserva i recuperació de subcarpetes exclusives, conflictes, comprovació, rebuts, confirmacions i incidències. |
| Dependències i riscos | F2 i F3. Acreditar la modalitat de drets abans de començar la interfície específica. Risc de sobreescriptura, canvi de destí, recepció incerta i consum de disc duplicat. |
| Acceptació i proves | P03–P07, P12–P15, P19–P25, M03, B04, B10 i B11. Dues aportacions a la carpeta d’exemple, un nom repetit, un tall al final i una petició caducada. Cap dada aliena, canvi de ruta, pèrdua o doble rebut. Els documents persisteixen al NAS. |

### F9. Validació i publicació (11–20 jornades)

Decidir si s’obre un pilot intern, una prova externa controlada o cap dels dos.

| Treball de la fase | Detall |
|---|---|
| Tasques | Congelar versions i abast. Repetir contractes, accessibilitat, compatibilitat, càrrega, durada, proves negatives de permisos, revisió de dependències i secrets, còpia, restauració i reversió. Preparar procediments, comunicació d’incidents, suport i evidència per perfil. |
| Dependències i riscos | Totes les fases del perfil que es publica. Reserva de laboratori i revisió independent. Una avaria del NAS pot afectar el negoci sencer. Les proves de penetració abans d’obrir a internet exigeixen abast i autorització específics. |
| Acceptació i proves | P01–P25, [M01–M06](branding.md) i B01–B12 aplicables superades, exclusions justificades i desactivades, cap risc crític o alt sense resoldre en el perfil públic, recuperació i reversió demostrades. Aprovar un perfil de mides, càrrega simultània i durada. Repetir les proves afectades en cada ampliació. |

### F4. Compartir originals existents (11–21 jornades)

Oferir una selecció estàtica sense moure ni copiar fitxers permanents.

| Treball de la fase | Detall |
|---|---|
| Tasques | Manifest de versions, revalidació individual després del tancament, lectura regulada, política de canvis, enllaços amb la marca de cada enviament, ZIP directe si està validat i interrupció de les baixades quan canvien els drets. |
| Dependències i riscos | F2, F3 i la publicació d’enllaços de F5. Risc principal d’accés amb permisos antics o a un fitxer substituït. Si P03, P06, P07, P09 o P20 no ho resolen, ajornar abans d’invertir la fase. |
| Acceptació i proves | P03–P11, P16–P18, P20–P21 i B03. Cap còpia permanent ni esborrament. Les modificacions aturen l’accés, inclosos els rangs. Si manca Range, només oferir perfils on reiniciar la baixada sigui acceptable. |

### F7. Perfils reutilitzables i comunicacions ampliades (6–11 jornades)

Permetre que l’equip desi i reutilitzi perfils i plantilles entre enviaments i sol·licituds. La personalització individual ja funciona a F5 i F6.

| Treball de la fase | Detall |
|---|---|
| Tasques | Biblioteca de perfils compartits, còpia entre esborranys, identitat i textos per perfil, traduccions ampliables, versions de plantilla i preferències d’avís. |
| Dependències i riscos | F5 i F6. Execució de contingut actiu, contrast deficient, dades alienes en una plantilla o filtració per correu. |
| Acceptació i proves | Comparar resultats en tres idiomes, pantalles i clients de correu representatius. Provar noms difícils, escapament, contrast, lector de pantalla, reintent i absència de secrets als registres. |

### F8. Administració i observabilitat avançades (7–12 jornades)

Permetre a operacions gestionar incidències i capacitat sense accedir al contingut.

| Treball de la fase | Detall |
|---|---|
| Tasques | Filtres, exportació restringida, estadístiques per interval, alertes agrupades, conciliació assistida de rebuts, historial de polítiques i eines de suport. |
| Dependències i riscos | F1, F3 i esdeveniments de les modalitats disponibles. Risc d’agregar massa informació personal, ampliar privilegis o sobrecarregar la base. |
| Acceptació i proves | Els totals d’una sèrie de rangs repetits quadren amb els bytes reals i els únics. Cap dada privada fora del rol. B06, B07 i B11 amb exportació concurrent, simulacre d’avisos i comprovació de retenció. |

## Pressupost de treball

| Abast | Càlcul | Jornades de persona |
|---|---|---:|
| Validació pendent | F0 | 14–24 |
| Fonaments, connector i motor | F1 + F2 + F3 | 50–85 |
| Experiència d’enviament i recepció | F5 + F6 | 26–46 |
| Validació de la primera versió | F9 | 11–20 |
| **MVP complet** | F0 + F1 + F2 + F3 + F5 + F6 + F9 | **101–175** |
| Ampliacions | F4 + F7 + F8 | 24–44 |
| **Abast de les deu fases** | MVP i ampliacions | **125–219** |

La previsió incorpora 3–5 jornades a F1 per preparar contribucions externes i la base de marca, 2–4 a F5 per personalitzar cada enviament, 1–2 a F6 per aplicar-ho a les peticions i 1–2 a F9 per validar l’aïllament i les revisions. La reutilització d’aquests components redueix en 2–4 jornades el treball previst a F7. Són hipòtesis per a una primera estimació.

Una jornada correspon a la dedicació d’una persona durant un dia de treball. Amb cinc dies de dedicació per setmana, l’MVP equival a 20,2–35 setmanes de feina individual. Dues persones amb disponibilitat plena tindrien un mínim aritmètic de 10,1–17,5 setmanes si tot fos paral·lelitzable. La dependència entre fases, el temps de màquina, les revisions i les finestres del NAS allarguen el calendari. No són dates de lliurament.

Els intervals parteixen de reutilitzar els components de l’[opció D](open-source-analysis.md), un sol NAS, una organització i personal amb experiència en Go, TypeScript, PostgreSQL, proves i operacions. Inclouen integració, verificació interna, documentació i repetició de proves afectades dins de cada ampliació. No inclouen adquisició d’equip, tarifes de tercers, dedicació de l’auditor independent, esperes no supervisades ni un redisseny si falla una hipòtesi central. Reestimar quan es coneguin la matriu d’API, el cost de l’adaptador de tusd i la durada real de B12.

## Decisió de posada en servei

Primer, dades fictícies en xarxa tancada. Després, ús intern amb un responsable i un grup reduït, usant només els perfils validats. Finalment, accés públic limitat després de la revisió independent i del simulacre de recuperació. Per ampliar, comprovar càrrega i incidències reals del perfil anterior. Davant una violació d’aïllament o integritat, tancar l’accés afectat, preservar proves i aplicar el [procediment d’incident](security.md).
