# Pla de 25 proves de concepte

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

**Encara no s’ha completat cap de les 25 proves.** Els [assaigs de l’API](local-api-lab.md) aporten evidència parcial de P08 i P09 sobre l’exploració i els camps, de P11 sobre intervals i de P13 i P19 sobre destinacions i conflictes de nom. S’han fet amb un sol compte temporal i mostres de 4 KiB. No s’ha simulat que una carpeta personal fos una destinació de projecte.

La prova de concepte valida una hipòtesi amb el mínim muntatge necessari. Les proves de regressió s’hauran de repetir sobre la implementació final. Un bon resultat amb un simulador permet depurar el comportament del client, però no valida el contracte del NAS.

## Entorn i ordre de les proves

| Codi | Recurs de laboratori | Preparació |
|---|---|---|
| L1 | NAS de proves | Equip o instància compatible, separat de producció, amb versions inventariades, CA de laboratori i hores sincronitzades. Contrastar el contracte oficial disponible amb [la matriu d’API](synology-api.md). Només API per a fitxers permanents. Desactivar enviaments de correu externs i operacions sobre dades reals. |
| L2 | Identitats | L’Anna pot llegir i crear a l’arrel A. En Biel només pot llegir una subcarpeta compartida amb el grup i no té cap permís sobre B. La Carla administra el laboratori sense permisos ordinaris a SynoTransfer. Dos remitents externs independents. Comptes tècnics separats de lectura, creació i comprovació restringida. Provar també grup retirat, denegació heretada, compte desactivat i nom reutilitzat. |
| L3 | Dades | Crear aïlladament `/Laboratori/Clients/Client A/Projecte web/Materials rebuts/`, una carpeta germana privada, una bústia institucional i una arrel B reservada. Manifest sintètic de camins, versions i resums coneguts. [D1–D5](benchmarking.md), amb mostres petites inicials per validar el procediment. |
| L4 | Banc del motor | Volum propi de proves amb quota i registre de fragments, clients reals, proxy, control mínim, PostgreSQL, cua i connectors instrumentats. Xarxes simulades, captura depurada i sondes de recursos. Sense accés al NAS corporatiu. La primera versió pot utilitzar dobles per als serveis no avaluats. |
| L5 | Operacions | Còpia i restauració aïllades, gestor de secrets de prova, punt de tall de xarxa, registre independent de revocacions i màquina de control. Aprovar prèviament l’abast de qualsevol interrupció. Si cal reproduir un tall brusc, fer-ho sobre un entorn descartable, sense posar en risc un volum compartit. |

Executar primer P01–P07 i la part local de P21–P22 per detectar impediments de seguretat. Intercalar P08–P12 per caracteritzar l’API i P14 amb el volum propi. P13 comença amb una carpeta fixa i només s’aprova després de P19–P21. Assajar P15–P18 quan cada origen ja sigui llegible o admeti pujades. Tancar amb P23–P25 i el [banc de càrrega](benchmarking.md).

Una dependència indica quina evidència cal per a la variant examinada. Per a temporals, L3 només requereix el manifest sintètic i els fitxers locals. L1 només és necessari quan la prova depèn de l’equip, l’SSO o l’API. Per a una bústia fixa, substituir a P03, P06, P08 i P09 la selecció personal per la verificació del mandat i la identitat de la carpeta. Una denegació a un usuari de prova ha de continuar sent efectiva.

Cada execució ha de conservar versió i configuració, dades inicials, passos, resultat observat, evidència depurada, responsable, data i conclusió per variant. Classificar cada variant com a "superada", "limitada a un perfil", "fallida" o "sense evidència suficient". Una prova de denegació només es considera superada si també funciona un cas autoritzat equivalent.

## Identitat i permanència

### P01. Autenticació nativa amb Synology

