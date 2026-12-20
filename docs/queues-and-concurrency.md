# Cues i concurrència

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

Una plaça és el dret temporal a fer servir un recurs limitat, com una escriptura de disc o una lectura del NAS. Es concedeix abans de començar i s’allibera en tancar, fallar o pausar el flux. Posar un fitxer en cua no obre una connexió HTTP ni reserva un descriptor durant hores.

## Repartiment de la feina

| On | Què espera | Què es conserva |
|---|---|---|
| Navegador | Fitxers pendents, preparació de resums, pujada i represa. | Manifest mínim, posicions orientatives i referències locals quan es permeti. Els fitxers romanen a l’ordinador. |
| Control i motor | Torn dels fluxos directes, límits i places. | Intents, generació, reserves i posició durable. Les connexions obertes només existeixen al procés. |
| PostgreSQL i pg-boss | Verificació, anàlisi si s’exigeix, segellat, lliurament a DSM, ZIP preparat, notificacions, neteja i reconciliació. | Identificadors, versió esperada, prioritat, termini, intent i resultat mínim. Sense fragments, contrasenyes, rutes o URL secretes. |
| Treballador | Orquestració de feines persistents. | Ordre registrada abans de cridar el motor o connector. El servei que mou els bytes conserva el progrés real. |

La còpia HTTP d’un PATCH, un GET o un ZIP en directe necessita admissió i control del flux, sense una feina de cua per fragment. Si no hi ha lloc, proporcionar posició aproximada o `Retry-After` i tancar la petició. Quan arribi el torn, tornar a validar l’operació.

## Pujades al navegador

