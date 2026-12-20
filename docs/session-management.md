# Sessions, permisos temporals i revocació

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

Un fitxer d’1 TB a 20 Mbit/s necessita almenys 4 dies, 15 hores, 6 minuts i 40 segons. Obrir una sessió d’administració de cinc dies per cobrir aquest cas exposaria tot el panell. La proposta separa la decisió de transferir un fitxer del dret a donar ordres noves.

## Durada de cada element

Valors inicials per al laboratori, ajustables segons la sensibilitat, la durada prevista i les proves. Els rellotges de seguretat es controlen al servidor. Usar UTC per a les dates persistents i temps monotònic per a les esperes locals. [OWASP distingeix inactivitat, durada absoluta i renovació](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html).

| Element | Abast | Caducitat i recuperació proposades |
|---|---|---|
| Sessió interactiva | Persona, dispositiu, factors i permisos privats. | 15 min d’inactivitat i 8 h totals. Reautenticació de menys de 5 min per canviar factors, drets, arrels o secrets. Les pujades i les consultes automàtiques no la prolonguen. |
| Sessió personal de Synology | Consultes del titular a una aplicació DSM. | El límit real el determina DSM. Descartar en tancar sessió i provar `logout`. Demanar una nova autenticació si no hi ha delegació oficial. |
| Sessió tècnica de Synology | Compte i arrel de lectura o recepció. | Reutilitzar només mentre hi ha feina autoritzada. Tancar després de 5 min sense feina i provar rotació entre operacions. No provocar un inici duplicat durant una còpia activa. |
| Enllaç | Manifest o petició i revisió de política. | Data de negoci o permanència explícita amb responsable. Un canvi de política torna a validar els permisos derivats. |
| Sessió pública | Accés a una transferència o una aportació. | Provar 30 min sense activitat i 12 h totals per iniciar accions. En expirar, tornar a validar l’enllaç i el repte per iniciar noves operacions. |
| Autorització de transferència | Actor, enllaç, fitxers, operacions, revisió i pressupost. | Estat persistent revocable. Provar finestres de 24 h renovables amb progrés i dret vigent. Fixar un màxim explícit per operació a partir de la previsió i la caducitat, amb ampliació aprovada si cal. |
| ID de pujada | Localitzador d’un objecte parcial. | Viu mentre el parcial es conserva. No acredita cap permís. Reobrir-lo requereix la concessió i el mateix titular. |
| Permís de petició | Un verb sobre un objecte i, si escau, posició i bytes. | 60 s per començar, emès després de sortir de la cua. Si caduca abans d’obrir, demanar-ne un altre. Un cop obert s’aplica el control de flux actiu. |
| Permís de flux actiu | Dret intern a continuar una connexió concreta. | Revalidar cada 5 s i tenir un termini local màxim de 15 s sense decisió nova. Interrompre immediatament en rebre una denegació. |
| Connexió HTTP | Transport de bytes. | Terminis d’establiment i manca de progrés [per capa](streaming.md). Reconstruïble sense duplicar l’operació. |
| Tasca en segon pla | Treball identificat per intent i generació. | Reserva d’execució de 90 s amb senyal cada 20 s com a prova. Un senyal confirma vida del procés. El dret a publicar es comprova de nou. |

Una autorització de 24 h no és un secret reutilitzable durant 24 h per a qualsevol acció. El servidor conserva la decisió i la revisió. El client rep una galeta restringida al flux, separada de la sessió general, amb identificador rotatori i un registre per dispositiu. Els permisos interns no viatgen amb l’URL. Un tancament voluntari al panell elimina les galetes personals i les de continuació del dispositiu, sense invalidar enllaços ja publicats ni cancel·lar automàticament lliuraments acceptats. El control "Revoca el dispositiu" atura també els mandats d’aquell dispositiu. L’acció de seguretat "Revoca-ho tot" talla també sessions, mandats i enllaços del titular.

## Renovació i interrupció