Separar identitat i sessió de fitxers.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L1 i L2, clients OIDC i `SYNO.API.Auth` de prova. Sense prova prèvia. |
| Procediment | Descobrir versió i format de l’API. Fer entrada i sortida personal amb l’opció admesa de galeta o SID i SynoToken. Contrastar amb el flux OIDC privat, emissor, audiència, PKCE i subjecte. Canviar el nom d’un compte de prova i recrear-ne un d’equivalent. |
| Resultat i criteri d’èxit | Vincle inequívoc entre persona i identitat, fi de sessió comprovable i cap dret heretat per reutilització d’un nom. Identificar per separat quina credencial obre fitxers. Cap secret als registres. |
| Risc i decisió | Si l’SSO no acredita prou la identitat, provar autenticació pròpia reforçada. Si només funciona la sessió personal de fitxers, limitar-la a l’exploració interactiva. |

### P02. Autenticació multifactor

Comprovar que no es concedeix accés privat després d’un sol factor.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L2, autenticador WebAuthn i factor de recuperació de prova. Afegir L1 i P01 per a la variant federada. |
| Procediment | Comparar OTP de DSM, entrada SSO, autenticació local i repte de verificació de l’usuari. Provar retorn OIDC amb i sense acreditació del factor, cancel·lació, repte caducat, alta i retirada de factor, dispositiu perdut i recuperació. Si s’utilitza Better Auth, confirmar la denegació a cada ruta privada mentre només hi ha la sessió inicial. |
| Resultat i criteri d’èxit | Totes les accions privades es deneguen fins a acreditar els factors exigits. La recuperació no obre una sessió privilegiada per si sola. Un repte consumit no es torna a acceptar. |
| Risc i decisió | Un camp d’SSO o una extensió d’autenticació pot no cobrir tots els fluxos. Exigir comprovació central i factor propi si manca prova verificable de l’IdP. Sense MFA eficaç, no hi ha pilot. |

### P03. Reutilització de permisos

Saber quins drets efectius es poden provar per actor.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L1–L3 i P01. Preparar una matriu d’accions per grup, usuari i carpeta. |
| Procediment | Comparar navegació, lectura, baixada, compartició i creació al client natiu i a l’API amb cada persona. Contrastar `CheckPermission.write` i capacitats de Drive si són oficials. Introduir una excepció de subcarpeta i una baixa de grup. Comprovar el dret també sense SID personal. |
| Resultat i criteri d’èxit | Cap acció denegada per la política efectiva de referència es pot autoritzar. Identificar origen i frescor de cada decisió. Una denegació local addicional és admissible si queda explicada. |
| Risc i decisió | Si només es pot consultar el compte connectat, no atribuir-ne els permisos a l’autor. Excloure arrels personals persistents sense autoritat contínua verificable. |

### P04. Comptes de servei

Acreditar el mínim privilegi per funció.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L1–L3 i descoberta de P01. |
| Procediment | Verificar permisos efectius del lector, del receptor i del verificador en les arrels autoritzades i en una de control. Comprovar les restriccions de paquets, la rotació del secret i la compatibilitat amb la política corporativa de factors. |
| Resultat i criteri d’èxit | Cap administrador, accés a B o capacitat general d’esborrar originals. L’escriptor no enumera documents aliens. El verificador només pot comprovar material nou en l’àmbit aprovat. |
| Risc i decisió | Si DSM exigeix drets excessius o un inici tècnic incompatible amb la política, restringir a una bústia aïllada o retirar el servei desatès. No desactivar el segon factor del personal. |

### P05. Renovació de sessions de l’API

Recuperar sessions tècniques caducades sense duplicar operacions.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L1–L4 i P04. |
| Procediment | Deixar expirar o tancar una sessió de prova en repòs, abans de llegir, a mitja lectura i després d’enviar el cos d’una escriptura. Repetir amb quatre demandes concurrents i amb una credencial retirada. |
| Resultat i criteri d’èxit | Com a màxim un nou inici simultani per context. Revalidació abans de continuar, cap barreja de sessions i cap repetició cega d’un lliurament incert. Un permís retirat no es renova. |
| Risc i decisió | Si una entrada nova anul·la la còpia activa, serialitzar sessions per context o reduir concurrència. Si no hi ha continuïtat segura, pausar. |