Uppy manté la cua visible i permet [pausa per fitxer, represa i reintent global](https://github.com/transloadit/uppy/blob/b1727e554af6e757cf6654ec077bce0a4c9059f3/packages/@uppy/core/src/Uppy.ts#L1461-L1587). Enumerar carpetes per lots, sense llegir-ne el contingut anticipadament. Reservar per avançat els usos i la quota global del lot. Preparar les metadades per grups i demanar una plaça i espai de treball per fitxer quan s’acosta el torn. Un lot de milers ha de poder mostrar-se amb files virtualitzades. No preparar milers de `Blob`, resums o peticions simultànies.

Començar la prova amb dues pujades per navegador, una per fitxer. Compartir el pressupost entre pestanyes quan sigui possible. El límit real resideix al servidor. En pausar, deixar d’assignar torns, cancel·lar la petició activa si es demana pausa immediata i consultar la posició del servidor en reprendre. Reprendre és tornar a la cua, no saltar-la. Cancel·lar invalida l’intent i inicia neteja segons les referències. Un error en un fitxer no torna a posar en cua els que ja estan complets.

Reintentar transport interromput o saturació transitòria amb espera exponencial i variació aleatòria. Proposta de pilot per a l’intent `n` des de zero, triar a l’atzar entre zero i `min(60 s, 2 s × 2^n)`. Respectar un `Retry-After` superior. Després de cinc intents sense progrés, pausar i mantenir la posició. En desconnexió coneguda, esperar la tornada de xarxa. Un canvi d’IP pot requerir revalidació, però no una pujada nova.

| Senyal | Tractament |
|---|---|
| 409 de posició, resposta perduda | `HEAD`, verificar la font i reprendre des del punt confirmat. |
| 401 renovable | Un únic bescanvi concurrent per concessió, seguit de consulta d’estat. |
| Denegació, expiració definitiva o revocació | No insistir. Informar sense revelar dades de tercers. |
| 413 per mida de fragment | Recalcular límit de petició i provar un fragment menor si es pot preservar la posició. Si és quota total, no repetir. |
| 429, 503 o dependència temporalment caiguda | Espera i reducció de concurrència. Evitar que reintentin alhora navegador, proxy i connector. |
| Error d’integritat repetit, conflicte o escriptura dubtosa | Aturar, conservar proves i reconciliar abans de repetir. |

## Cua de baixades

Per defecte, oferir una baixada individual o un arxiu conjunt. Per a una selecció llarga, proposar una cua seqüencial amb inici explícit del destinatari. Assajar dues baixades concurrents quan hi ha marge i destí local autoritzat. Un navegador pot bloquejar baixades múltiples i una resposta lliurada al gestor natiu no dona prou control a la pàgina per observar quan s’ha desat.

Per lots grans, oferir un manifest de noms públics, mides, resums disponibles i estat, sense secrets. Evitar carregar respostes senceres en `Blob` per simular una cua. L’escriptura progressiva a un fitxer local depèn de permisos i de les API del navegador. La persistència entre reinicis, la tria automàtica de carpetes i la descàrrega desatesa fiable són objectius d’un client d’escriptori.

## Equitat i saturació

Amb capacitat desconeguda, començar amb un sol flux. Si encara hi ha marge, provar-ne dos i després quatre de globals. A l’esglaó de quatre, admetre fins a dos per titular i dos per transferència, un lliurament a DSM i un ZIP o verificació intensiva. Les places de cada classe compten dins del total. L’admissió final s’obté de [mesures de recursos](performance.md).

1. Comprovar simultàniament places globals, classe, usuari o petició, enllaç, transferència i fitxer. Fer la reserva en ordre fix. Si manca un recurs, alliberar la resta i esperar fora de la transacció. La IP actua contra abusos, sense confondre moltes persones rere un mateix NAT.
2. Alternar titulars i després lots amb torn rotatori i dèficit compensat per bytes. Carregar al saldo les dades realment servides, amb un cost mínim per fitxer petit. Fer pujar de prioritat per antiguitat. Reservar capacitat de control per a revocacions i de dades per a peticions petites quan hi ha contenció.
3. Per a una baixada llarga sense represa, regular bytes per segon amb un pressupost compartit. No tallar-la per una simple rotació. Una plaça reservada o capacitat sobrant és necessària per garantir que una altra persona pugui començar. Si només hi ha una plaça i la lectura no es pot interrompre, mostrar aquesta limitació.
4. Reduir admissions davant augment sostingut de latència de disc, errors de DSM, memòria pròxima al límit o cua de connexions. Si un servei falla repetidament, obrir el circuit, deixar descansar la dependència i fer una única consulta innòcua abans de recuperar capacitat. Rebutjar primer ZIP i feines noves, preservant control i posicions.
5. Mesurar progrés en finestres de 30 s. Com a experiment, amb dues finestres saturades reduir a la meitat les noves places i, després de tres finestres estables, augmentar-ne una fins al sostre mesurat. Comparar amb límit fix i descartar l’adaptació si provoca oscil·lacions o perjudica clients lents.

## Feines que han de sobreviure a un reinici

**Proposta per al pilot**. PostgreSQL amb pg-boss, esquema i rol de cua separats, un treballador Node fora de Next.js i execució de les operacions pesants al motor o als connectors. El procés de control registra en una transacció la transició i l’ordre següent. [L’adaptador de Prisma de pg-boss](https://github.com/timgit/pg-boss/blob/c313b618d767038a30a65e52dd1cf35a344bbc94/src/adapters/prisma.ts#L1-L20) admet una transacció per crida. Les migracions i la supervisió de pg-boss s’han de tractar per separat. Fixar una versió publicada que ho admeti i verificar el rollback. Si no és compatible, registrar una ordre en una taula de sortida i lliurar-la amb reintents.

| Opció | Avantatge | Cost, risc o motiu per reconsiderar-la |
|---|---|---|
| Taula pròpia a PostgreSQL | Permet reclamar files sense esperar totes les altres amb [`SKIP LOCKED`](https://www.postgresql.org/docs/current/sql-select.html#SQL-FOR-UPDATE-SHARE). | Cal construir reserva, manteniment, reintents, caducitat, equitat i consola. El conjunt consultat amb files saltades no és una vista íntegra de l’estat de negoci. |
| pg-boss | Comparteix persistència i transaccions amb el control. Té [prioritats, reintents, detecció d’inactivitat i cua d’errors](https://github.com/timgit/pg-boss/blob/c313b618d767038a30a65e52dd1cf35a344bbc94/src/types.ts#L751-L839). | Vigilar creixement, índexs, autovacuum, esperes i connexions. Si la cua degrada les revocacions, reduir-ne la càrrega o separar-la. |
| Redis amb BullMQ | [Reintents i espera](https://docs.bullmq.io/guide/retrying-failing-jobs), cues de treball independents i [detecció de feines aturades](https://docs.bullmq.io/guide/workers/stalled-jobs). | Una segona font operativa, [durabilitat a configurar](https://redis.io/docs/latest/operate/oss_and_stack/management/persistence/) i doble escriptura amb PostgreSQL. Requereix taula de sortida i [feines idempotents](https://docs.bullmq.io/patterns/idempotent-jobs). Reservar per a una necessitat mesurada. |
| Procés en memòria o temporitzador del web | Útil per agrupar mètriques prescindibles. | Perdria ordres si el procés acaba. No serveix per assumir custòdia, netejar o notificar. |

### Contracte d’execució

Abans d’enviar el primer fitxer d’una aportació, reservar la subcarpeta al [registre d’aportacions](data-model.md). Una sola feina n’inicia la creació. Les altres esperen el resultat verificat. Si es perd la resposta, suspendre les escriptures d’aquella aportació. La concurrència entre aportacions es limita a destinacions separades. Dins de cada aportació, rebutjar duplicats després de normalitzar els noms i impedir dues ordres actives per al mateix camí. [Motiu i prova local](local-api-lab.md).

1. Crear una clau única de negoci, per exemple `lliura / fitxer / generació / destí`. Una comanda nova amb la mateixa clau recupera el resultat anterior. Una nova generació requereix decisió explícita. Les dades de cada intent viuen fora del missatge.
2. En reclamar, comprovar l’estat i incrementar el número de reserva. Fer una transacció breu. No retenir una connexió de PostgreSQL mentre es copia un fitxer. El motor i el connector accepten l’ordre vigent, registren el número i rebutgen qualsevol treballador anterior.
3. Distingir el [senyal de vida de pg-boss](https://github.com/timgit/pg-boss/blob/c313b618d767038a30a65e52dd1cf35a344bbc94/src/manager.ts#L803-L827) de l’avenç de bytes i del permís de seguretat. Provar renovació cada 20 s amb venciment als 90 s, més el retard de detecció del supervisor. Si el treballador només envia ordres, esperar-ne l’acceptació durable i programar comprovacions curtes. El servei que fa la còpia ha de renovar la seva pròpia reserva. Un procés viu també es pot haver encallat.
4. Si el treballador cau, reclamar la feina després del venciment i consultar l’operació externa. El número de reserva protegeix els estats de SynoTransfer. DSM pot haver acceptat una ordre anterior i desconeix aquest número. Bloquejar una segona escriptura fins a aclarir el resultat. Només un rebut verificat pot passar el fitxer a completat.
5. Confirmar el resultat amb la generació i la reserva actuals i crear la feina següent en la mateixa transacció. Si es perd l’acusament de la cua, la repetició consulta el rebut i acaba sense repetir l’efecte. No hi ha garantia d’una sola execució d’un efecte remot.
6. Classificar errors transitoris, definitius i de resultat desconegut. Provar tres reintents amb espera creixent i variació per a consultes transitòries dins del termini. Una denegació no es repeteix. Derivar errors esgotats a una cua separada, avisar, conservar-ne la causa depurada i exigir revisió de drets i estat abans de tornar-los a executar.

| Feina | Condició especial |
|---|---|
| Verificar, analitzar i finalitzar | Sobre la generació tancada. No publicar si manca cap comprovació obligatòria. |
| Lliurar i comprovar a Synology | Guardar la intenció abans d’enviar i el rebut abans de purgar el temporal. [Resultat ambigu](recovery-and-resumability.md). |
| Crear ZIP recuperable | Una feina per manifest de temporals, versions i configuració. Espai reservat abans de començar. Invalidació si canvien els drets. |
| Notificar | Un esdeveniment per versió, canal i destinatari. Usar clau del proveïdor si en té. Si es perd la resposta, una repetició pot duplicar el correu. Mai tornar a copiar dades per arreglar l’avís. |
| Expirar i netejar | Retirar drets sense esperar la cua. Eliminar només recursos propis identificats, sense referències ni lectures vigents. |
| Reconciliar i mantenir | Escaneig incremental amb cursor, límit d’IOPS i un sol responsable per partició. Reclassificar reserves vençudes, registres sense fitxer i feines òrfenes. |

Separar prioritats amb capacitat mínima per a reconciliació i sanejament. Una cua de correus aturada no pot impedir verificar una recepció. La revocació s’executa pel camí de control immediat. Una cua no n’és el rellotge. [Proves de caigudes](proof-of-concepts.md) i [alertes](observability.md).
