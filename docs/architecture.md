# Arquitectura proposada

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

SynoTransfer separa qui decideix si es pot transferir un fitxer de qui en mou els bytes. El primer desplegament es planteja amb Docker Compose en un sol NAS. Dos dominis, processos separats i credencials diferents limiten el que pot fer un component públic compromès. El NAS continua sent un únic punt de fallada física.

## Components i fronteres

```mermaid
flowchart LR
    E["Destinatari extern"] -->|HTTPS| F
    I["Personal amb MFA"] -->|VPN i HTTPS| V
    subgraph Public["Entrada pública"]
      F["Nginx i web estàtic"]
    end
    subgraph Private["Entrada privada"]
      V["Proxy privat"] --> P["Panell Next.js"]
    end
    subgraph Data["Transferència"]
      M["Motor Go amb tusd"]
      T[("Temporals propis")]
      M -->|Lectura i escriptura| T
    end
    subgraph Control["Gestió interna"]
      A["Autorització i control"]
      Q[("PostgreSQL")]
      W["Treballador de tasques"]
      A --> Q
      W --> Q
      W -->|Ordres| A
    end
    subgraph Connect["Connectors interns"]
      L["Lectura i exploració"]
      R["Recepció"]
    end
    subgraph Synology["DSM privat"]
      S["API de File Station o Drive"]
      ID["SSO privat"]
    end
    F -->|Operacions públiques| M
    V -->|Dades sense passar per Next.js| M
    P -->|Accions privades| A
    V -.->|Identificació personal opcional| L
    I -->|Entrada al proveïdor| ID
    A -->|Bescanvi OIDC| ID
    M -->|Validació i metadades limitades| A
    M -->|Lectura autoritzada| L
    A -->|Exploració privada| L
    A -->|Ordre de lliurament| R
    W -->|Verificar o netejar| M
    R -->|Llegeix fitxers d’entrada segellats| T
    L -->|Comprova permís| A
    R -->|Comprova permís| A
    L -->|HTTPS| S
    R -->|HTTPS| S
```

Les fletxes indiquen qui inicia una operació. La resposta torna per la mateixa connexió. La línia discontínua correspon a la identificació personal opcional de File Station. És una ruta privada de SynoTransfer, habilitada només si s’aprova el [tractament de la credencial efímera](authentication.md). L’única ruta de fitxers permanents passa per l’API del NAS. Les dades de PostgreSQL, els certificats i els secrets tenen volums de servei propis. El motor només munta l’espai de transferències. El connector de recepció veu en lectura una subcarpeta amb els fitxers d’entrada segellats, sense accés als temporals de sortida. Publicar un fitxer en aquesta subcarpeta exigeix un canvi de nom dins el mateix sistema de fitxers, amb protecció contra substitucions.