### P06. Compartició després de tancar sessió

Separar permanència de l’enllaç i credencial personal.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L2 i L4 per a transferències temporals. Amb Synology, afegir L1, L3 i P03–P05. |
| Procediment | Crear un temporal, una referència d’original, una petició personal i una institucional. Tancar el panell i la sessió DSM, retirar-ne les galetes i reiniciar el connector. Tornar a accedir abans de vèncer l’enllaç, amb i sense font vigent de drets. |
| Resultat i criteri d’èxit | El temporal i la bústia amb mandat vigent continuen. L’original i la petició personal només poden continuar amb prova actual, independent de la sessió perduda. Cap contrasenya personal desada. |
| Risc i decisió | Si l’única opció és retenir indefinidament el SID o confiar en el compte tècnic, no habilitar persistència personal. |

### P07. Revocació de permisos

Mesurar detecció externa i tall intern per separat.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L2, L4, L5 i P06 local. Amb Synology, també L1, L3 i P03–P06 del perfil. Fluxos oberts i rellotges sincronitzats. |
| Procediment | Retirar el dret local, l’ACL del NAS, el grup o el compte en sèries separades. Revocar amb una lectura i una publicació pendents. Repetir perdent l’avís intern i simulant indisponibilitat de l’autoritat. |
| Resultat i criteri d’èxit | Cap obertura posterior a la decisió local ni confirmació indeguda. Mesurar p95 de tall amb avís inferior a 2 s i màxim de 15 s sense decisió nova. Separar el retard extern i els bytes en trànsit. Amb lectures simultànies, verificar que la suma de totes respecta el límit de dades posterior al tall acordat per al mandat. Restituir l’ACL no reactiva els enllaços. |
| Risc i decisió | Si no es pot limitar la detecció externa segons el termini aprovat o persisteix una exposició indeguda, retirar la modalitat afectada. El tall local no compensa la manca de visibilitat a DSM. |

## Exploració, lectura i escriptura

### P08. Exploració de carpetes autoritzades

Recórrer arbres grans sense revelar objectes aliens.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L1–L3, P01 i P03, conjunt D4. |
| Procediment | Llistar arrels i descendents, navegar amb pàgines de 50, 100 i 500, cercar i cancel·lar una cerca. Canviar drets i contingut entre pàgines. Provar carpetes d’equip, personals i virtuals només en perfils compatibles. Amb D4 separar el límit de cua del client natiu de la paginació de l’API. |
| Resultat i criteri d’èxit | Cap nom o recompte aliè. En l’arbre estable, manifest complet, sense omissions ni duplicats. Davant canvis, la llista es revalida o s’invalida. Mesurar latència i consultes. |
| Risc i decisió | Si la cerca retorna més del permès o no es pot limitar el seu cost, restringir a navegació paginada sense cerca global. |

Comprovació complementària de P08 si es considera importar enllaços. En un espai de proves tancat, crear enllaços natius de prova independents cap al mateix objecte des de File Station i Drive, sense fer-los accessibles externament. Consultar cada inventari amb el titular i amb un altre usuari. Registrar si hi ha correspondència d’ID, procedència, abast, edició, caducitat, estat trencat i retirada individual. No copiar URL ni contrasenyes a SynoTransfer. Si no es poden distingir i revocar sense afectar altres permisos, mantenir desactivats importació i sincronització. Només s’han de retirar els enllaços creats per a la prova.

### P09. Metadades i identificació de versions

