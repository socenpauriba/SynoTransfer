# Model d’amenaces i requisits de seguretat

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

La decisió més sensible és quina autoritat conserva SynoTransfer quan la persona que ha creat un enllaç ja ha sortit del panell. Un compte de servei amb lectura de tot el NAS convertiria una errada d’autorització en una exposició corporativa. L’abast efectiu de cada compte forma part dels criteris d’acceptació.

## Actius i límits de confiança

Protegir el contingut permanent, els parcials, l’existència i els noms dels projectes, les regles d’accés, les credencials i la disponibilitat de Drive i File Station. Cal preservar també les proves de qui ha ordenat i confirmat una recepció. Els actors inclouen un remitent desconegut, un destinatari que reenvia un enllaç, personal amb permisos parcials, un compte compromès, un servei vulnerat i una persona amb accés a còpies.

| Límit | Què passa si falla | Barrera independent i risc que queda |
|---|---|---|
| Internet → frontal estàtic | El frontal pot observar futurs secrets d’enllaç o canviar la pàgina. | Sense credencials de DSM, dades muntades, rutes privades o accés a la base. Els enllaços exposats requereixen rotació i avís. |
| Frontal → motor | Un motor compromès pot afectar els temporals muntats i els permisos que hi circulen. | El lector comprova l’operació amb el control. L’escriptor no accepta ordres del motor. Restringir arrels i separar físicament temporals si l’impacte és massa alt. |
| Navegador privat → panell | Una sessió robada pot actuar com l’usuari. | Xarxa privada, segon factor, autenticació recent per a canvis sensibles, concessió de dades separada, límits i revocació per dispositiu. |
| Serveis → control | Una ordre amb identitat de servei però sense actor o objecte autoritzat pot intentar aprofitar els permisos del connector. | Verificar servei, audiència, operació, titular, recurs, revisió, termini i dret vigent. El control compromès és crític. Les ACL dels comptes limiten el dany. |
| Connector → API de Synology | Filtració d’una sessió tècnica o confusió d’identitat. | Sessions i comptes separats per ús i arrel, sense administració ni altres serveis. Tall de xarxa, rotació i auditoria externa. |
| Contenidor → amfitrió | Si l’atac arriba a l’amfitrió, pot accedir a dades, claus en ús i còpies connectades. | Pedaços, límits, cap sòcol Docker ni privilegis, còpia externa aïllada. Un NAS únic comparteix nucli i avaries. Si aquest risc és inacceptable, separar l’entrada en una màquina diferent. |
| Correus, registres i còpies | Un proveïdor o una restauració antiga pot exposar secrets o reactivar drets retirats. | Minimització, xifratge, accés reduït i restauració tancada. El correu amb un enllaç continua sent una còpia del secret. |

La [topologia](architecture.md) i la [matriu de xarxa](deployment.md) són part del model. Un filtre del frontal es considera prescindible durant les proves d’autorització interna. Un subdomini o una xarxa Docker per si sols no validen una operació.

## Requisits obligatoris abans d’obrir al públic