| Procés | Funció i autoritat | Què en queda fora |
|---|---|---|
| Nginx públic a `transfer.example.org` | TLS, pàgina estàtica local, límits i llista explícita de rutes del motor. | Cap clau DSM, ruta al panell, volum de dades, accés a PostgreSQL o API administrativa. |
| Entrada privada i panell a `admin.transfer.example.org` | Interfície d’entrada i MFA, explorador, administració i historial. El proxy privat pot ser l’existent si supera les proves. | El panell no rep fitxers grans ni credencials tècniques de DSM. L’entrada de dades no transmet la galeta administrativa al motor. |
| Control intern TypeScript | Únic punt de decisió. Allotja el client OIDC i l’autenticació en rutes privades. Comprova identitat i revisió, resol referències i gestiona transaccions, quotes i concessions. Separa contracte privat, contracte limitat del motor i contracte dels connectors. | Sense muntatges de fitxers ni credencials del NAS. Només s’admeten comandes tipades, mai SQL o noms de mètodes DSM del client. |
| Motor Go | Porta d’entrada de dades amb [tusd integrat](https://tus.github.io/tusd/advanced-topics/usage-package/), lectura per rang, verificació local, ZIP i cancel·lació. | Sense SID, accés general a DSM ni credencial de base de dades. El permís de transferència no obre el contracte privat. |
| Connector de lectura | Tradueix l’exploració i obre lectures per referència. Manté separat el context personal del compte tècnic restringit. | L’operació d’exploració només accepta el control privat. El motor no envia rutes. No pot escriure. |
| Connector de recepció | Revalida el destí fixat i envia un cos multipart a Synology. | Sense navegació pública, ordres de supressió ni credencial de lectura general. La verificació de lectura es limita als rebuts nous. |
| Treballador TypeScript | Reserva feines pg-boss, envia ordres, observa resultats i tramita notificacions. | Sense bytes, accés a carpetes ni sessió personal permanent. No decideix permisos. |
| PostgreSQL | Metadades, cua, intents, auditoria, decisions i venciments. | Sense binaris ni ports públics. El compte de migració no s’utilitza durant el servei. |

Separar motor i lector permet aïllar credencials, concentrar la cancel·lació de baixades al motor i comprovar els permisos també al lector. El cost és un salt intern per a tots els bytes. Mesurar-lo a [B03](benchmarking.md). Si és el principal coll d’ampolla, assajar que el lector respongui al proxy per a un sol fitxer amb autorització acotada, cancel·lació i aïllament equivalents. El navegador no ha de rebre mai una redirecció de descàrrega a DSM.

## Alternatives al mateix desplegament

Un sol procés Next.js amb rutes diferenciades simplificaria l’operació, però compartiria memòria, claus i dependències amb les peticions públiques. Dos subdominis que apunten al mateix procés tampoc contenen una intrusió. Es proposen dues interfícies amb orígens i galetes diferents i un únic conjunt de regles al servei intern. El frontal públic és estàtic i pot compartir components visuals compilats amb el privat. No necessita un segon servidor Next.js.

El motor és una frontera de confiança més exigent que el frontal. Si se’n pren el control, es podrien llegir o alterar els temporals que té muntats. Les barreres que queden són els permisos independents dels connectors, les arrels limitades, la xarxa i els registres externs. Per a dades especialment sensibles, separar el procés de recepció del de sortida amb volums diferenciats o traslladar l’entrada fora del NAS. Una intrusió a l’amfitrió pot arribar als volums muntats i als secrets en ús.

La imatge Go pot compartir biblioteques i executar perfils de motor, lectura i recepció amb configuracions i identitats independents. Una segona imatge TypeScript pot compartir els tipus de domini entre control i treballador. El recompte de processos respon als permisos diferents. No cal un servei per cada entitat.

## Contractes proposats

Són noms de rutes de SynoTransfer per dissenyar proves. No corresponen a API existents de Synology.

| Entrada i operació | Dades permeses | Decisió i resultat |
|---|---|---|
| Privada opcional, `POST /v1/nas-sessions` | Repte d’un sol ús després de l’MFA, identificació personal transitòria i OTP si escau. | El proxy privat només la dirigeix al connector personal. Es comprova el compte obtingut. El navegador no rep ni SID ni galetes de Synology. |
| Privada, `GET /v1/roots` i `GET /v1/nodes/{ref}/children` | Referència temporal, ordre i cursor opac vinculat al titular. | Revalidar la pàgina. Retornar noms visibles, tipus, mida decimal com a cadena, data i accions disponibles. |
| Privada, `PUT /v1/branding` i `POST /v1/branding/preview` | Versió esperada, valors permesos i recursos aprovats. | Administració publica la marca general. La vista prèvia comprova l’àmbit i retorna un exemple sense obrir un enllaç. |
| Privada, `POST /v1/shares` | Llista de referències, modalitat, política i marca. | Tornar a comprovar tots els objectes, formar un manifest i mostrar el secret una sola vegada. |
| Privada, `POST /v1/requests` | Referència de carpeta o destí predeterminat, formulari, quotes i canvis de marca. | Resoldre a una versió de destinació immutable. La modificació del valor predeterminat només afecta les noves peticions. |
| Privada, `POST /v1/links/{id}/revoke` | Motiu, revisió i confirmació recent si escau. | Actualització transaccional i cancel·lació. Repetir l’ordre conserva l’estat revocat. |
| Pública, `POST /v1/exchanges` i `POST /v1/challenges` | Secret al cos i prova opcional. | Resposta mínima fins a superar el repte. Nova sessió d’abast reduït, sense ruta interna. |
| Privada, `PUT /v1/shares/{id}/branding` i `PUT /v1/requests/{id}/branding` | Revisió prevista, camps que canvien, idioma i recursos. | Comprovar titular, permís d’edició i bloquejos. Publicar una revisió pròpia sense canviar permisos, destí ni enllaços. |
| Pública, `GET /v1/presentation` i `GET /v1/presentation/assets/{id}` | Sessió limitada a l’element. | El motor consulta el control. Abans del repte, només marca general pública. Validar l’associació a cada lectura. Sense memòria cau compartida. |
| Pública, `POST /v1/submissions` | Camps validats i manifest relatiu de fitxers. | Rebut opac, reserva d’ús, subcarpeta exclusiva per aportació i permisos concrets de pujada. Mai s’hi accepta un camp de destinació. |
| Ambdues, `POST /uploads` i `HEAD/PATCH /uploads/{id}` | Permís associat a un element, longitud, posició i bytes. | [Contracte tus](transfer-engine.md). Cap GET de contingut sobre una pujada. La cancel·lació es tramita com a acció autoritzada separada. |
| Ambdues, `POST /v1/downloads` i `GET/HEAD /content/{attempt}` | Element públic, sessió i rang si escau. | Reservar l’ús en l’acció explícita, confirmar la versió i servir amb el motor. |
| Ambdues, `GET /v1/activity` | Sessió i cursor limitats a la vista. | Esdeveniments SSE agregats o instantània si hi ha un salt. |
| Interna, `authorize`, `resolveRead`, `deliver`, `inspectAttempt` | Identitat de servei, ID de mandat, revisió, acció i prova breu. | La resposta d’autorització és específica del receptor. Només el connector obté la referència NAS. La tasca obté un estat, mai la ruta. |

A les creacions es vincula una clau d’idempotència a actor, operació i resum del cos canònic. Amb la mateixa clau i un altre cos, retornar conflicte. Per actualitzar polítiques s’exigeix la revisió vigent. Les respostes repetides no tornen a revelar secrets. Si es perd l’única resposta amb el secret, cal emetre’n un altre i invalidar l’anterior.

Per a les API pròpies de control, `401` significa que falta prova renovable, `403` prohibició per a un subjecte ja identificat, `404` recurs absent o aliè, `409` revisió incompatible, `413` cos massa gran per al contracte, `429` límit i `503` capacitat o dependència temporalment indisponible. Retornar `Retry-After` quan tingui sentit. En l’accés públic, unificar enllaç desconegut, revocat o inaccessible abans d’acreditar la possessió. Els errors de protocol tus i de rang mantenen l’estàndard corresponent.

## Destinació de les aportacions

El control reserva una subcarpeta per aportació sota l’arrel escollida. El connector en comprova els drets i la identitat i només després accepta ordres de lliurament a aquella ubicació. Dues aportacions poden compartir el nom d’un fitxer. No poden compartir el camí final. La resposta positiva de la pujada necessita verificació del contingut abans d’emetre el rebut definitiu. [ADR-08](technical-decisions.md) i [regles de cua](queues-and-concurrency.md).

## Marca de la instal·lació i de cada element

El control valida i combina els camps de [marca](branding.md) quan es publica cada enviament o sol·licitud. La web i els correus llegeixen la mateixa revisió amb les restriccions d’accés vigents. El panell només envia imatges petites a una ruta privada amb límit propi. Un procés aïllat les transforma abans d’aprovar-les. Les variants van a l’esquema privat de marca del [model de dades](data-model.md). Aquesta ruta no dona accés a fitxers del NAS.

## Tecnologia i cost operatiu

| Opció | Elecció |
|---|---|
| Next.js i TypeScript | Panell i accions de mida petita. Les [Server Actions](https://nextjs.org/docs/app/api-reference/config/next-config-js/serverActions) tenen un límit inicial d’1 MB i [Proxy](https://nextjs.org/docs/app/api-reference/config/next-config-js/proxyClientMaxBodySize) pot retenir el cos. Evitar aquestes rutes per als binaris. [Autohostatge amb intermediari](https://nextjs.org/docs/app/guides/self-hosting). |
| PostgreSQL i Prisma | Integritat referencial, transaccions curtes i migracions revisables. Reservar SQL explícit i parametritzat per a bloquejos, restriccions i índexs que el model triat no expressi. [Transaccions](https://www.prisma.io/docs/orm/prisma-client/queries/transactions). |
| Go | [`net/http`](https://pkg.go.dev/net/http), [`io`](https://pkg.go.dev/io) i tusd permeten combinar transport, cancel·lació i escriptura incremental sense mantenir un protocol nou. |
| Node.js o Rust | [Node permet regular el flux](https://nodejs.org/api/stream.html) amb `pipeline` i `drain`. [Tokio](https://docs.rs/tokio/latest/tokio/io/fn.copy.html) i [Axum](https://docs.rs/axum/latest/axum/body/struct.Body.html) també són viables. Preferir Go per l’encaix amb tusd. No s’ha mesurat cap superioritat intrínseca. |
| Nginx | Frontera TLS amb límits per ruta, sense emmagatzemar els cossos grans. Evitar una segona capa quan el proxy del NAS sigui prescindible. |
| pg-boss i treballador | [Cua dins PostgreSQL](queues-and-concurrency.md). Fer servir programació periòdica per reconciliar i netejar. Deixar Redis i BullMQ fora fins que es mesuri contenció real. |
| Interfície | [Tailwind CSS](https://tailwindcss.com/docs/installation/using-vite) i components revisats de [shadcn/ui](https://ui.shadcn.com/docs) per als controls. [SSE](https://developer.mozilla.org/en-US/docs/Web/API/Server-sent_events/Using_server-sent_events) per al progrés del servidor. No hi ha necessitat inicial de WebSocket ni de webhooks externs. |

## Repositori Git públic

El [repositori de SynoTransfer](../CONTRIBUTING.md) inclou el disseny, les eines de laboratori i les proves amb dades fictícies. En construir el producte s’hi afegiran els components següents. La instal·lació aporta dominis, arrels, marques i secrets des de fora del codi versionat.

```text
apps/
  admin/                  Panell privat
  public/                 Interfície pública estàtica
  control/                Regles de negoci i contractes interns
  worker/                 Cua, correus i reconciliació
go/
  cmd/motor/              Accés a dades i temporals
  cmd/connector/          Perfils de lectura i recepció
  internal/               Adaptadors, fluxos i límits
packages/
  contracts/              Esquemes de petició i errors
  ui/                     Components i catàlegs d’idioma
  branding/               Regles de marca, contrast i plantilles comunes
  database/               Model, migracions i rols
ops/
  compose/                Perfils i restriccions
  proxy/                  Entrades separades
  runbooks/               Còpia, restauració i resposta a incidents
tests/
  contract/               Respostes sintètiques de DSM
  integration/            Serveis de laboratori
  e2e/                    Navegadors i permisos
  performance/            Càrregues i resultats comparables
lab/                      Eines de diagnòstic sense dades reals
docs/                     Recerca i decisions
```

El producte encara no té cap versió instal·lable. La [prova local de versions](local-api-lab.md) funciona de manera independent. [Desplegament](deployment.md), [model de dades](data-model.md) i [decisions](technical-decisions.md).