Determinar la identitat que es pot fixar.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L1–L3 i P08. D1, D5 i parells de mateix nom, mida i data però contingut diferent. |
| Procediment | Consultar mida, permisos, pare, data, identificador, versió, resum, tipus i miniatura. Comparar File Station i Drive només amb el contracte vigent. Repetir després d’un canvi mínim i verificar la precisió per a mides grans. |
| Resultat i criteri d’èxit | Mides exactes, absència de filtracions i atribució documentada de cada camp. Acreditar si el proveïdor pot distingir les dues versions i obrir la que s’ha identificat. |
| Risc i decisió | Un camp ambigu no és prova d’immutabilitat. Desactivar la represa o la compartició que depengui d’aquell camp. Si una miniatura no respecta l’ACL, eliminar-la de la interfície. |

### P10. Descàrrega en flux

Verificar que la cadena no acumula el fitxer.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L3–L4, D1 i D2 per a temporals. Per a originals, també L1–L2, P04 i P08–P09. |
| Procediment | Comparar el volum propi, el motor i el proxy en temporals. Per a originals, comparar API directa, lector, motor i proxy amb B03. Limitar la velocitat del destinatari, cancel·lar la connexió i provocar una resposta d’error de sessió abans de les dades. Observar bytes, fitxers intermedis i descriptors. |
| Resultat i criteri d’èxit | Primer byte abans d’acabar la lectura d’origen, resum final exacte, RAM acotada independent de mida, cap còpia completa oculta i aturada de l’origen dins del termini validat. Mai enviar un error JSON de DSM com a fitxer. |
| Risc i decisió | Si el proveïdor prepara tota la resposta o no allibera recursos, provar l’altra API amb els mateixos drets. No habilitar el perfil massiu si incompleix el pressupost. |

### P11. HTTP Range i versió

Acreditar represa per classe d’objecte. Ja s’han comprovat els intervals de mostres petites en una altra sessió. Falta validar canvis de contingut reals, desplaçaments grans i tota la cadena fins al navegador.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L3 i L4 per a temporal, L1 i P09–P10 per a original. |
| Procediment | Comparar inici, interior, final, sufix, posició superior a 4 GiB, fora de límit i condició `If-Range` vigent o antiga. Provar tant les respostes correctes com un origen que ignora el rang. Seguir la [matriu HTTP](streaming.md). |
| Resultat i criteri d’èxit | Els 206 contenen l’interval i longitud exactes. Els rangs impossibles es tracten com a tals. Cap 200 s’afegeix a un parcial. Reunir els trams de la mateixa versió dona el SHA-256 esperat. |
| Risc i decisió | Sense prova de rang i versió, deixar d’anunciar el suport de rangs per a aquell origen. Permetre descàrrega íntegra només si P10 i P20 n’acrediten la seguretat. |

### P12. Pujada de fitxers grans al NAS

Trobar límits efectius del multipart en un destí aïllat.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L1–L4, P04 i P05, D1 i D2. |
| Procediment | Calcular la longitud amb els camps i delimitadors, enviar el fitxer com a última part, mesurar E/S, primer i últim byte, temps de resposta, visibilitat i quota. Verificar per lectura independent. Repetir amb desconnexió tardana. |
| Resultat i criteri d’èxit | Documentar màxim assajat específic per versió, cabal, tractament del parcial i integritat final. Zero truncaments acceptats o consum de memòria proporcional. Una resposta perduda no origina un altre fitxer permanent. |
| Risc i decisió | Si 100 GB passen i 500 GB no, anunciar només el perfil demostrat i mantenir desactivat el superior. No inferir el límit d’un camp o del sistema de fitxers. |

### P13. Lliurament a la carpeta específica

Resoldre la petició de Client A sense donar accés al NAS al remitent.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L1–L4, P03–P09 i P12. Aprovació condicionada a P19–P21. |
| Procediment | Seleccionar la carpeta de L3. Fixar-la, crear dues aportacions, canviar el valor per defecte i provar aportacions amb i sense subcarpeta. Assajar també una ordre amb un camp de destinació no admès. Preparar en àrea restringida, verificar, fer visible i consultar el destí final. Fer vèncer la petició. Repetir amb el servei d’anàlisi indisponible i un resultat de límit superat. |
| Resultat i criteri d’èxit | Cada element apareix una sola vegada, íntegre, a la carpeta prevista. Cap parcial visible a Drive, redirecció de ruta, lectura de contingut previ o informació de l’altre remitent. Els documents confirmats continuen al NAS quan l’enllaç venç. Si l’anàlisi és obligatòria, cap fitxer sense cobertura completa arriba a la carpeta final. |
| Risc i decisió | Sense publicació exclusiva i drets revalidables, excloure la destinació específica. Provar independentment la bústia institucional. No canviar el destí de recepcions ja iniciades. |

