# Observabilitat i avisos

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

El primer tauler ha de permetre respondre tres preguntes. Què impedeix que avanci una transferència? Quant d’espai queda després de les reserves? Es poden revocar els accessos encara que el NAS estigui saturat?

## Abast inicial

- Al pilot, recollir esdeveniments estructurats amb rotació, estat durable per operació i comptadors interns de motor, control, connectors i treballador. Mètriques en una ruta privada sense dades de negoci. Recollir dades de l’amfitrió amb les eines admeses a l’equip i [comptadors de contenidors](https://docs.docker.com/engine/containers/runmetrics/). No muntar el sòcol Docker ni l’arrel del NAS a l’aplicació.
- Si ja hi ha monitoratge corporatiu, integrar-hi les sèries i un senyal de vida independent del NAS. En absència d’una plataforma, començar amb sondes privades, el tauler operatiu, comptadors rotatius i avisos de DSM. Un procés al mateix NAS no pot avisar de la pèrdua total de l’amfitrió.
- Quan calgui un historial de sèries, afegir Prometheus amb [retenció i espai limitats](https://prometheus.io/docs/prometheus/latest/storage/) i [Alertmanager](https://prometheus.io/docs/alerting/latest/alertmanager/) o el sistema d’avisos vigent. Provar recollida cada 15 s i 14 dies d’historial, amb topall de disc independent. Reduir freqüència o allotjar-lo fora si altera les transferències.
- Si la correlació per ID no permet localitzar l’espera, instrumentar [OpenTelemetry](https://opentelemetry.io/docs/concepts/signals/traces/) i un [Collector](https://opentelemetry.io/docs/collector/) privat. Provar mostreig de l’1 % de casos ordinaris i selecció dels lents o fallits amb pressupost acotat. Cap traça per byte ni acumulació de milers de fragments en una traça de dies.

## Mètriques per servei

| Vista | Mesura i font | Utilitat |
|---|---|---|
| Equip i serveis | CPU en segons, temps limitat per quota, memòria resident i de grup, cau, swap, GC, reinicis i terminacions per memòria. | Distingir pressió del motor, treballadors, PostgreSQL, Drive i amfitrió. |
| Disc | Lliure físic, quota disponible, reserves pendents, blocs temporals i en quarantena, creixement net, IOPS, MB/s, latència de lectura, escriptura i sincronització. | Calcular temps fins a exhauriment i diferenciar disc lent d’espai insuficient. |
| Xarxa i proxy | Bytes en cada direcció, connexions i fluxos actius, descriptors oberts i màxims, errors TLS, RTT quan estigui disponible, 4xx/5xx, primer byte i final anòmal. | Detectar clients lents, límit d’entrada, acumulació o esgotament de connexions. |
| Motor | Bytes acceptats, confirmats, repetits i servits, durada de PATCH i GET, esperes per plaça, posició recuperada i discrepàncies de resum. | Comparar cabal brut i útil. Comptar reintents i cost de recuperació de cada fase. |
| Transferències | Actives, en cua, pausades, completades, parcials, fallides, revocades i abandonades. Distribució per classe de mida i sentit. | Distingir cua del navegador, admissió del motor i tasques persistents. |
| Synology | Latència per família d’API, versió, primer byte, codi HTTP i codi DSM conegut, rendiment de lectura i escriptura, errors de sessió i renovacions. | Distingir avaria d’API, caducitat, denegació, canvi de contracte i degradació del NAS. |
| Anàlisi de contingut | Fitxers pendents, analitzats, omesos per límit, en quarantena o amb resultat desconegut. Versió de signatures, edat i pic de RAM de recàrrega. | Alertar si una classe que exigeix anàlisi queda sense cobertura. No comptar una omissió com un resultat favorable. |
| Identitat i autorització | Inicis correctes i fallits, MFA, recuperacions, denegacions, renovacions errònies, edat de l’última validació, temps extern de detecció, temps local de tall i bytes emesos després de revocar. | Identificar abús o permisos obsolets. Comptar fluxos interromputs pel temporitzador de seguretat. |
| PostgreSQL | Connexions lliures, temps d’espera del conjunt, latència, bloquejos, conflictes, volum de WAL, edat de còpia i retard d’arxivament. | Protegir la capacitat de revocació i l’objectiu de recuperació. |
| Treballadors | Actius sobre places, cua pendent, antiguitat de la feina més antiga, temps per fase, últim senyal de vida i de progrés, reserves vençudes i cua d’errors. | Un procés amb senyal vigent però sense cap avenç és diferent d’un procés caigut. |
| Negoci i correus | Rebuts confirmats i incerts, antiguitat del més antic, avisos pendents, duplicats evitats, intents i resultat per canal. | Localitzar una recepció que requereix revisió sense tornar a enviar el fitxer. |

Per transferència, calcular el cabal amb la diferència de bytes únics confirmats dividida pel temps transcorregut i mostrar-lo només al titular autoritzat. Per al global, sumar els increments per segon a la mateixa frontera. No sumar entrada al motor i còpia posterior a Synology com dos lots rebuts.

Aplicar les [pràctiques d’instrumentació de Prometheus](https://prometheus.io/docs/practices/instrumentation/). Comptadors acumulatius per a bytes i errors, mesures puntuals per a ocupació i [histogrames](https://prometheus.io/docs/practices/histograms/) amb límits propers als objectius de latència. Etiquetes acotades a servei, operació, sentit, perfil de mida, resultat i classe d’error. No fer una sèrie per fitxer, ruta, IP, usuari, enllaç o intent.

### Registres i traces

Definir una llista de camps permesos. Exemple de registre sintètic que descriu un resultat desconegut.

```json
{
  "timestamp": "2026-12-01T10:12:34Z",
  "service": "receiver",
  "event": "delivery.pending_review",
  "correlation_id": "exemple-47",
  "generation": 3,
  "phase": "awaiting_receipt",
  "outcome": "unknown",
  "duration_ms": 120000,
  "next_action": "reconcile"
}
```

El servei genera la correlació. No confiar en identificadors externs sense validar. Propagar una referència opaca a cada salt i enllaçar traces curtes entre intents. Netejar rutes, consultes, dades de xarxa sensibles, capçaleres i errors d’SDK abans de sortir del procés. Revisar també els registres del proxy i de DSM. [OpenTelemetry sobre dades sensibles](https://opentelemetry.io/docs/security/handling-sensitive-data/) i [rotació a Docker](https://docs.docker.com/engine/logging/configure/). Si falla el col·lector, descartar mostres prescindibles abans de bloquejar la còpia. L’auditoria obligatòria segueix el [circuit de seguretat](security.md).

## Avisos accionables

Valors de partida a ajustar amb [B01–B12](benchmarking.md). Un llindar d’alarma no substitueix un bloqueig automàtic de seguretat. Enviar al canal intern de guàrdia només classe, servei, hora, estat i identificador de correlació. La investigació detallada té lloc al panell privat.

| Condició inicial | Prioritat i destinatari | Primera acció |
|---|---|---|
| Disponible després de reserves inferior a la següent admissió o projecció d’esgotament abans que operacions pugui intervenir | Urgent, operacions | Tancar noves reserves deficitàries, revisar derivats elegibles, versions i creixement. No esborrar recepcions dubtoses. |
| Dues finestres de 30 s amb latència de disc per sobre de la banda validada i cua creixent, o límit de memòria pròxim sense marge per a un flux més | Alta, operacions | Reduir admissions, ajornar ZIP i comprovar la càrrega de Drive. |
| Tres comprovacions consecutives fallides de l’API o amfitrió sense senyal durant dos intervals | Alta, operacions de NAS | Separar xarxa, TLS, sessió i estat de DSM. Obrir circuit només per a les modalitats afectades. |
| Error d’integritat, rebut incert, nova obertura revocada o flux sense autorització vàlida | Immediata, seguretat i operacions | Tancar la classe de risc, immobilitzar resultats, preservar proves i seguir el [procediment d’incident](security.md). |
| Feina preparada sense consumidor més enllà de dues reserves d’execució, senyal vençut o primer element a la cua d’errors | Alta, responsable del servei | Consultar generació i efectes remots abans de repetir. Distingir feines deliberadament ajornades. |
| Tres fallades consecutives de renovació tècnica o pic d’autenticacions fallides fora del patró de referència | Alta, identitat i seguretat | Aturar bucles, comprovar certificat, credencial, límits i estat de compte. No desactivar MFA. |
| Transferència activa sense bytes útils ni canvi de fase més enllà del termini del tram | Avís al titular i resum operatiu | Pausar, confirmar posició i explicar si cal reobrir la font. Si és una recepció segellada sense resultat, obrir incidència. |
| Cabal o temps de resposta fora del pressupost validat durant tres finestres comparables amb mostra suficient | Revisió, enginyeria | Comparar client, ruta, API i disc amb l’última versió. Evitar confondre un client lent amb una degradació global. |
| Retard del WAL superior a l’RPO, restauració sense validar, certificat a menys de 14 dies o còpia fallida | Alta, operacions | Confirmar últim punt recuperable, renovar o reparar i repetir la comprovació independent. |

Agrupar per servei i causa i suprimir avisos derivats mentre es manté l’incident principal. Exigir confirmació i escalat dels urgents, i avisar de la recuperació. Provar que l’absència de mètriques no es llegeixi com a zero errors. Durant P23–P25 i B11 registrar detecció, avís, actuació i recuperació. Confirmar que no s’envia cap secret i que es pot continuar revocant si falla tot el monitoratge.
