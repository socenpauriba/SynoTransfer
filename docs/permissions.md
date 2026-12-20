# Autorització de fitxers i enllaços

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

**Una operació s’admet només si coincideixen tots els permisos necessaris.** El rol de SynoTransfer permet una acció de negoci. Synology determina què pot fer la identitat al recurs. L’enllaç redueix l’abast a una selecció o una bústia. Si un dels tres controls és desconegut, la resposta és denegar o suspendre.

## Funcions i límits

| Identitat | Pot fer | Límits |
|---|---|---|
| Personal | Crear temporals propis, consultar activitat pròpia i retirar enllaços propis. | Cap accés a una arrel pel sol fet de tenir compte. |
| Editor autoritzat | Explorar i publicar dins les arrels assignades amb dret de lectura, baixada i compartició. | Ni les carpetes noves ni els fitxers d’un company es publiquen implícitament. |
| Responsable de recepció | Triar una carpeta on tingui dret a rebre i crear-hi una petició. | Necessita delegació de recepció de SynoTransfer i permís de creació de Synology. |
| Administració | Definir arrels, destí per defecte, perfils, quotes i revocacions. | MFA recent i registre del canvi. El càrrec no dona permís de lectura dels originals. |
| Administració de marca | Gestionar la [identitat general](branding.md), els camps bloquejats i la retirada de recursos. | MFA recent i registre del canvi. No permet explorar el NAS ni veure les sol·licituds. |
| Editor de marca d’un element | Personalitzar un enviament o una sol·licitud propis o delegats i revisar-ne la vista prèvia. | Cal autorització sobre l’element i sobre cada recurs. No pot canviar la marca general, el remitent verificat, els permisos ni la destinació. |
| Auditoria | Revisar esdeveniments i exportacions autoritzades. | Sense secrets, rutes completes ni contingut per defecte. |
| Destinatari extern | Veure instruccions i fitxers publicats o aportar contingut a una petició. | La recepció només pot consultar el rebut i l’estat de la pròpia aportació. |
| Connector de lectura | Llegir objectes resolts per l’autoritzador en arrels concretes. | Compte sense escriptura, administració ni gestió d’enllaços. |
| Connector de recepció | Crear aportacions noves en bústies concretes. | Sense accés general a originals. Prioritzar crear sense enumerar. Aïllar la comprovació posterior si exigeix lectura. |

Separar comptes tècnics per finalitat i, si canvia la confidencialitat, per conjunt d’arrels. Un únic compte amb accés a tota l’empresa invalida aquesta separació. La gestió d’enllaços natius queda desactivada. Un futur importador requeriria una identitat diferent amb el mínim accés possible.

## Dret del creador fora de sessió