Si s’ha confirmat el contracte de [peticions de Drive 4](synology-api.md), fer una segona passada de P12 i P13 amb una petició nativa creada per un titular sense privilegis d’administració. No fer visible l’enllaç fora de la xarxa aïllada.

| Variant de Drive | Evidència necessària |
|---|---|
| Dret d’ús | Identificar qui crea la petició, qui pot pujar-hi i qui pot consultar l’estat sense conservar contrasenya personal. Tancar la sessió personal. Retirar el dret del titular i el de crear peticions en proves separades. Mesurar detecció, denegació d’inicis i interrupció de còpies. |
| Destí i tancament | Comparar el destí abans i després d’una edició al portal. Tancar i reobrir la petició nativa mantenint revocada la de SynoTransfer. Si hi ha una URL que permet aportar fitxers al marge de l’autorització de SynoTransfer, rebutjar aquesta via. |
| Mida i procedència | Separar portal, API de peticions i pujada autenticada. Contrastar el llindar documentat de 250 GB amb el contracte de cada via. Mesurar quotes amb una IP compartida i registrar com es compten reintents i carpetes. Fer D2 només on s’admeti. |
| Integritat i privacitat | Repetir P19, P20 i P23. Verificar mecanisme de rebut, absència de parcials visibles i persistència dels lliurats en retirar la petició. Revisar també correus automàtics de Drive per descartar avisos duplicats o amb enllaços interns. |

Si no hi ha accés al contracte oficial, marcar **sense evidència** aquesta variant. La via de recepció pròpia es valora igualment amb les seves proves i només en arrels autoritzades.

### P14. Pujades recuperables

Comprovar la posició durable de tus i la integració Uppy.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L3–L4, sense dependència de DSM. D1, D2 i D5. |
| Procediment | Crear amb longitud coneguda, interrompre un PATCH, perdre la resposta d’un altre, obrir dues pestanyes i reprendre amb HEAD. Repetir amb fragment curt, resum incorrecte, fitxer buit i nova selecció amb el mateix nom i mida però prefix diferent. Provar la combinació de versions exacta del client i tusd. Simular una última lectura amb bytes i error alhora i comprovar que el [registre de confirmacions](transfer-engine.md) impedeix la publicació. |
| Resultat i criteri d’èxit | Un sol recurs i escriptor, posició monòtona confirmada, cap progrés per fragment invàlid, màxim un tros en vol repetit per tall, cap barreja, SHA-256 final correcte. Després de la reselecció es valida tot el prefix. |
| Risc i decisió | Si Uppy no pot vincular el resum al tros enviat, provar el client tus directament. Si l’adaptador no garanteix persistència i exclusió, bloquejar l’elecció del motor. |

## Cues, recursos i consistència

### P15. Cua de pujades

Mantenir el navegador operatiu amb milers d’elements.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L3–L4 i P14, D3 i D4, dos titulars i diverses pestanyes. |
| Procediment | Enumerar per lots, començar amb dues pujades, pausar i reprendre un fitxer i tot el grup, cancel·lar una part i provocar saturació transitòria. Repetir només els errors. |
| Resultat i criteri d’èxit | Cap límit d’admissió superat. Les cues aptes progressen quan arriba el torn. El nombre d’objectes i peticions simultànies es manté acotat. Els fitxers complets no es tornen a enviar. Verificar comptadors i espera a B06–B07. |
| Risc i decisió | Si l’enumeració o els resums bloquegen la pàgina, reduir finestra, carregar per etapes i traslladar càlcul a un fil de treball. Si les pestanyes multipliquen el límit, corregir l’admissió al servidor. |