```mermaid
sequenceDiagram
    participant B as Navegador
    participant M as Motor
    participant A as Autorització
    participant C as Connector
    participant D as Synology
    B->>M: PATCH amb posició o GET amb rang
    M->>A: Verifica operació i revisió
    A-->>M: Permís curt o denegació
    opt Lectura d’un original
        M->>C: Referència i permís de lectura
        C->>A: Resol i comprova audiència i drets
        C->>D: Demana la versió autoritzada
        D-->>C: Flux o error de sessió
        C-->>M: Bytes o interrupció explícita
    end
    loop Mentre hi ha progrés i autorització
        M->>A: Revalida el dret del flux
        A-->>M: Continua fins al límit o atura
    end
    alt Cal obrir una altra petició i el dret és vàlid
        B->>M: Sol·licita continuar el mateix intent
        M->>A: Revalida el dispositiu i la concessió
        A-->>M: Autoritza només el nou pas
        M-->>B: Renova la prova de continuació
    else Hi ha una revocació
        A-->>M: Invalida la generació
        A-->>C: Cancel·la la lectura o l’escriptura
        M-->>B: Interromp i impedeix reprendre
    end
```

El navegador arriba al motor a través del proxy del seu àmbit. El control només rep ordres internes. La caducitat del permís inicial no talla una connexió oberta mentre segueixi vigent el permís de flux. El client demana una renovació quan necessita una altra petició, per exemple després d’un tall o en iniciar el fragment següent.

