# Pla de proves de rendiment i càrrega

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

**Estat**. Protocol proposat. No s’ha executat cap càrrega, no s’ha mesurat el NAS de producció i no hi ha resultats de velocitat. L’objectiu és decidir per a quines mides, connexions i concurrències es pot obrir el servei sense degradar l’activitat corporativa.

## Muntatge reproduïble

1. Laboratori privat amb DSM, Drive, File Station, volums i versions representatives. Comptes específics amb drets limitats, dades sintètiques, còpia de recuperació i límits d’aturada. Aïllar també el correu. Cap port exposat a internet. Si l’equip difereix del definitiu, no traslladar-hi directament els resultats.
2. Generadors en altres màquines amb CPU, disc i xarxa suficients per superar el cabal esperat. Comprovar-ho abans. Sincronitzar rellotges, usar temps monotònic per a durades i identificador de prova compartit. Mesurar també el generador, el navegador i la passarel·la de xarxa.
3. Identificar model, CPU, RAM, interfícies, sistema de fitxers, RAID, xifratge, versions de paquets, proteccions, instantànies, antivirus, indexació, tasques concurrents, configuració TLS, imatges per digest i límits efectius. Guardar política de permisos i opcions de prova sense secrets.
4. Utilitzar dades reals quant a longitud, escriptura i lectura, amb manifest de mides i SHA-256 independent. Fer servir dades sintètiques poc compressibles per als volums grans i una barreja separada de text i formats comprimits. Verificar que la reserva física i la lectura no queden falsejades per fitxers dispersos, zeros, compressió o deduplicació.
5. Escalfar amb una operació curta exclosa i separar sèries amb dades noves i repetides. Per mesurar lectures sense benefici de memòria cau, alternar conjunts més grans que la RAM i observar E/S real. No buidar la memòria cau global de DSM. Intercalar parelles A/B i B/A, descansar fins al mateix estat de càrrega i conservar també les fallades.

### Conjunts

| ID | Contingut | Què posa a prova |
|---|---|---|
| D1 | 1 × 100.000.000.000 bytes | Cost sostingut, estabilitat de RAM, TLS i rangs. |
| D2 | 1 × 500.000.000.000 bytes | Durada, límits d’una sola operació, suficiència d’espai i tall tardà. |
| D3 | 200 × 5.000.000.000 bytes, 1 TB decimal | Repartiment, finalització simultània, cua, ocupació i ZIP64. |
| D4 | 10.000 elements repartits en 100 carpetes. 1.000 buits, 6.000 de 4 KiB, 2.500 de 64 KiB i 500 d’1 MiB. | Metadades, reserves, creació, sincronització, fitxers per segon i interacció de la pàgina. |
| D5 | Entrades de frontera, noms multilingües, mateix nom en carpetes diferents, mides a banda i banda de 4 GiB i de cada fragment. Mostra de més de 65.535 entrades petites per al ZIP. | Comptadors, ZIP64, col·lisions, validació i cost del directori central. |

### Eines i funció