### P16. Cua de baixades

Saber què es pot gestionar des d’una pàgina web.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L3–L4, P10 i P11 segons l’origen, navegadors reals i client de protocol. |
| Procediment | Baixar un fitxer i una selecció D4 amb inici individual, torns seqüencials i dues connexions. Provar restriccions del navegador, cancel·lació, rangs parcialment solapats i exhauriment de l’últim ús. |
| Resultat i criteri d’èxit | Zero baixades no sol·licitades, un ús per intent autoritzat, intervals únics ben comptats i estat desconegut quan no hi ha evidència. Un client lent no ocupa totes les places. |
| Risc i decisió | Si el gestor natiu no permet observar ni governar el lot, oferir fitxers individuals o ZIP. Reservar la baixada desatesa fiable per al client natiu. |

### P17. Concurrència

Fixar places per a cada combinació de maquinari.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L2–L4, perfils de B01 i B06. P10 i P16 per a lectura, P14 i P15 per a pujada. Amb Synology, afegir L1 i P12 per a lliuraments. |
| Procediment | Augmentar esglaonadament fluxos de lectura, escriptura i càrrega combinada. Afegir client lent, consulta de control i revocació. Comparar límits fixos amb reducció adaptativa i recuperació gradual. |
| Resultat i criteri d’èxit | Identificar l’últim esglaó estable abans de vulnerar els pressupostos de servei, memòria, disc, descriptors o revocació. Cap creixement indefinit ni cua apta ignorada. Repetir a càrrega sostinguda. |
| Risc i decisió | Si afegir fluxos redueix el cabal útil o perjudica Drive, seleccionar l’esglaó anterior. Si ni un sol flux és estable, separar càrrega o descartar l’equip per a aquest perfil. |

### P18. ZIP en flux

Acreditar arxius grans i jerarquia coherent.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L3–L4, P10 quan hi hagi originals, D1, D3 i D5, dos lectors ZIP64 independents. |
| Procediment | Generar amb emmagatzematge sense compressió i amb Deflate, comprovar entrades grans, directoris, noms i 1 TB. Tallar una font i revocar un permís a mig arxiu. Comparar amb ZIP preparat de temporals. |
| Resultat i criteri d’èxit | Extracció i resums correctes per a totes les entrades, sense sortida de l’arrel ni entrades absents en un ZIP declarat complet. Mesurar RAM per nombre de fitxers. Una font fallida invalida el resultat i allibera recursos. |
| Risc i decisió | Prioritzar mode sense compressió per a mitjans ja comprimits si B08 ho confirma. No prometre represa del ZIP en directe. Limitar els lectors i perfils compatibles segons resultats. |

### P19. Conflictes de nom

Acreditar creació exclusiva al punt d’escriptura i publicació.

**Evidència parcial.** El perfil amb carpeta comuna no supera el criteri. En una prova simultània el servei va indicar dos èxits i només va quedar una entrada. Amb carpetes separades i el mateix nom s’han confirmat dos continguts independents en una sessió posterior. Falta comprovar la reserva de la subcarpeta, la publicació definitiva, la normalització de noms i la competència amb altres comptes i aplicacions.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L1–L4, P04 i P12, dos autors i fitxer de control amb resum previ. |
| Procediment | Fer coincidir dues recepcions al mateix nom, variants normalitzades, majúscules i noms just per sota, al límit i per sobre de la capacitat de cada tipus de carpeta. Comparar omissió de `overwrite` a File Station amb la política documentada de la versió. Provar la fase de trasllat separadament i un reintent després de perdre la resposta. |
| Resultat i criteri d’èxit | Mateixa identitat i resum a l’original, conflicte explícit o creació única separada i cap fals èxit per un element saltat. El públic no rep informació sobre els noms previs. |
| Risc i decisió | Si no hi ha exclusió en una carpeta compartida, exigir subcarpeta nova exclusiva i verificar també la seva creació. Si falla, no habilitar el lliurament automàtic. |

