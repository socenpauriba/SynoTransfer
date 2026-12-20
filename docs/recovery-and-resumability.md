# Recuperació i represa

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

Un tall al 98 % ha de deixar una posició comprovable. Hi ha tres trams independents. El navegador pot reprendre fins al volum temporal. El motor pot verificar des d’allà sense el navegador. El connector pot haver de repetir l’enviament **local** a Synology si l’API no admet represa. El remitent no hauria de repetir el trajecte d’internet per una avaria d’aquest últim tram mentre conservem una còpia íntegra i autoritzada.

## Dades disponibles després de tancar la pàgina

| Lloc | Dades recuperables | Límit |
|---|---|---|
| Memòria de la pàgina | Cua, objectes `File`, velocitat, progrés provisional i peticions actives. | Es perd en tancar. Una pestanya en segon pla també es pot suspendre. |
| [IndexedDB](https://developer.mozilla.org/en-US/docs/Web/API/IndexedDB_API) | ID opac de lot i pujada, índex del fitxer, mida, data, últim punt conegut i, amb consentiment, referència local compatible. | L’usuari pot esborrar-la i el navegador pot [recuperar espai](https://developer.mozilla.org/en-US/docs/Web/API/Storage_API/Storage_quotas_and_eviction_criteria). Minimitzar noms i treure dades al final o en tancar sessió en equip compartit. |
| Galeta restringida | Continuació d’un intent concret que el servidor pot invalidar. | L’ID a IndexedDB no és una clau d’entrada. No desar-hi sessions de DSM, tokens d’enllaç ni contrasenyes. |
| PostgreSQL | Manifest, aportació, titular, drets, generació, reserves, intencions, rebuts, tasques i progrés orientatiu. | No acredita per si sol la durabilitat dels bytes. |
| Volum propi | Parcial i registre de fragments confirmats o objecte segellat amb rebut de verificació. | Font de la posició de `HEAD`. Sense accés verificable al volum, no anunciar un desplaçament. |
| NAS | Objecte permanent identificat i confirmat mitjançant l’API. | La resposta d’una petició perduda deixa el resultat pendent de comprovació. |

[Golden Retriever d’Uppy](https://uppy.io/docs/golden-retriever/) recupera metadades i determinats continguts petits. El límit predeterminat per fitxer a IndexedDB és de 10 MiB a la documentació consultada. Desactivar la còpia local de dades corporatives. Un fitxer de 500 GB no ha de dependre de l’espai del perfil del navegador.

### Compatibilitat a comprovar a P14 i P23

| Entorn | Camí inicial | Després de tancar |
|---|---|---|
| Chrome i Edge d’escriptori amb selector compatible | Oferir explícitament recordar l’accés al fitxer. [Els identificadors de fitxer es poden serialitzar](https://developer.chrome.com/docs/capabilities/web-apis/file-system-access#storing_file_handles_or_directory_handles_in_indexeddb). | Comprovar permís, demanar-lo amb gest de l’usuari si cal i tornar a obrir el fitxer. Si es denega o ha canviat, demanar selecció. |
| Safari i Firefox d’escriptori | Selector ordinari o arrossegament. | Preveure nova selecció. Tenir un sistema privat de fitxers per origen no equival a accés persistent al fitxer de l’ordinador. |
| iOS, Android, mode privat i navegadors gestionats | Selecció explícita, fragments petits i progrés confirmat. | Assumir suspensió, pèrdua de permisos o emmagatzematge. Provar fitxers de proveïdors al núvol que s’han de tornar a descarregar. |

Detectar [`showOpenFilePicker`](https://developer.mozilla.org/en-US/docs/Web/API/Window/showOpenFilePicker) en un context segur i provar l’operació amb permís real. La [taula de compatibilitat de File System Access](https://caniuse.com/native-filesystem-api) orienta la matriu, sense garantir la conducta d’una versió concreta. Els [Service Workers i Background Sync](https://developer.mozilla.org/en-US/docs/Web/Progressive_web_apps/Guides/Offline_and_background_operation) poden ajudar a sincronitzar estat curt. El navegador els pot aturar. [Background Fetch](https://developer.mozilla.org/en-US/docs/Web/API/Background_Fetch_API) té disponibilitat limitada. No posar la custòdia de transferències de dies en cap d’aquestes API ni interceptar secrets o dades amb una memòria cau fora de línia.

### Verificació del fitxer després de reobrir-lo

1. Recuperar l’intent després de comprovar titular i dret. En una petició oberta cal la prova particular de l’aportació. Sense aquesta prova, no revelar ni el nom dels fitxers previs.
2. Obtenir la posició durable i la generació. Validar mida total i metadades locals. Nom, mida, data i una mostra del principi i del final serveixen per descartar candidats. No demostren igualtat.
3. En reobrir un fitxer seleccionat de nou, comprovar **tot el prefix confirmat**. Recalcular per trams locals i verificar al servidor contra la seqüència de resums original, en lots acotats i sense tornar a pujar els bytes. Lligar la comprovació a l’intent i al cursor. No oferir una consulta pública de resums. Si ja hi ha un resum global inicial fiable, comparar-lo també amb el resultat final.
4. Si el prefix difereix, no escriure sobre el parcial. Permetre triar l’original o començar un element nou amb reserva independent. Si el prefix és idèntic, la combinació correspon al fitxer seleccionat ara. Sense resum inicial complet no es pot garantir que la cua encara no enviada sigui la prevista el primer dia. Per a enviaments que exigeixin aquesta garantia, calcular el resum complet abans de començar i assumir la lectura addicional.
5. Reprendre des del punt confirmat després de comprovar novament generació i drets. Si el fitxer canvia durant la lectura, interrompre i repetir la comprovació. El [protocol de fragments](transfer-engine.md) controla les escriptures i el resum final.

En una baixada, conservar intent, representació i intervals servits. El gestor del navegador o un client compatible ha de conservar el parcial local i demanar el rang correcte. La web no pot certificar que el fitxer hagi quedat al dispositiu. Davant una versió diferent o un origen sense rangs, no afegir bytes a un parcial anterior. Vegeu [respostes HTTP i ZIP](streaming.md).

## Màquines d’estats

Separar l’estat d’una transferència, el d’un fitxer, la vigència de l’enllaç i cada intent de baixada. Així una transferència íntegra pot tenir un enllaç revocat i una baixada parcial sense perdre el seu historial.

```mermaid
stateDiagram-v2
    [*] --> Pendent
    Pendent --> EnCua: reserva vàlida
    EnCua --> Preparant: torn
    Preparant --> Pujant: font accessible
    Preparant --> Verificant: fitxer buit
    Pujant --> Pausa: tall o pausa
    Pausa --> EnCua: permís i posició vàlids
    Pujant --> Verificant: cursor igual a mida
    Verificant --> Finalitzant: integritat i política vàlides
    Finalitzant --> Completat: temporal segellat
    Finalitzant --> Desant: recepció autoritzada
    Desant --> Comprovant: NAS respon
    Desant --> Incert: resposta perduda
    Incert --> Comprovant: localitzat
    Incert --> Reintentant: absència provada i ordre anterior acabada
    Comprovant --> Completat: destí i resum confirmats
    Comprovant --> Quarantena: discrepància
    Verificant --> Quarantena: contingut rebutjat
    Reintentant --> EnCua: torna al tram pendent
    Completat --> [*]
```

El diagrama mostra els estats d’un fitxer des que es posa en cua fins que se’n confirma la recepció. Les regles següents completen les transicions sense multiplicar fletxes.

| Àmbit | Transicions i condicions |
|---|---|
| Fitxer individual | Un error recuperable des de qualsevol fase activa conserva l’última fita confirmada i la fase de retorn. Passa a reintent amb pressupost o a pausa. Tornar d’`EnCua` a la fase pendent després de preparar-ne els recursos, sense demanar la font local si ja està segellada. |
| Error definitiu i quarantena | Si el fitxer és invàlid o s’esgoten els intents, registrar el motiu. Un rebuig de política o integritat no passa a completat per una repetició cega. Una nova versió requereix ID nou. Un resultat remot incert queda bloquejat fins que es resolgui. |
| Cancel·lació | Des de qualsevol estat no terminal, retirar permisos i passar a cancel·lació pendent. Tancar fluxos i comprovar efectes remots abans de declarar cancel·lat. Si hi ha objectes permanents confirmats, conservar els rebuts i indicar el resultat parcial. |
| Lot o aportació | Esborrany → manifest tancat → en cua → actiu → verificant o finalitzant → completat. En pausa si tots els elements pendents estan aturats. Completat parcialment només quan han acabat tots, n’hi ha algun de correcte i algun de fallit o cancel·lat. Si cap ha reeixit, error o cancel·lació. Un resultat incert encara és pendent. |
| Enllaç | Esborrany → actiu → caducat, exhaurit o revocat. Ampliar abans de caducar exigeix nova revisió. Un enllaç revocat no es reactiva. Pausa administrativa amb motiu i nova validació abans de reobrir. La vigència és independent de l’estat dels bytes. |
| Original del NAS | Referència seleccionada → validada → disponible o bloquejada. Canvi d’identitat, versió, arrel o permís suspèn l’ús. Exigir nova selecció quan calgui. Els estats de pujada no s’apliquen als originals. |
| Intent de baixada | Reservat → en cua → descarregant → parcial o servit. Parcial → en cua només per al mateix intent i versió. Pot acabar cancel·lat, caducat, revocat o amb error. El còmput d’intervals es defineix als [fluxos de producte](product-flows.md). |

Persistir la transició amb revisió esperada, clau de l’ordre i esdeveniment a la mateixa transacció. Rebutjar qualsevol salt no previst. Un reintent autoritzat d’un lot parcial crea un intent successor dels elements pendents i recalcula el resum del lot, sense reescriure l’historial. Una petició que admet aportacions indefinides no té un únic estat de pujada.

## Reconciliació després d’una fallada

En arrencar, comprovar identitat del volum i disponibilitat real de PostgreSQL abans d’admetre trànsit. Un muntatge buit per error no prova que s’hagin esborrat les dades. Recuperar primer operacions actives interrompudes, reserves vençudes i lliuraments incerts. Fer després un inventari per lots amb límit de recursos. Provar cada cinc minuts les feines encallades i cada nit la resta, ajustant l’interval a la mida real.

| Finestra de fallada | Evidència i actuació |
|---|---|
| Creació confirmada a la base sense parcial | Si la posició era zero, completar l’alta idempotent. Si hi havia dades acreditades, bloquejar, alertar i investigar volum o còpia. |
| Dades sense registre de fragment complet | Bloqueig exclusiu, verificació de l’últim registre íntegre i retirada només de la cua no confirmada del parcial identificat. Una discrepància dins del tram ja confirmat és incidència d’integritat. |
| Registre durable sense resposta o amb PostgreSQL endarrerit | Reconstruir la posició pel registre, actualitzar el resum i respondre al HEAD. No cobrar dues vegades. |
| Últim fragment acceptat, avís perdut | Detectar longitud completa encara pendent i recrear la feina única de verificació. El client pot consultar sense reenviar el fitxer. |
| Fitxer segellat, transacció de finalització perduda | Comprovar ID, mida, resum, generació, política i destinació. Repetir la transició si és vàlida. Si hi ha dues còpies o una ordre incompatible, immobilitzar-les. |
| Creació de la carpeta amb resposta desconeguda | Bloquejar els lliuraments de l’aportació. Comprovar la reserva única, l’arrel, la identitat del directori i si hi ha un intent actiu. No reaprofitar una carpeta només perquè el nom coincideixi. Sense prova de propietat, passar a revisió. |
| API de Synology interrompuda, sessió caducada o treballador mort | Consultar la zona de recepció i el destí final pel vincle exacte. Si és el mateix objecte verificat, completar el rebut. Si és parcial, aliè o no es pot provar l’absència, no sobreescriure ni tornar a enviar. |
| Error de disc, quota o reserva | Aturar abans de confirmar més bytes. Revisar sincronització i espai, restablir reserva, tornar a validar el prefix i reprendre. Si el dispositiu falla, activar el pla de restauració. |
| Fitxer sense registre | Aïllar només dins de l’espai propi, conservar evidència i comparar inventari amb còpies i intencions. Una ruta d’aspecte conegut a Synology mai és motiu d’eliminació automàtica. |
| Reinici del NAS o tall d’alimentació | Atendre primer volum, claus, rellotge, base i revocacions. Reobrir per etapes després de reconciliar. La pèrdua física del volum temporal pot requerir tornar a enviar dades. [Recuperació del servei](deployment.md). |

### Neteja sense curses

Retirar primer l’accés pel rellotge i la revisió. Comptar referències d’altres enllaços, derivats, retencions d’incidència, comprovacions pendents i fluxos vàlids. Sota bloqueig, marcar l’objecte **en retirada** només si no queda cap dret ni ús legítim. Aquesta marca exclou noves referències. Revalidar generació i propietat al motor, traslladar a una paperera pròpia inaccessible i confirmar la supressió física abans d’alliberar la reserva. Si cau el procés, repetir segons la marca i l’inventari.

Un parcial abandonat es determina per l’últim progrés real, el termini de represa aprovat i l’absència d’una operació vàlida. Les consultes d’estat no allarguen la custòdia. Si hi ha un lliurament incert, obrir incidència abans que venci la retenció. No purgar silenciosament l’única còpia acceptada. Cap treballador de neteja temporal té mètodes d’esborrament sobre les carpetes corporatives. [Terminis i claus del model](data-model.md).