| Risc | Control exigible | Comprovació en un entorn aïllat |
|---|---|---|
| Accés a objectes aliens, IDOR o BOLA | Autoritzar cada objecte i cada funció, inclosos HEAD, rangs, miniatures, SSE, còpies de configuració i exportacions. Consultar dins l’àmbit autoritzat. Camps de resposta explícits. | Dues persones amb permisos oposats, dues aportacions al mateix enllaç i una baixa durant la lectura. Cap byte, nom, total o resultat aliè. |
| Abús de funcions internes | Contractes separats, denegació per defecte, identitat de servei autenticada i revisió de mandat. El motor no tria ruta, host, compte, API de DSM ni destí. | Una identitat de frontal no pot explorar, crear ordres internes, publicar, consultar la base o iniciar cap acció administrativa. P21. |
| Drets antics, substitució i curses | Comprovar versió, arrel i ACL vigent en obrir i abans de publicar. Un sol escriptor, camps d’estat protegits i canvi de generació. | Modificació simultània autoritzada de la carpeta de prova. Si no es pot garantir la identitat entre comprovació i ús, excloure l’arrel. P03, P07, P19 i P20. |
| Enumeració, ús abusiu i robatori d’enllaç | [Enllaços opacs](permissions.md), errors públics uniformes, quotes transaccionals, reptes i límits per origen, compte i recurs. | Càrrega de previsualització sense consum. Dos accessos legítims a l’última plaça només en reserven una. La rotació talla la sessió antiga. |
| Força bruta i recuperació feble | [MFA obligatori](authentication.md), espera creixent, protecció de codis i rotació de sessió. No delegar l’únic límit a l’IP compartida del connector. | Verificar també recuperació, alta de dispositiu, canvi de factor, OIDC i accés administratiu. Cap camí sense factor. |
| CSRF i confusió entre orígens | Galetes `__Host-` independents, `Origin` exacte, protecció CSRF associada a sessió en accions amb efecte, cap mutació de domini per GET. CORS tancat. | Els dos subdominis poden ser del mateix lloc per a `SameSite`. Una pàgina pública no pot iniciar ordres privades encara que el navegador tingui totes dues sessions. [OWASP CSRF](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html). |
| XSS en noms, missatges o marca | Escapament segons context, text pla, imatges regenerades, plantilles tancades i [CSP](https://cheatsheetseries.owasp.org/cheatsheets/Content_Security_Policy_Cheat_Sheet.html) sense scripts arbitraris. Impedir objectes incrustats, marcs i URL base externs. | Provar noms amb caràcters especials, traduccions i correus. Cap camp controlat pel remitent s’interpreta com a codi. |
| SSRF | [Llista tancada de destinacions](https://cheatsheetseries.owasp.org/cheatsheets/Server_Side_Request_Forgery_Prevention_Cheat_Sheet.html) per servei, IP i port. Resoldre en DNS de confiança, validar TLS i bloquejar redireccions no aprovades. | El client no pot indicar una adreça de descàrrega, el nom del servidor NAS ni una tipografia remota. El trànsit de sortida es valida també al tallafoc. |
| Injecció SQL, d’ordres o de capçaleres | Consultes parametritzades, camps d’ordenació tancats, API de fitxers i ZIP sense intèrpret d’ordres. Rebutjar caràcters de control. Generar capçaleres amb biblioteques. | Revisar SQL explícit i sortides HTTP, registres i CSV amb dades de prova. Cap concatenació d’instruccions des d’entrades. |
| Esgotament de disc, RAM, CPU o connexions | Admissió abans del cos, reserva de bytes i fitxers, límits de concurrència i durada per fase, flux regulat i plaça per a revocacions. | Amb càrrega mixta i manca d’espai, admetre menys feina, conservar els parcials i poder revocar. P15–P18 i banc de càrrega. |
| Filtració de secrets | [Protecció de dades](encryption.md), registre per camps permesos i rutes sense credencials. | Cercar marques fictícies a proxy, DSM, errors, traces, còpies i avisos. Rebutjar el desplegament si hi apareixen secrets. |

### Identitat visual i suplantació

Tractar les imatges i els textos personalitzats com a entrades no fiables. Aplicar [les regles de marca i les proves M01–M06](branding.md). Validar el titular, els camps bloquejats i cada recurs al servidor. Mantenir visibles l’operador verificat i els avisos del sistema. Els canvis de marca no poden modificar el destí dels botons ni introduir formularis propis. Abans del repte tampoc es poden revelar logotips o missatges privats a les metadades socials ni a la memòria cau.

Per comunicar una vulnerabilitat del projecte, seguir el [procediment de notificació privada](../SECURITY.md). Els informes locals amb configuracions, rutes i proves reals queden fora de Git.

### Pujades i contingut hostil

1. Tractar el nom proporcionat com a dada de presentació. Generar l’ID físic al servidor. Normalitzar Unicode, validar una sola representació per segment, rebutjar rutes absolutes, ascendents, buits irregulars, separadors inesperats, caràcters nuls o de control i noms reservats. Limitar profunditat i bytes codificats segons el destí. Detectar col·lisions per majúscules i normalització en el sistema real.
2. En disc propi, obrir sota un directori fix per referència, amb creació exclusiva i sense seguir enllaços ni canviar de muntatge. Evitar comprovar una ruta i reobrir-la més tard pel nom. En el NAS, [l’API ha d’oferir garanties equivalents o s’ha de limitar l’arrel](synology-api.md). Prohibir substituir originals encara que el servei tècnic en tingui capacitat.
3. Aplicar una llista de formats segons el cas d’ús. Confrontar extensió final, tipus declarat, signatura i format quan hi hagi un analitzador fiable. Rebutjar discrepàncies segons política. Cap indicador individual acredita innocuïtat. Servir com a adjunt amb `nosniff` i nom codificat. No renderitzar HTML, SVG o documents actius en l’origen autenticat. [Guia de pujades d’OWASP](https://cheatsheetseries.owasp.org/cheatsheets/File_Upload_Cheat_Sheet.html).
4. Limitar invitacions, formularis, correus de confirmació, camps, operacions buides i recursos per petició. Comptar bytes reals amb o sense longitud declarada. Una petició pública permanent necessita responsable, revisió i interrupció d’emergència. Separar parcials, quarantena, fitxers segellats i preparació de recepcions dels directoris web.
5. No extreure arxius automàticament. Si s’analitzen, posar límits de CPU, temps, profunditat, entrades, bytes expandits i espai de treball en un procés sense xarxa de dades ni permisos sobre originals. Tractar un document xifrat, truncat, desconegut o que superi un límit com a **no analitzat**. [ClamAV documenta que pot ometre fitxers per mida](https://docs.clamav.net/manual/Usage/Scanning.html). El [manual de `clamscan`](https://raw.githubusercontent.com/Cisco-Talos/clamav/main/docs/man/clamscan.1.in) especifica límits per fitxer i per volum d’anàlisi i una opció d’avís quan se superen. Verificar la versió i configuració efectives. Exigir evidència de cobertura abans d’etiquetar els fitxers.
6. Si la política exigeix anàlisi, mantenir el fitxer inaccessible fins a resultat vàlid i vigent. Un antivirus caigut genera una espera acotada o rebuig. Els positius queden en quarantena amb accés restringit i procediment de retirada. Si s’accepten audiovisuals grans sense anàlisi completa, documentar el risc i restringir l’accés i la previsualització. Els resums d’integritat no són un antivirus.

### Cobertura de l’antivirus en fitxers grans

La [configuració de referència de ClamAV 1.5.1](https://raw.githubusercontent.com/Cisco-Talos/clamav/clamav-1.5.1/etc/clamd.conf.sample) documenta un límit tècnic de **2 GB per fitxer**, a més dels llindars configurables de fitxer i d’anàlisi. El [manual de la mateixa versió](https://raw.githubusercontent.com/Cisco-Talos/clamav/clamav-1.5.1/docs/man/clamscan.1.in) indica també aquest màxim. Els fitxers de 5, 100 i 500 GB del banc el superen individualment. Augmentar el límit de petició de Nginx o la RAM del contenidor no resol aquesta restricció.

| Política del material | Resposta exigida |
|---|---|
| Anàlisi completa obligatòria | Definir un perfil que el motor pugui cobrir i validar abans d’admetre la pujada. Si calen 500 GB, provar un proveïdor que ho acrediti i que respecti la confidencialitat, o excloure aquesta mida del perfil. |
| Recepció aïllada d’un format aprovat sense cobertura completa | Requereix decisió explícita sobre el risc. Marcar “no analitzat”, mantenir l’accés restringit i sense previsualització, sincronització automàtica o redistribució. Si la carpeta triada no ho permet, no rebre-hi aquest material. |
| Resultat desconegut, límit inesperat o interrupció | Segregar l’objecte i obrir incidència. L’avís d’èxit del transport no s’ha de convertir en una aprovació del contingut. |

L’anàlisi separada de cada fragment de tus no cobreix necessàriament el fitxer reconstituït, les estructures que travessen fragments o els documents interns d’un arxiu. No donar-la per equivalent. A P13 i B11, emprar fitxers sintètics innocus amb mides al voltant del límit efectiu i un resultat simulat d’omissió i d’indisponibilitat. Conservar versió, data de les signatures, identificador de política, abast i resultat de l’anàlisi.

## Prioritat i validació

| Nivell | Abast i responsable |
|---|---|
| Obligatori | Controls anteriors, MFA, xifratge, separació de comptes, còpies restaurables, registre d’auditoria protegit, dependències revisades i límits de recursos. Enginyeria i operacions n’han de conservar proves per versió. |
| Recomanat | Anàlisi de contingut aïllada per a entrades externes, autenticadors resistents a la pesca de credencials, gestor de claus extern, recollida externa immutable, simulacre periòdic i segona revisió de canvis d’arrel. Pot esdevenir obligatori segons classificació. |
| Opcional | Accés privat amb una segona passarel·la d’identitat, filtre d’abús extern, aprovació doble per operació sensible i mode d’extrem a extrem. Cada afegit necessita un cas d’ús i no substitueix els requisits obligatoris. |

Usar [OWASP ASVS 5.0.0](https://owasp.org/www-project-application-security-verification-standard/) de nivell 2 com a base de verificació i seleccionar requisits de nivell 3 per a accés, custòdia de claus i operacions crítiques. Crear una fila per requisit aplicable amb versió, ID, evidència, responsable i excepció raonada. Incloure [V5, gestió de fitxers](https://raw.githubusercontent.com/OWASP/ASVS/v5.0.0/5.0/en/0x14-V5-File-Handling.md). No s’ha fet una avaluació de conformitat.

| ASVS 5.0.0 | Evidència pendent per al tractament de fitxers |
|---|---|
| 5.1.1, 5.2.1–5.2.2 | Política de formats, mides i procés de verificació per modalitat. P12–P15, B07 i B11 han de confirmar que s’aplica amb els recursos reals. |
| 5.2.3–5.2.6 | Pressupost de descompressió, nombre d’entrades i quotes. Rebutjar enllaços interns no admesos i limitar píxels abans de processar imatges. Distingir desar un arxiu d’obrir-lo. Revisar els requisits de nivell 3 per a cada perfil. |
| 5.3.1–5.3.3 | P19–P21 han de demostrar que no es pot publicar un executable com a recurs del servidor ni imposar una ruta a través del nom o del contingut. |
| 5.4.1–5.4.3 | Validar noms i capçaleres de baixada a P10. Per a fitxers de fonts no fiables, acreditar la cobertura de l’antivirus abans de servir-los. Si falta, documentar la desviació respecte del nivell 2 i impedir-ne la redistribució. |

| Cobertura de revisió | [OWASP Top 10 de 2025](https://owasp.org/Top10/2025/) | [API Security Top 10 de 2023](https://owasp.org/API-Security/editions/2023/en/0x11-t10/) |
|---|---|---|
| Objecte, propietats, funció, identitat i recuperació | A01, A07 | API1, API2, API3, API5 |
| Configuració, inventari i confiança entre serveis | A02, A04, A06 | API7, API8, API9, API10 |
| Validació, integritat de dades i subministrament de programari | A03, A05, A08 | API3, API10 |
| Càrrega, ús indegut, excepcions i alarmes | A06, A09, A10 | API4, API6 |

- En cada canvi, provar decisions positives i negatives sobre rol, estat, operació, destinatari i versió. Contractes amb respostes de DSM incompletes o inesperades. Revisió independent de rutes sensibles, anàlisi estàtica, secrets i dependències directes i transitives.
- Per a cada imatge, fer un inventari de components, fixar la base, verificar permisos i procedència i escanejar vulnerabilitats. Bloquejar la publicació si queda algun risc crític o alt sense resoldre. Per a la resta, exigir resolució o excepció amb responsable i termini. [Docker Engine](https://docs.docker.com/engine/security/) i [seccomp](https://docs.docker.com/engine/security/seccomp). Verificar les proteccions efectives de Container Manager.
- Abans de publicar, executar P01–P07 i P19–P25 segons les funcions actives, provar restauració i encarregar una prova de penetració independent amb autorització escrita, dades sintètiques, abast i límits definits. Repetir les comprovacions després de corregir. Cap accés aliè, escriptura no autoritzada, ruta privilegiada pública o secret exposat pot quedar pendent.

## Auditoria i incidents

Registrar alta i final de sessió, errors de factor, recuperació, canvi de permisos, creació i edició de recursos, visites autoritzades, intents de lectura i pujada, resultat, revocacions, canvis administratius, exportacions, accions dels serveis i anomalies. Identificador d’esdeveniment, data UTC, actor pseudònim, servei, objecte opac, decisió, revisió, motiu, volum i correlació. Separar el rol que afegeix del que consulta i del que aplica la retenció. Si falla el registre obligatori, aturar accions sensibles noves. Mantenir disponible el tall d’emergència i reconciliar-ne la traça.

Excloure cossos, rutes, URL completes, galetes, capçaleres d’autorització, OTP, contrasenyes, claus i paràmetres DSM. [OWASP Logging](https://cheatsheetseries.owasp.org/cheatsheets/Logging_Cheat_Sheet.html). Les [alertes](observability.md) i els [terminis de retenció proposats](data-model.md) tenen finalitats diferents. Aprovar-los segons les dades tractades i aplicar minimització, accés limitat i seguretat d’acord amb els [articles 5, 25 i 32 de l’RGPD](https://eur-lex.europa.eu/legal-content/ES/TXT/?uri=CELEX%3A32016R0679).

1. Operacions registra l’hora de detecció, nomena responsable i conserva proves amb accés restringit. Delimita recursos, comptes, revisions, període, còpies i possibles destinataris afectats.
2. Aturar l’entrada o la classe afectada, revocar enllaços i sessions, interrompre fluxos i aïllar el component. Si se sospita accés al NAS, suspendre les identitats tècniques i revisar operacions a DSM per via administrativa separada.
3. Informar el responsable de protecció de dades. Si hi ha una violació de dades personals, documentar l’avaluació. El responsable del tractament ha de valorar la notificació a l’autoritat sense dilació indeguda i, si és possible, en 72 hores des que en té constància, llevat que sigui improbable que comporti risc. Per risc alt, valorar la comunicació als afectats i les excepcions dels [articles 33 i 34](https://eur-lex.europa.eu/legal-content/ES/TXT/?uri=CELEX%3A32016R0679). No esperar a tenir l’anàlisi tècnica tancada.
4. Substituir credencials des d’un entorn fiable, corregir la causa, [restaurar amb l’accés tancat](deployment.md), verificar permisos, revocacions, resums i cues. Reobrir per etapes amb seguiment reforçat. Registrar impacte, decisions i proves que evitaran la recurrència.