### P20. Fitxers moguts, eliminats o substituïts

Acreditar que la referència no segueix una ruta reutilitzada.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L1–L4, P03 i P08–P09, fitxer de control, versions diferents i dues arrels. Per a lectura afegir P10–P11. Per a recepció, P12. |
| Procediment | Canviar, moure, reanomenar i eliminar un element compartit. Reutilitzar-ne el nom i, en un altre cas, canviar el directori entre validació i obertura. Repetir entre rangs, durant la lectura i amb la carpeta de recepció abans de publicar. Incloure un enllaç simbòlic de laboratori si el sistema ho admet. |
| Resultat i criteri d’èxit | Cap byte d’una versió diferent i cap escriptura fora de la carpeta autoritzada. El titular rep un avís intern, el destinatari un estat neutre. Retirar l’enllaç no modifica l’original. |
| Risc i decisió | Si la comprovació i l’obertura no es poden lligar, limitar a arbres immutables amb garanties demostrades o retirar la modalitat. Una prova sense cursa observada no demostra atomicitat de l’API. |

## Aïllament i recuperació

### P21. Entorn públic i privat

Verificar les fronteres fins i tot si el frontal deixa d’aplicar controls.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L2, L4 i P02 amb serveis de prova. Per al perfil NAS, afegir L1 i P03–P04. Repetir amb la topologia final i l’inventari de comunicacions autoritzades. |
| Procediment | Revisar ports publicats, permisos efectius del sistema i de la base, identitats mútues, muntatges, rutes i polítiques del proxy. Proves de contracte positives i negatives amb cada identitat de servei. Comparar dues aportacions i verificar l’aïllament de galetes, CORS i CSRF amb el mateix navegador. Verificar que la ruta privada opcional del connector només accepta el repte del compte fixat i que està tancada per defecte. |
| Resultat i criteri d’èxit | Cap accés de frontal a DSM, panell, connectors, base o volums de contingut. El motor només pot demanar l’operació autoritzada i no rep rutes ni SID. Cap accés creuat entre remitents. Els ports i noms de servidor desconeguts no porten a DSM. |
| Risc i decisió | Si el contenidor públic té accés de xarxa més ampli del previst, corregir la separació o traslladar l’entrada fora del NAS. No publicar fins a repetir la prova completa. |

### P22. Xifratge i secrets

Provar protecció de trànsit, disc, còpies i recuperació de claus.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L4 i L5, credencials sintètiques identificables i inventari de suports. L1 per a certificats, sessions i xifratge del NAS. |
| Procediment | Verificar rebuig de certificats no vàlids, accés mínim als secrets i absència de marques de prova en registres, imatges, traces i bolcats no autoritzats. En la vinculació de prova i en una segona entrada, revisar només la presència de testimonis d’OIDC a la base, galetes, traces i còpies, sense imprimir-ne el valor. Rotar claus i credencials. Restaurar una còpia anterior a la rotació amb i sense la clau corresponent. |
| Resultat i criteri d’èxit | El sistema s’atura de manera controlada quan falta una clau o falla TLS. La restauració autoritzada recupera exactament les dades de mostra i denega els drets revocats. Cap secret en clar en una ubicació no aprovada. Cap testimoni del proveïdor persistent quan només se’n demana la identitat. |
| Risc i decisió | Si la recuperació depèn del mateix NAS destruït o d’un únic operador, corregir la custòdia. Si el xifratge exhaureix recursos, redimensionar sense retirar la protecció. |

### P23. Interrupcions i reconciliació