| Eina | Ús previst | Precaució |
|---|---|---|
| [iperf3](https://software.es.net/iperf/invoking.html) i [netem](https://man7.org/linux/man-pages/man8/tc-netem.8.html) | Cabal de xarxa en tots dos sentits, un flux i diversos. Retard, variació, pèrdua i talls al pont privat de proves. | Actuar només a la xarxa del laboratori. Mesurar RTT resultant i no sumar el mateix retard dues vegades. |
| [fio](https://fio.readthedocs.io/en/latest/fio_doc.html) | Lectura, escriptura i mescla, blocs seqüencials grans i metadades simulades amb blocs petits, profunditat 1 i diverses, amb i sense sincronització. | Únicament fitxers temporals identificats en espai de proves reservat, mai dispositius crus ni carpetes corporatives. Separar memòria cau i E/S efectiva. |
| [curl](https://curl.se/docs/manpage.html) i client de protocol en flux | Referència HTTP, multipart de File Station des de fitxer, rangs, capçaleres i temps. Client tus que processa un tros cada vegada. | No usar opcions que materialitzin el fitxer sencer en RAM. Verificar el resum de sortida i els errors JSON de DSM, també amb HTTP 200. |
| [k6](https://grafana.com/docs/k6/latest/using-k6/thresholds/) | Càrrega de control, bescanvis, reserves, estat i llindars de regressió. Avaluar el [lector eficient de fitxers](https://grafana.com/docs/k6/latest/javascript-api/k6-experimental/fs/) per a PATCH acotats. | Llegir eficientment no prova que la biblioteca HTTP emeti un cos enorme sense acumular-lo. Mesurar ús per usuari virtual. |
| [Locust](https://docs.locust.io/en/stable/writing-a-locustfile.html) | Alternativa per simular cicles d’usuari, espera, pausa, renovació i reintents en múltiples processos. | Controlar el tractament dels cossos de resposta i la CPU del generador. |
| [Artillery](https://www.artillery.io/docs/reference/engines/http) | Alternativa amb escenaris HTTP i formularis des de fitxer per a equips TypeScript. | Verificar memòria i `Content-Length` abans d’usar-lo per a multipart grans. |
| Navegadors i eines de sistema | Mesurar l’experiència amb Chrome, Edge, Firefox, Safari i mòbils reals. Comptadors de contenidors, DSM, discs, descriptors, xarxa i processos. | Les proves de protocol no cobreixen suspensió, disc local, gestos, permisos ni bloqueig de baixades múltiples. |

Tria mínima per al laboratori. Utilitzar iperf3 i fio per calibrar, curl i client tus per a dades, un navegador real i k6 per al control. Locust i Artillery serveixen per substituir una peça si l’equip ja en domina una. No cal instal·lar-los tots.

## Matriu d’execució

| ID | Prova | Variants i resultat a conservar |
|---|---|---|
| B01 | Sostre físic | Xarxa local, WAN emulada i disc. Lectura, escriptura, mescla, sincronització, un flux i diversos. CPU de base i servei habitual simulat. |
| B02 | Referència Synology | Baixar i pujar D1–D4 per l’API directa a la xarxa privada i per la interfície nativa quan sigui comparable. Comparar File Station i Drive per separat. Si la interfície limita la cua a [1.000 fitxers](synology-api.md), dividir-hi D4 i publicar tant el cost per lot com el total. Capturar el moment de resposta i la integritat final. |
| B03 | Cost de cada salt | D1 i D2 en lectura. Per als originals, API directa, lector sol i lector amb motor. Per als temporals, lectura seqüencial del volum i servei del motor. Afegir Nginx i finalment el navegador. Mantenir dades i proteccions comparables. Comparar connexions, CPU, primer byte, cabal i memòria de cada procés. |
| B04 | Recepció | D1–D3. Multipart directe a l’API, tus fins al temporal, finalització, lliurament local i verificació de tornada. Mesurar per tram i fins al rebut. Registrar treball addicional inevitable. |
| B05 | Fragments i transport | Trossos d’1, 4, 8, 32 i 64 MiB compatibles amb el perfil. Búfers de 64, 256 i 1.024 KiB, HTTP/1.1 i HTTP/2. Cost de resums, TLS, xifratge de disc i contenidors en assaigs separats i protegits. |
| B06 | Concurrència i equitat | 1, 2, 4 i, si hi ha marge, 8 fluxos. Pujades, baixades i mescla 1+1 i 2+2. Afegir un remitent lent i un lot petit mentre treballa D3. Comparar límit fix i adaptatiu. |
| B07 | Molts fitxers | D4 i D5. Temps fins a la primera fila, selecció, obertures/s, consultes per pàgina, espera per torn, cua persistent, final de lot i RAM del navegador. |
| B08 | ZIP | D1, D3 i D5. Directe o preparat, sense compressió o Deflate. Mesurar bytes, CPU, temps de preparació i màxim de disc. Extreure en dos clients independents i confrontar manifest. |
| B09 | Xarxa difícil | LAN i perfils emulats de 300, 100, 20 i 2 Mbit/s, RTT total de 10, 50, 150 i 300 ms, pèrdua de 0, 0,1 i 1 %, variació i canvi de xarxa. Aïllar una variable abans de combinar el cas lent i inestable. |
| B10 | Interrupcions i sessions | Talls al 10, 50 i 98 %, abans i després d’una confirmació. Interrupció de DSM, reinici de cada contenidor, expiració de galeta, permís i SID, revocació amb avís i sense. Comptar bytes retransmesos i mesurar el temps de recuperació. |
| B11 | Saturació i errors parcials | Esgotar una quota artificial, alentir el disc de proves, indisponibilitat de la base, cua o servei de verificació. Provar l’omissió per límit de mida i el pic de RAM de l’antivirus en actualitzar signatures. Una versió substituïda, un conflicte i un error definitiu dins de D3. |
| B12 | Resistència i regressió | 24–72 h mixtes i almenys un D3 complet de més de 24 h a cabal limitat, amb renovacions reals. Tornar a repòs i mesurar residus, memòria, descriptors, feines, temporals i saldo. |

No cal combinar totes les mides amb totes les fallades. Començar per B01, B02 i un cas curt de cada camí. Triar paràmetres amb D1. Confirmar-los amb D2 i D3 reals i D4 amb concurrència. Repetir almenys un tall tardà a D2 i una renovació a D3. L’acceleració de rellotges en proves de lògica no substitueix els assaigs de durada real. A 20 Mbit/s, B12 amb D3 supera quatre dies. Planificar torns i espai de laboratori d’acord amb el [càlcul de temps](performance.md).

### Reserva del laboratori

Per a una configuració finalista, tres parelles de D2 i tres de D3 mouen almenys `3 × 2 × (500 GB + 1.000 GB) = 9 TB` en **un sentit**, sense comptar reintents, comprovacions ni altres sèries. A 1 Gbit/s això ocupa com a mínim 20 hores de xarxa si els recorreguts són consecutius. A 100 Mbit/s, 200 hores. Si es mesuren pujada i baixada per separat, dobla el volum. No cal reservar 9 TB alhora si es reutilitza l’espai de prova de manera controlada després de cada verificació.

Per comprovar una renovació real de 24 h sense ocupar el laboratori una setmana, un D3 sencer a 80 Mbit/s sostinguts necessita almenys 27 h 46 min 40 s. Confirmar que el client conserva progrés durant tot l’assaig. Comptar a part els talls deliberats i el temps de verificació. El calendari de [F0 i F9](development-plan.md) ha de distingir hores de màquina i dedicació de l’equip.

### Comparació amb les peticions de Drive

A B02 i B04 separar la pujada autenticada de l’API de peticions i del portal natiu. Segons els [límits del portal de Drive](synology-api.md), D2 supera el màxim de 250 GB. Marcar aquesta cel·la com a "no admesa". Comparar D3 com a fitxers individuals amb la mateixa estructura quan es pugui, i indicar si canvia la selecció. Registrar consum horari acumulat per IP, sense alterar l’origen per evitar quotes. Si la referència no admet el conjunt, no assignar-li cabal zero ni calcular una pèrdua percentual. Informar del temps i cabal absoluts de les vies compatibles.

## Càlcul de la sobrecàrrega acceptable

Comparar la mateixa operació, direcció, volum, configuració de transport, xarxa, versió i càrrega del NAS. Per al camí WAN, interposar la mateixa emulació entre client i servei de referència sense publicar DSM. Separar la comparació contra l’API, que aïlla la integració, de la comparació contra la interfície nativa, que descriu l’experiència.

- `G = bytes únics vàlids / temps transcorregut`. Calcular el cabal útil del cos, des de l’inici de l’operació i fins al rebut quan correspongui. Publicar també bytes bruts, temps de cua, primer byte, pauses, comprovació i reintents. No eliminar els errors de l’informe.
- `Pèrdua de cabal = 1 − G_SynoTransfer / G_natiu`. `Temps afegit = T_SynoTransfer − T_natiu`. Una pèrdua del 10 % de cabal implicaria un augment aproximat de l’11,1 % del temps per al mateix volum. Són magnituds diferents.
- En recepció, separar el cost del protocol de la segona escriptura, l’anàlisi i la lectura de comprovació. Comparar també amb una referència funcional que faci les mateixes passades de seguretat. Presentar sempre el cost total respecte a la pujada nativa simple.
- Establir primer amb operacions un termini màxim `T_max` per volum i classe i un límit de degradació admissible per a les operacions natives concurrents. Per a cada cas, estimar el temps inevitable `T_fix` fora del cos i calcular `G_min = V / (T_max − T_fix)`. Si el denominador no és positiu o la referència no arriba al mínim, renegociar el perfil o canviar la infraestructura.

**Llindar de decisió proposat**. Mesurar la variació natural en parelles natiu/natiu consecutives. Per a un trajecte equivalent sense etapes afegides, l’objectiu és que la penalització no superi el menor valor entre la variació mesurada i el marge de negoci `1 − G_min / G_natiu`. Per a una protecció amb cost demostrable, afegir al pressupost tècnic només la pèrdua aïllada d’aquesta protecció, sense excedir mai el marge de negoci. No sumar percentatges de diverses etapes. Mesurar la combinació o calcular sobre temps. Si les referències són inestables, caracteritzar la interferència i repetir. Una variació alta no justifica per si sola aprovar una regressió.

Exemple hipotètic sense etapes addicionals. Si la referència dona 100 MB/s, calen 500 GB en 6.000 s i la variació de referència és de 3 punts percentuals, el mínim de negoci és 83,33 MB/s. El marge de negoci és del 16,67 %, però per al trajecte equivalent s’exigiria conservar com a mínim 97 MB/s. Cap d’aquests valors es fixa per al NAS real.

### Mostra i confiança

Fer almenys deu parelles curtes representatives per caracteritzar el soroll i cinc parelles per variant finalista si el cost ho permet. Per a D2 i D3 començar amb tres parelles completes per configuració final. Alternar l’ordre, conservar els valors individuals i ampliar la mostra quan la dispersió impedeixi decidir. Registrar la mediana de la pèrdua aparellada i el percentil 90 de les diferències absolutes relatives natiu/natiu com a estimació inicial del soroll. No presentar un p99 de tres execucions.

Calcular un interval del 95 % per a la pèrdua mediana mitjançant remostratge de parelles independents per bloc de càrrega. Amb molt poques observacions, tractar el resultat com a exploratori, conservar els extrems i repetir fins que es pugui decidir. No comptar fragments d’una mateixa pujada com a rèpliques independents. Aprovar quan l’extrem superior queda sota el límit acordat, es compleix el termini i no falla cap garantia. Si el travessa, queda pendent. Si l’extrem inferior el supera, investigar el primer tram que perd rendiment.

## Criteris que poden aturar el pilot

| Àmbit | Condició mesurable inicial |
|---|---|
| Integritat | Igualtat exacta de mida, estructura i SHA-256 per a tots els fitxers completats. Zero èxits falsos, barreges de versions, sobreescriptures o efectes permanents duplicats. |
| Represa | Cap pèrdua d’un fragment confirmat amb disc sa. En un únic tall, repetir com a màxim el fragment en vol per pujada quan la font és la mateixa. Informar separadament de la repetició local a DSM. |
| Seguretat | Cap nova obertura després de la revocació local confirmada. Amb senyal, p95 de tall inferior a 2 s en una sèrie suficient, per exemple 100 talls curts. Sense avís, cap còpia activa més enllà de 15 s sense decisió nova. Mesurar bytes posteriors a la decisió al motor, al proxy i al client. Verificar el [límit de bytes](session-management.md) per mandat amb diversos fluxos quan el perfil ho exigeixi. |
| Disponibilitat | Zero processos eliminats per manca de memòria, errors per falta de descriptors o escriptures fora de quota. L’operació nativa de control ha de continuar dins del termini pactat. Aturar la prova si el marge reservat a DSM està en risc. |
| Memòria i descriptors | Al mateix nombre de fluxos, D2 no ha de mostrar creixement proporcional als bytes respecte de D1. Mesurar pendent després d’escalfar, pic i retorn a la banda de repòs després de tres cicles. Explicar qualsevol increment sostingut o descriptor sense propietari. |
| Equitat | Amb places disponibles i usuaris equivalents, cada cua apta obté torn com a màxim a la ronda següent. Mesurar màxima espera, cabal per titular i temps d’un lot curt amb càrrega. Si les places estan ocupades per fluxos no interrompibles, registrar l’espera fins al primer alliberament. |
| Recuperació | Després de la reserva de 90 s més l’interval real del supervisor, cada feina abandonada té responsable nou o incidència oberta. Cap feina duplicada modifica un rebut confirmat. |
| Final de lot | D3 i D4 acaben amb tots els elements esperats o un resultat parcial explícit a B11. Després de la neteja programada, zero parcials sense responsable, reserves pendents injustificades o drets caducats encara vigents. |

## Registre i regressions

Per execució, guardar manifest de l’entorn, versió, parella, sèrie, errors depurats i mostres de recursos cada 1–5 s en una ubicació privada. Distingir mètriques del client, proxy, motor, API i disc. Aquest és el model de resum, buit fins a l’assaig.

| Prova i conjunt | Configuració | Natiu MB/s | SynoTransfer MB/s | Pèrdua i interval | Temps fins al rebut | CPU s/GiB i RAM màxima | Disc i descriptors màxims | Integritat i errors | Decisió |
|---|---|---:|---:|---|---|---|---|---|---|
| B04, D2 | Per mesurar |  |  |  |  |  |  |  | Pendent |

Per canvi de codi, prova funcional curta amb fragments, rangs i cua. Per versió candidata, repetir els perfils de referència en maquinari estable contra la versió anterior i la referència nativa. Repetir els volums grans si canvien motor, proxy, disc, xifratge, DSM o límits, i sempre abans del primer ús públic d’aquell perfil. Conservar les sèries i el motiu de cada nou pressupost. Una regressió d’integritat, revocació o aïllament bloqueja la versió encara que millori el cabal.