L’API [`CheckPermission.write`](https://global.download.synology.com/download/Document/Software/DeveloperGuide/Package/FileStation/All/enu/Synology_File_Station_API_Guide.pdf#page=66) comprova la sessió actual. No permet atribuir la capacitat del compte de servei a l’autor de la compartició. El [camp de grups d’SSO](https://kb.synology.com/es-es/DSM/help/SSOServer/sso_server_service) reflecteix l’instant de l’entrada. No resol una baixa posterior.

| Evidència disponible | Què es permet |
|---|---|
| Credencial delegada documentada, limitada i revocable que permet reconsultar els drets de l’usuari | Prioritzar-la si P03, P06 i P07 demostren denegació després de perdre drets i continuïtat en tancar sessió. No s’ha acreditat encara. |
| Sessió interactiva personal vàlida | Navegació i comprovació inicial. Sense una altra font autoritativa, no publicar un enllaç personal que hagi de persistir. |
| Directori autoritatiu i àrea corporativa gestionada | Admetre només si el mateix directori controla tota l’ACL efectiva, no hi ha excepcions per objecte, es detecten canvis fora de SynoTransfer i el termini de propagació està mesurat. El responsable ha de poder aturar primer la publicació en canviar drets. |
| Només el SID tècnic i una llista local de grups | Insuficient per publicar en nom d’una persona. Conservar les transferències temporals i, si s’ha aprovat, una bústia corporativa independent. |
| Verificació fallida, informació caducada o autoritat fora de servei | No iniciar ni renovar lectures o lliuraments. Aturar els actius quan venci la comprovació curta. Posar recepcions a resguard. |

Per a una **bústia institucional**, el titular és una funció corporativa que administració ha aprovat per endavant sobre una carpeta fixa, amb compte de creació dedicat. Un empleat no pot convertir-hi una petició personal ni canviar-ne l’arrel. La baixa del gestor obliga a revisar l’assignació. La bústia només continua si el mandat institucional segueix vigent i té responsable actiu. Aquesta via no autoritza llegir originals i no resol una petició personal a una carpeta arbitrària.

Una pèrdua constatada d’accés individual, una baixa o la retirada del grup pertinent incrementa la revisió de permisos, invalida concessions derivades i interromp els fluxos afectats. Si es perd l’accés d’un membre d’una selecció, suspendre el lot sencer per defecte. La recuperació de permisos no reactiva l’enllaç. Cal una nova aprovació. Una còpia temporal pujada des de l’ordinador s’associa al titular de SynoTransfer i es congela en desactivar-lo. No s’utilitza aquesta via per convertir silenciosament una referència revocada en còpia.

## Resolució d’un objecte

1. L’explorador privat demana una pàgina sota el compte verificat. El connector crea referències opaques i breus associades a usuari, arrel i versió. Només presenta resultats que satisfan tant el dret de Synology com el de SynoTransfer.
2. En desar la selecció, l’autoritzador torna a resoldre l’objecte. Comprova identitat, tipus, ascendents, versió, compte actiu i operació prevista. Rebutja salts d’arrel, muntatges no autoritzats, dreceres i enllaços simbòlics sense confinament provat.
3. Per a fitxers dispersos o carpetes estàtiques, desa un manifest de referències. Assigna noms relatius públics independents de les rutes físiques. Detecta col·lisions amb les regles del consumidor i distingeix dues seleccions que tinguin el mateix nom.
4. Abans d’obrir, reprendre, afegir al ZIP o confirmar un lliurament, comprova de nou la versió i l’autoritat. Un canvi entre comprovació i ús només queda resolt amb una obertura condicionada verificable o un origen immutable protegit. Un segon `stat` aporta detecció, però no impedeix que s’hagin enviat bytes incorrectes.
5. El connector accepta un identificador d’operació d’un sol ús emès per control i el valida independentment. Obté la referència de control, mai una ruta enviada pel motor. Denega si no encaixen operació, destinatari intern, versió, finestra temporal o revisió de permisos.

```mermaid
flowchart TD
    R["Petició amb identificador opac"] --> L{"Enllaç i sessió vàlids?"}
    L -->|Sí| A{"Acció i objecte dins del manifest?"}
    A -->|Sí| O{"Titular i política vigents?"}
    O -->|Sí| T{"Origen temporal?"}
    T -->|Sí| B{"Temporal segellat i amb referència?"}
    T -->|No| N{"Dret i versió verificats a Synology?"}
    B -->|Sí| C["Reserva atòmica i permís curt"]
    N -->|Sí| C
    L -->|No| D["Denega sense revelar dades"]
    A -->|No| D
    O -->|No| D
    B -->|No| D
    N -->|No| D
    C --> V["Obre el flux i revalida mentre dura"]
```

El diagrama cobreix lectures. Per a una pujada s’exigeix el vincle entre petició, enviament, fitxer i escriptor, la reserva de quota i, abans de publicar, la destinació original vigent.

## Accés sense compte

Proposta de referència per a `https://transfer.example.org`. Generar 32 bytes aleatoris amb el generador criptogràfic del sistema, codificar-los en Base64URL i desar-ne només el resum SHA-256 indexat. És un secret d’alta entropia, diferent d’una contrasenya triada per una persona. Fer revocables els enllaços sense data de caducitat, exigir responsable, revisió periòdica i quotes, i preferir una data explícita.

- L’URL porta el secret al [fragment](https://developer.mozilla.org/en-US/docs/Web/URI/Reference/Fragment). El navegador carrega una pàgina sense dades, retira el fragment de l’historial amb `replaceState` i bescanvia el secret mitjançant POST amb el cos exclòs dels registres. El fragment pot quedar al correu, al porta-retalls o en mans d’un script compromès. Suprimir recursos de tercers, previsualitzacions automàtiques i analítica. Provar els clients de correu que reescriuen enllaços.
- Una primera visita o un escàner de correu no consumeix un ús. Si s’exigeix contrasenya, verificar-la amb Argon2id abans de revelar dades. Per assegurar la bústia de destí, enviar un codi d’un sol ús de vida curta al correu preassignat, amb límit d’intents i bloqueig proporcional. Guardar un verificador protegit amb secret extern, invalidar el codi anterior i no permetre canviar el destinatari. Un correu autodeclarat continua sense verificar.
- Crear una galeta de sessió pública opaca, `Secure`, `HttpOnly`, `SameSite` i només per a l’amfitrió. Vincular-la al recurs i a l’operació. Amb diverses pestanyes, separar autoritzacions per enllaç i per aportació. No desar el secret ni els permisos a l’emmagatzematge web. Per a una baixada nativa, fer servir la galeta i un ID efímer insuficient per si sol.
- El servidor atorga permisos breus per a l’acció, fitxer, límit de bytes o rang, versió, audiència, revisió i hora límit. Preferir referències opaques i comprovació en línia. Els URL signats poden servir per a un objecte temporal en un servei extern si es verifica també la revocació. Una signatura vàlida fins demà no permet retirar l’enllaç avui per si sola.
- Només es pot mostrar de nou el secret quan es crea o es regenera l’enllaç. Per enviar-lo en diferit, generar-lo al procés d’enviament o conservar-lo xifrat en una safata de sortida de vida breu fins que el proveïdor accepti el missatge. No registrar l’URL. Un reenviament posterior pot requerir rotació explícita o un enllaç nou per destinatari.

### Comptadors i ús únic

En prémer Descarrega o Envia, fer una transacció curta que bloquegi l’enllaç i la quota en ordre fix, validi caducitat i revisió, i reservi un ús per operació lògica amb clau d’idempotència. Dos clients que competeixen per l’últim ús obtenen com a màxim una reserva. `HEAD`, un canvi de rang i els reintents del mateix intent autoritzat no en creen un altre.

En una baixada, consolidar la despesa abans d’emetre el primer byte, o de completar una resposta buida. Permetre durant el termini de represa només el mateix intent i principal, amb límit d’intervals, solapaments i bytes totals. Una reserva sense emissió demostrable es pot retornar en expirar. Davant un resultat ambigu, retenir-la fins a reconciliar. Una única baixada lògica no impedeix que el destinatari copiï el fitxer després de rebre’l.

En una petició, reservar enviament, nombre de fitxers i bytes abans del primer fragment. Comptar un enviament en acceptar el primer contingut, inclòs un fitxer buit vàlid. Alliberar la capacitat de disc només amb evidència de retirada. Un avortament no reinicia automàticament la quota d’abús. Per a peticions de diversos remitents, l’enllaç comú només permet **iniciar** una aportació. Recuperar-ne una d’existent exigeix la seva sessió o un rebut secret independent més la verificació aplicable.

[OWASP sobre autorització](https://cheatsheetseries.owasp.org/cheatsheets/Authorization_Cheat_Sheet.html), [ús de testimonis a URL](https://www.rfc-editor.org/rfc/rfc6750.html#section-2.3) i [propietats de les galetes](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Set-Cookie) fonamenten els controls. Els valors temporals són [propostes de pilot](session-management.md).