Cobrir cada finestra entre disc, control i NAS.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L2–L5 i [matriu de recuperació](recovery-and-resumability.md). P14 per a pujada, P10–P11 per a baixada. En recepció, afegir L1, P12–P13 i P19. |
| Procediment | Tallar la xarxa, canviar d’IP, recarregar, tancar el navegador, reiniciar l’ordinador i retirar el permís local. Simular error d’escriptura, quota exhaurida, falta de base, pèrdua d’avís i resposta de DSM perduda. Preparar un orfe propi i un registre sense fitxer. Provar un reinici de l’equip de laboratori. |
| Resultat i criteri d’èxit | Cada element queda complet, recuperable, explícitament fallit o immobilitzat per revisió. Zero ús duplicat, fals èxit o supressió d’originals. Amb disc sa es conserva tot el progrés confirmat. Sense la font disponible, es demana selecció. |
| Risc i decisió | Una posició que retrocedeix, una entrega repetida o una neteja errònia aturen la publicació. Distingir indisponibilitat transitòria de pèrdua de volum i aplicar el pla de còpies. |

### P24. Renovació durant transferències prolongades

Separar les durades de sessió i operació.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L2–L4, P06–P07 locals, D3 i client lent. P14 per a pujades. Amb Synology, també L1 i P05–P07 del perfil. |
| Procediment | Superar els límits d’inactivitat i absoluts del panell, de sessió pública i de l’autorització de 24 h amb progrés real. Repetir amb revocació, caducitat abans del torn, marge opcional, renovació concurrent i desconnexió de l’autoritat. Un assaig ha de durar més de 24 h reals. |
| Resultat i criteri d’èxit | Les operacions aprovades es renoven sense obrir funcions de panell. Cap ampliació indefinida per consultes, reinici o gràcia repetida. Denegació en vèncer el termini definitiu i represa limitada a la mateixa versió quan pertoqui. |
| Risc i decisió | Si una galeta interactiva continua sent imprescindible per a cada PATCH, corregir el mecanisme de continuació abans d’assumir transferències de dies. |

### P25. Reinici de contenidors

Acreditar persistència i exclusió després d’una caiguda.

| Aspecte | Especificació de la prova |
|---|---|
| Requisits i dependències | L4–L5, P14 i P22. Amb Synology, afegir L1, P12 i P23. |
| Procediment | Reiniciar separadament proxy, motor, control, connector, treballador i PostgreSQL de prova. Interrompre entre dades i registre, registre i resposta, canvi de nom i confirmació, recepció i rebut, i abans de confirmar una feina. Repetir un reinici del conjunt i una reversió amb esquema compatible. |
| Resultat i criteri d’èxit | Un sol escriptor i una sola transició efectiva per generació. Les reserves antigues deixen de ser vàlides, els temporals es reconcilien i cap procés antic pot publicar. Mesurar temps fins al primer HEAD correcte i fins a recuperar la cua amb els [objectius de restauració](deployment.md). |
| Risc i decisió | Si el sistema accepta ordres amb muntatge buit, reobre permisos o no identifica un efecte ja executat, aturar el desplegament i revisar persistència i recuperació. |

## Proves necessàries per funció

| Funció | Proves determinants, a més de les comunes |
|---|---|
| Base comuna | Identitat i MFA P01–P02 o alternativa pròpia validada, revocació local P07, concurrència P17, aïllament i recuperació P21–P25. |
| Temporals | P10–P11 sobre l’espai propi, P14–P16 i P18 si s’ofereix ZIP. Cap dependència del dret de lectura d’originals. |
| Bústia institucional | P03–P07 per al mandat de la bústia, P08–P09 de la destinació, P12–P15, P19–P20 i verificació de lectura acotada. |
| Petició específica | Tot el perfil de recepció i prova personal de drets després de tancar sessió i abans de publicar. No és suficient que passi la bústia. |
| Originals | P03–P11, P16 i P20. Si només falla Range, estudiar la descàrrega íntegra amb límits comunicats. Si falla la identitat o l’autorització, no publicar. |

Per a cada funció aprovada cal afegir els [perfils de rendiment](benchmarking.md), la revisió independent de seguretat i la validació final de la [fase 9](development-plan.md).