Per renovar, bloquejar breument la concessió, validar sessió de continuació, dispositiu, revisió, estat, titular, permisos actuals, mides, ús i límit absolut. Canviar la referència de continuació de manera atòmica. Una doble petició idèntica amb la mateixa clau recupera el mateix resultat lògic. Coordinar pestanyes i reintents perquè una cursa legítima no sembli un robatori. Reutilització incompatible amb l’última rotació implica bloqueig i verificació nova. Si es perd la resposta i no es pot reconstruir de manera segura, repetir el repte, conservant els bytes. [RFC 9700, rotació de credencials OAuth](https://www.rfc-editor.org/rfc/rfc9700.html#section-4.14) és la referència quan el proveïdor n’emet.

Una sessió tècnica caducada abans del primer byte es recupera amb un sol nou inici i revalidació. Després del primer byte, no concatenar una segona resposta sense prova de versió i posició. En escriptura amb resposta perduda, marcar resultat desconegut i [reconciliar](recovery-and-resumability.md). Reiniciar un procés invalida els permisos locals, però no els identificadors persistents.

## Política segons el motiu del tall

| Fet | Connexions i noves accions | Dades i recuperació |
|---|---|---|
| Caduca l’enllaç de baixada | Cap inici nou. Per defecte s’atura a l’hora indicada. Opcionalment, concedir fins a 30 min per acabar el mateix intent amb activitat recent, sense canviar fitxers. | Reprendre dins del marge només amb el mateix intent, versió i saldo. Després, renovar el dret per decisió del titular. |
| Caduca la petició | Mateixa política per als fitxers ja començats. Sense afegir fitxers nous. | Un fitxer acceptat íntegrament dins del termini pot acabar verificació i entrega si es manté el mandat de recepció. Els parcials caducats segueixen la retenció. |
| Desconnexió, canvi de xarxa o inactivitat | Alliberar la plaça. Un canvi d’IP extern és un senyal de risc, no l’única identitat. Si cal, tornar a validar el destinatari. | `HEAD` de tus o rang validat. Si no queda autorització, pausa fins que es torni a verificar. |
| Revocació manual, incident, pèrdua d’ACL o baixa | Sense gràcia. Denegar noves obertures i impedir que els treballadors confirmin resultats. | Interrompre, posar parcials a resguard, bloquejar derivats i conservar evidència. No intentar recuperar bytes ja rebuts pel client ni esborrar fitxers permanents. |
| Autoritat inabastable o rellotge inconsistent | Tancar l’admissió de les operacions afectades. Aturar els fluxos quan caduqui la comprovació vigent. | Mantenir l’estat recuperable, sense emetre cap permís per defecte. |

La gràcia opcional es fixa abans de publicar i es comunica al destinatari. És una sola data límit calculada sobre la caducitat original. Tornar a connectar no la desplaça.

## Propagació d’una baixa

1. Confirmar en una transacció la revocació, l’increment de generació i l’esdeveniment persistent. Qualsevol nova obertura posterior consulta l’estat actual, sense rèpliques amb retard.
2. Enviar una invalidació interna. El motor i el connector mantenen registres de cancel·lació per concessió, enllacen els contextos de lectura i escriptura i tanquen els fluxos actius. Nginx ha de propagar la desconnexió. Un ZIP en preparació també es cancel·la.
3. Si es perd l’avís, el temporitzador local independent del bucle de còpia cancel·la l’operació a tot estirar en vèncer el permís del flux. En reprendre activitat després d’una suspensió, revalidar abans d’escriure cap byte nou. [NOTIFY](https://www.postgresql.org/docs/current/sql-notify.html) només accelera el senyal. No conté secrets ni substitueix la taula d’esdeveniments.
4. Si Synology ja ha acceptat l’operació, la cancel·lació HTTP no garanteix desfer-la. Verificar què ha quedat escrit en zona restringida. No anunciar èxit ni publicar un parcial. Un fitxer permanent ja rebut queda sota la política del NAS.

Distingir el temps entre el canvi extern i la detecció del temps entre la confirmació local i l’aturada. L’objectiu amb avís és p95 inferior a 2 s per al segon tram. El pressupost de 15 s cobreix la pèrdua del senyal, no un retard desconegut a DSM. L’aplicació no pot recuperar bytes que ja són al proxy, al sistema operatiu o al dispositiu. Si cal revocació externa immediata i no hi ha cap font prou ràpida, no habilitar els enllaços persistents afectats.

### Bytes que poden continuar en trànsit

El temps de tall s’ha de traduir a volum de dades. A 1 Gbit/s de cabal útil constant, 2 s equivalen a 250 MB i 15 s a **1.875 MB decimals** per flux, abans de considerar altres búfers i el retard extern. El percentil 95 no és un màxim. Si la política només tolera unes desenes de MB, els terminis inicials de laboratori poden ser insuficients.

Per a contingut sensible, provar un límit de bytes pendent de revalidació, a més del termini de temps. El motor atura l’emissió en arribar al primer dels dos límits. Repartir el pressupost entre les lectures simultànies del mateix mandat i incloure-hi rangs i ZIP. No acumular autoritzacions anticipades. Cada concessió ha de quedar vinculada a una revisió vigent i a una quantitat concreta. Reservar marge per a les dades que el proxy i el sistema operatiu ja han acceptat.

Exemple de cost. Una finestra de 32 MiB a 125 MB/s s’esgota en uns 268 ms i exigeix unes 3,7 decisions per segon amb el flux sostingut. Mesurar a P07 i B10 l’efecte sobre cabal, espera de control, bytes emesos després de revocar i bytes que arriben al client. Si no es pot garantir la cota aprovada, restringir el perfil o no publicar-lo. Cap mesura posterior pot retirar dades ja rebudes.

## Dispositius i incidències

Mostrar al titular dispositiu aproximat, última activitat, mètode i data d’entrada. Permetre retirar-ne un o tots i rebre avisos de sessió nova, recuperació o canvi de factor. No confiar en una empremta del navegador com a credencial. Rotar galetes en elevar privilegis i invalidar memòries cau de sessió quan hi ha una baixa.

Limitar intents per compte, origen i enllaç amb espera creixent, pressupost global i respostes uniformes. Evitar bloquejos indefinits que algú pugui provocar contra tercers. Revisar els límits d’Auto Block a DSM perquè el connector pot concentrar l’IP de moltes persones. No reintentar automàticament contrasenyes o OTP incorrectes. [Recuperació de comptes](authentication.md) i [alertes](observability.md).
