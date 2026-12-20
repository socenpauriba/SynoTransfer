# Experiència del personal i dels destinataris

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

El tauler privat ofereix tres accions principals. "Envia fitxers" obre la selecció local. "Comparteix del NAS" obre l’explorador. "Demana fitxers" permet triar la bústia predeterminada o una carpeta autoritzada. L’última tria determina qui n’assumeix la responsabilitat i quins permisos cal tornar a comprovar.

## Enviar un lot temporal

1. Arrossegar fitxers o escollir-los amb el teclat. Oferir carpeta quan ho permeti el dispositiu. Permetre conservar la jerarquia o aplanar-la amb revisió de coincidències. [`webkitdirectory`](https://developer.mozilla.org/en-US/docs/Web/API/HTMLInputElement/webkitdirectory) i [`webkitRelativePath`](https://developer.mozilla.org/en-US/docs/Web/API/File/webkitRelativePath) donen camins relatius de fitxers. No prometre carpetes buides si el selector no les retorna.
2. Mostrar quantitat, mida, noms rebutjats, límits i termini estimat. L’usuari resol els conflictes abans de confirmar el manifest. Escollir caducitat, protecció per contrasenya o correu verificat, límit d’usos, remitent públic, missatge, idioma i avís de baixada. Revisar la marca general, personalitzar només aquest enviament si convé i previsualitzar la pàgina i el correu.
3. Reservar espai i pujar per torns. Distingir els bytes enviats del resultat de la verificació. Si falla un element, conservar els altres i impedir la publicació automàtica del lot incomplet. Permetre corregir-lo o aprovar un manifest més petit revisant-ne el contingut.
4. Quan estigui disponible, crear l’enllaç i permetre copiar-lo una vegada o enviar-lo a destinataris concrets. Per a seguiment individual, generar un enllaç per destinatari sobre el mateix manifest i comptar referències, sense duplicar fitxers.
5. El destinatari supera el repte configurat i veu únicament els noms públics, mides, remitent autoritzat i data límit amb zona horària. Pot descarregar un fitxer, seleccionar-ne uns quants o demanar un ZIP si és viable. Informar abans de començar si caldrà reiniciar un ZIP interromput.

## Compartir originals

```mermaid
flowchart TD
    A["Explorador privat amb identitat personal"] --> B["Selecció de diverses carpetes o fitxers"]
    B --> C["Tancar el manifest amb versions i noms públics"]
    C --> D{"Drets comprovables fora de la sessió?"}
    D -- No --> E["Bloquejar la publicació persistent"]
    D -- Sí --> F["Crear enllaç de SynoTransfer"]
    F --> G["El destinatari valida l'accés i tria fitxer"]
    G --> H{"Mateixa versió, arrel i permisos vigents?"}
    H -- No --> I["Suspendre l'element i avisar el titular"]
    H -- Sí --> J["API del NAS, connector, motor i destinatari"]
    J --> K["Registrar intervals servits"]
```

L’explorador mostra arrels autoritzades, camí de navegació, cerca dins l’àmbit visible, selecció acumulada entre pàgines i revisió abans de publicar. Carregar per pàgines i virtualitzar les files. Cancel·lar consultes obsoletes. Si canvia el contingut durant la paginació, avisar i reconstruir la selecció afectada. Una comprovació de drets nova pot reduir el resultat. No mostrar noms, totals o suggeriments que delatin altres carpetes.

Per al primer abast, expandir una carpeta a una **llista tancada** sense seguir enllaços simbòlics. El manifest pot combinar arrels permeses, amb prefixos públics explícits per desfer col·lisions. Evitar duplicar una entrada seleccionada individualment i també pel seu directori. Establir pressupostos de profunditat, entrades i temps d’exploració. Si se superen, sol·licitar una selecció menor. La carpeta dinàmica, que podria revelar fitxers afegits demà, requereix una opció separada i nova autorització en cada enumeració.

Un original eliminat, mogut, reanomenat, modificat o substituït es bloqueja al pilot. Un objecte nou amb el mateix nom mai l’hereta. Només plantejar seguir un canvi de nom si el proveïdor acredita identitat, versió, arrel, dret i correspondència amb el nom públic. Revocar o esborrar una compartició retira la referència de SynoTransfer. [Límits de les API](synology-api.md) i [regla d’autorització](permissions.md).

## Demanar fitxers

| Configuració privada | Aplicació |
|---|---|
| Bústia genèrica | Administració fixa una carpeta autoritzada, responsable i quotes. Un enllaç pot ser temporal o permanent amb revisió. Canviar la carpeta predeterminada no redirigeix les aportacions a mig fer. |
| Petició específica | Seleccionar, per exemple, `/Laboratori/Clients/Client A/Projecte web/Materials rebuts/`. Verificar dret efectiu d’escriptura i habilitació per a recepció externa. Fixar el vincle intern a la carpeta i la seva revisió. |
| Presentació | Nom, descripció, instruccions, idioma, marca general o canvis per a aquesta sol·licitud, data de tancament, contrasenya i remitent corporatiu visible. Sense rutes ni dades internes a la pàgina. |
| Límits | Nombre d’enviaments, nombre de fitxers, mida per fitxer i per enviament, quota acumulada i extensions permeses. Aplicar el més restrictiu entre petició, política corporativa i recursos disponibles. |
| Formulari | Nom i cognoms, correu, observacions i camps personalitzats tipats, obligatorietat, longitud i opcions. Registrar si el correu està verificat. No demanar dades que no s’utilitzaran. |
| Organització | Al pilot, una subcarpeta nova per aportació. El servidor en fixa l’identificador únic. La data o un codi de remitent poden ajudar a ordenar-la, sense incloure-hi l’adreça de correu. El personal veu el resultat abans de crear la sol·licitud. |
| Resultat | Avisar responsables i, si escau, confirmar per correu al remitent. El rebut definitiu exigeix comprovació del destí. |

```mermaid
sequenceDiagram
    actor P as Personal al panell
    actor R as Remitent
    participant M as Web públic i motor
    participant C as Control intern
    participant W as Connector de recepció
    participant N as API de Synology
    P->>C: Tria bústia o carpeta i límits
    C->>W: Comprova la destinació i els permisos
    W->>N: Verifica la carpeta
    N-->>W: Referència i resultat
    W-->>C: Prova del destí o error
    break No es poden acreditar els drets o la destinació
        C-->>P: Bloqueja la petició
    end
    C-->>P: Enllaç sense ruta
    P-->>R: Comparteix l’enllaç
    R->>M: Supera el repte i envia el formulari
    M->>C: Demana una reserva per a l’aportació
    C-->>M: Identificador d’aportació i permisos de pujada
    R->>M: Envia els fitxers per fragments
    M-->>R: Progrés i rebut provisional
    loop Per cada fitxer complet i verificat
        M->>C: Confirma el fitxer segellat
        Note over C: El treballador recull la feina
        C->>W: Ordena el lliurament autoritzat
        W->>C: Revalida el destí fixat
        C-->>W: Permís específic o denegació
        opt Permís i destinació vigents
            W->>N: Comprova la carpeta exclusiva de l’aportació
            W->>N: Crea sense substituir en zona restringida
            W->>N: Verifica, publica i comprova el resultat
        end
        W-->>C: Rebut verificat o incidència per fitxer
    end
    M->>C: Consulta l’estat de l’aportació acreditada
    C-->>M: Estat només de l’aportació pròpia
    M-->>R: Confirmació o elements pendents
    C-->>P: Avís i registre de recepció
```

La petició pública no admet cap camp de ruta final, ni cap consulta de directori, baixada o historial compartit. El remitent no necessita compte. Un nou accés amb l’enllaç comú no recupera les aportacions anteriors. L’estructura relativa enviada s’accepta només quan l’organització ho permet i sempre dins la nova aportació.

### Publicació de la recepció

Per exemple, dues persones poden aportar `cartell.pdf` a la mateixa sol·licitud. El panell mostra `Materials rebuts/Aportació-01/cartell.pdf` i `Materials rebuts/Aportació-02/cartell.pdf`. Els noms són il·lustratius. La ruta real es vincula a un identificador opac, independent del nom i del correu de la persona.

1. Reservar la subcarpeta de l’aportació una vegada. Crear-la sense generar cap directori superior i validar-ne la identitat. Si la resposta es perd, comprovar l’operació abans de reprendre-la. Crear una intenció única per fitxer i validar la generació de la petició. Si la destinació s’ha mogut o algú l’ha substituït, aturar-se. Mai canviar a una carpeta genèrica per sortir del pas.
2. Enviar el fitxer segellat a una ubicació de preparació restringida, identificable i separada de les carpetes sincronitzades visibles. Comprovar mida i resum. Si cal anàlisi, no publicar fins a obtenir resultat conforme.
3. Revalidar just abans de fer visible el fitxer. Usar una operació de l’API que respecti la creació exclusiva i la identitat de la destinació. Verificar el resultat final, inclosa la versió. Només estalviar-se una relectura si hi ha continuïtat d’identitat, versió i integritat demostrada.
4. Si el nom coincideix, no substituir. Dins d’una mateixa aportació, rebutjar els noms equivalents abans d’escriure i permetre que el remitent els corregeixi. Una col·lisió posterior requereix reconciliació. Si el nom ha de ser literal, deixar-ho en revisió interna. El missatge públic no indica si ja hi havia un document amb aquell nom. [P13, P19 i P20](proof-of-concepts.md) decideixen quines variants es poden habilitar.
5. Sense publicació segura demostrada, oferir només una bústia aïllada si supera les mateixes comprovacions aplicables o deixar la modalitat desactivada. Un procés manual de classificació posterior requeriria acceptació explícita. No equival al lliurament automàtic a la carpeta escollida.

## Gestor de transferències

A dalt, resumir bytes confirmats sobre el total, elements acabats i fase actual. A sota, permetre filtrar pendents, en cua, actius, completats, en pausa i amb incidències. En una fila, indicar nom, mida, progrés, velocitat recent i mitjana, temps estimat, reintents i motiu de l’última aturada. Oferir pausa, represa i cancel·lació per element o lot, i reintent individual o de tots els errors recuperables.

- Calcular el progrés global amb bytes únics confirmats dividits pels esperats. Comptar a part els fitxers buits. La velocitat recent es pot suavitzar en finestres de 10 s i la mitjana es calcula sobre temps de transferència efectiu. Indicar quan el temps restant és incert i separar cua i verificació.
- Dibuixar l’avenç local com a màxim quatre cops per segon. Per a la resta, provar una [connexió SSE](https://developer.mozilla.org/en-US/docs/Web/API/Server-sent_events/Using_server-sent_events) per vista, compartida pel lot, amb canvis agregats cada segon, cursor i instantània en reconnectar. Desactivar l’acumulació al proxy per a aquesta ruta. Si cau, consultar amb retard creixent de 5 a 30 s i aturar en sortir. Una sessió caducada tanca també la subscripció.
- Persistir transicions immediatament. Agrupar les mostres de progrés d’elements actius amb canvis, com a màxim un cop cada 10 s per element, amb resum final. El registre durable de posicions de pujada és independent. L’usuari públic només rep l’estat propi.
- A la web pública, mostrar "Has enviat els 12 fitxers. N’estem comprovant la recepció." i, quan toqui, "Hem rebut 11 fitxers. Un encara està pendent." Al panell, indicar quins s’han desat a Synology i quins estan en revisió. Si cal tornar a obrir un origen local, dir "Torna a triar el fitxer per continuar des del punt desat."

## Historial, edició i estadístiques

El tauler inclou transferències, peticions i enllaços actius, caducats, exhaurits i revocats, filtres per data i responsable, recepcions, avisos i activitat. Sessions i factors es gestionen a Seguretat. Arrels, quotes i perfils de marca es gestionen amb permisos específics.

Es pot canviar el text, l’idioma o la data abans del venciment sense canviar l’URL. Versionar i registrar cada canvi. Ampliar el termini requereix revalidar drets, retenció i espai. Un canvi de política de protecció invalida sessions derivades. Canviar la selecció, el destinatari protegit o la carpeta de recepció crea un recurs nou. Duplicar una configuració no copia credencials, destinataris, usos, fitxers ni secrets.

| Mesura | Definició |
|---|---|
| Visita | Accés validat a la vista, agrupat per sessió. Comptar per separat càrregues tècniques i errors. Els robots i enllaços reenviats impedeixen deduir persones úniques. |
| Inici de baixada | Primer byte emès en un intent, o resposta vàlida d’un fitxer buit. Distingir la reserva d’ús anterior a l’emissió. |
| Parcial | S’han emès dades però sense constància de cobertura completa i tancament correcte. Si falta evidència per una caiguda, indicar resultat desconegut. |
| Servit pel servidor | Respostes acabades sense error que cobreixen la versió sencera. Sumar la unió dels intervals per intent, fitxer i versió. Els primers 100 MB dues vegades continuen sent 100 MB únics i 200 MB emesos. |
| ZIP | Comptar un arxiu servit i les entrades incloses quan ha acabat correctament. Un ZIP parcial no acredita recepció de cada entrada. |
| Recepció | Fitxers acceptats, verificats, confirmats al destí i pendents, amb els seus bytes per fase. L’avís definitiu surt després del rebut. |

Observar al motor el que ha escrit i al proxy el final de la resposta. Si falta confirmació del darrer tram, identificar l’abast de la mesura. "El servidor ha completat la baixada" no acredita que el destinatari hagi desat o obert el document. Els avisos agrupen per intent, sense repetir-se per rang. Distingir adreça declarada i adreça verificada. Exportació restringida i auditada en JSON o CSV amb [protecció contra fórmules](https://owasp.org/www-community/attacks/CSV_Injection), sense secrets, rutes privades ni IP completes.

## Marca, idiomes i accessibilitat

A **Configuració → Marca** es defineix l’aspecte de la instal·lació. En enviar, compartir o demanar fitxers, **Personalitza la marca** permet canviar camps concrets per a aquell element i tornar a la marca general. La vista prèvia mostra pàgina i correu abans i després del repte d’accés. En publicar, es fixa la revisió. Vegeu [camps, permisos i exemples](branding.md).

Les previsualitzacions de fitxers són opcionals i separades dels originals. Al pilot, desactivar-les fins que hi hagi transformació aïllada i permisos específics.

Català per defecte amb catàlegs inicials també en castellà i anglès. Respectar tria explícita, preferència de l’enllaç i valor de reserva en aquest ordre. Versions de correu i pluralització per idioma, [formats locals](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/Intl), dates amb zona horària i proves automàtiques de claus absents. Comprovar en mòbil, teclat i lector de pantalla el focus, els errors associats al camp, els canvis de fase sense anunciar cada byte, el contrast i l’alternativa a arrossegar. Objectiu de revisió [WCAG 2.2 AA](https://www.w3.org/TR/WCAG22/).
