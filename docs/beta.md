# Funcionament de la beta

## Usuaris i permisos

Cada persona necessita un compte personal de Synology amb accés a File Station. L’administrador pot afegir els comptes a `team` o [sincronitzar-los amb DSM](dsm-directory.md). El permís `publish` permet compartir originals. El rol `admin` dona accés a la configuració, l’activitat i la resolució d’incidències. El connector rebutja els administradors del NAS.

Si encara no has configurat el segon factor de SynoTransfer, demana un codi d’alta a l’administrador. Caduca al cap de 24 hores. Entra amb el teu usuari i la contrasenya de Synology i, si DSM el demana, introdueix el codi del NAS. A continuació, escriu el codi d’alta, escaneja el QR amb l’aplicació d’autenticació i confirma el codi temporal. Evita compartir el QR o els codis en captures de pantalla.

Un cop activat el segon factor, només et caldrà el codi temporal de SynoTransfer després d’identificar-te a Synology.

El tauler tanca les sessions després de 90 minuts d’inactivitat o 12 hores en total. A la pàgina del compte pots tancar una sessió concreta o desconnectar els permisos del NAS.

Quan tanques la sessió del tauler, l’autorització ordinària de File Station es manté fins al límit de `grantHours` si el NAS l’accepta. SynoTransfer conserva la sessió xifrada i descarta la contrasenya personal després de l’accés.

## Caducitat dels enllaços

A **Administració → Polítiques**, marca "Permet enllaços sense caducitat" a les modalitats que vulguis. En una instal·lació nova només està marcada per a les sol·licituds. Cada enllaç nou té una durada en dies fins que tries "Sense caducitat". Desactivar aquesta opció a les polítiques conserva la durada dels enllaços publicats.

Obre un enllaç actiu i tria **Canvia la caducitat** per treure la data o tornar a fixar un termini. Els dies es compten des del canvi. L’adreça, la protecció i els usos consumits es mantenen. Un enllaç revocat o caducat no es pot reobrir.

Les còpies d’un enviament sense caducitat ocupen espai fins que retires l’enllaç o hi fixes un termini i venç. Per a les sol·licituds i les comparticions sense caducitat, SynoTransfer comprova cada minut si File Station encara accepta la sessió. Passat el límit ordinari, només la pot utilitzar per a aquests enllaços actius. Els permisos sobre els fitxers i les carpetes es tornen a comprovar a cada operació.

Si DSM tanca la sessió, torna a entrar amb el segon factor. Es reprenen els lliuraments de sol·licituds sense caducitat que només esperaven aquesta autorització i que encara no havien començat a escriure el fitxer. Si falta un permís o no se sap si el NAS ha desat la còpia, cal revisar el lliurament. **El meu compte → Desconnecta el NAS** retira l’autorització també per als enllaços sense caducitat.

## Enviar des de l’ordinador

Tria els fitxers o una carpeta, escriu el títol i escull la protecció. Pots conservar les subcarpetes d’origen. El servei rebutja dues entrades que ocuparien el mateix camí. Si hi ha dos fitxers amb el mateix nom en carpetes diferents, conserva l’estructura per distingir-los.

La pujada es divideix en fragments de 4 MiB. El navegador llegeix cada fitxer per calcular un resum del conjunt de fragments abans de transmetre’l. En una reconnexió consulta la posició confirmada. Si has tancat la pestanya, torna a obrir l’esborrany i tria el mateix fitxer. El navegador comprova el contingut complet i els fragments anteriors. Un altre fitxer amb el mateix nom i mida no es pot afegir a mitja pujada.

L’enllaç es publica quan el nombre de fitxers verificats coincideix amb el previst. Si cancel·les un element d’un enviament, retira l’esborrany i crea un enviament amb la selecció definitiva. Cada enviament té còpies pròpies. Retirar-lo no afecta les còpies d’un altre enllaç.

## Rebre fitxers

En crear una sol·licitud pots mantenir la bústia predeterminada o navegar fins a una carpeta habilitada. La persona i el compte de servei han de tenir accés d’escriptura. SynoTransfer comprova els drets en triar la destinació i abans de desar-hi cada fitxer. Cal poder crear subcarpetes. Si el servei només pot crear fitxers, la recepció queda bloquejada.

Una sol·licitud pot admetre un lot més gran que el volum temporal. Cal que hi càpiga cada fitxer individual. La reserva es fa abans del primer fragment i s’allibera després de verificar el lliurament. Quan falta espai, el navegador espera i ho torna a provar. Si poses una pujada en pausa a mà, l’hauràs de reprendre. En canvi, tots els fitxers d’un enviament temporal han de cabre alhora.

L’aportació crea una subcarpeta `ST-<identificador>` i conserva a sota els camins escollits pel remitent. Dues persones poden enviar fitxers amb el mateix nom. El formulari admet límits de nombre, mida, volum i extensions, un comentari i fins a deu camps personalitzats. La comprovació d’extensions no analitza el contingut.

| Estat | Què cal fer |
|---|---|
| Desat | El servidor ha tornat a llegir el fitxer del NAS i ha comprovat la mida i el SHA-256. Pots descarregar el rebut. |
| Verificant o desant | Espera que s’acabi la comprovació. Els altres fitxers poden avançar. |
| Ha fallat | Consulta el motiu. Pots repetir només aquest fitxer o reintentar els errors recuperables. |
| Pendent d’autorització | L’administrador ha de revisar els permisos i la carpeta original. Es conserva el contingut. |
| Pendent de verificació | El NAS podria haver acabat l’escriptura. El servidor comprova la destinació abans de confirmar el resultat. |

Des del tauler, obre la sol·licitud per seguir l’arribada dels fitxers. La vista del creador s’actualitza mentre la pestanya és visible. Cada aportació mostra els bytes rebuts i quants fitxers s’han desat. Quan es desa el primer, pots copiar el camí de la subcarpeta al NAS. Els administradors tenen un accés directe als lliuraments pendents que poden revisar.

### Avisos i descàrregues privades

Per rebre un avís per lot, activa les notificacions a **El meu compte** i a la sol·licitud. També pots obrir una sol·licitud activa i triar **Edita**. Cal tenir una adreça configurada al compte i un proveïdor de correu actiu. Quan tots els fitxers del lot tenen un resultat, reps un sol correu amb el nombre de fitxers desats, pendents de revisió i incomplets. Si una pujada queda en pausa, l’avís espera que es reprengui, es cancel·li o caduqui. Quan es resol una incidència, el tauler s’actualitza sense enviar un segon resum.

El botó **Veure els fitxers** obre el lot al tauler. Si cal, inicia sessió amb el compte que va crear la sol·licitud. Pots baixar cada fitxer desat, previsualitzar imatges compatibles o descarregar un ZIP que conserva les subcarpetes. Els fitxers sense confirmar queden fora del ZIP. Els rebuts per al remitent i els avisos de revisió als administradors són independents.

La caducitat o la revocació de la sol·licitud tanca la recepció pública. Els fitxers que ja han arribat continuen al NAS. Per baixar-los des del tauler, la destinació ha de continuar habilitada i el teu compte ha de poder llegir els originals. Un altre usuari no pot aprofitar l’adreça del correu per descarregar-los. Si algú mou o canvia un original, SynoTransfer atura la baixada.

L’enllaç públic identifica la sol·licitud. Una galeta del navegador identifica les aportacions que pots veure. Tornar a obrir el mateix enllaç en un altre dispositiu no permet consultar els resultats d’algú altre. La sessió de recepció dura set dies. Descarrega els rebuts abans d’esborrar les galetes. El JSON conté el nom, la mida, la data, el SHA-256 i la referència de cada rebut. No dona accés al NAS.

## Compartir originals

L’explorador mostra les arrels permeses al compte personal. La compartició en conserva la selecció i els resums dels fitxers. El servei llegeix l’original amb el permís personal, incloses les peticions de rang. Els fitxers nous s’inclouen per defecte. Cada enllaç té la seva pròpia configuració.

| Actualització | Inclou els fitxers nous | Quan canvia un original | Quan hi ha un fitxer nou |
|---|---|---|---|
| Automàtica | Sí | Es mostra la revisió comprovada. | S’hi afegeix si és accessible. |
| Automàtica | No | Es mostra la revisió comprovada. | Es manté fora. |
| Manual | Sí | Se suspèn la baixada fins a l’aprovació. | Queda ocult fins a l’aprovació. |
| Manual | No | Se suspèn la baixada fins a l’aprovació. | Es manté fora. |

L’aprovació queda vinculada al contingut revisat. Si torna a canviar, actualitza la llista i revisa la nova versió. Substituir l’arrel seleccionada obliga a fer una selecció nova. La retirada d’un enllaç conserva els originals.

**La manera de desar un canvi al NAS importa.** Quan es conserva el camí, el propietari i la data de creació, SynoTransfer tracta el canvi com una revisió. Si l’aplicació crea un fitxer nou en desar, s’aplica la política d’incorporacions. Ho hem comprovat amb [dues variants de pujada al NAS](testing.md#mesures-del-laboratori).

Aquestes dades de File Station no garanteixen una identitat permanent. Es pot conservar la data de creació en substituir un document i la precisió que rebem és de segons. Si la versió no coincideix amb els resums aprovats, la baixada s’interromp. Actualitza l’enllaç i inicia una baixada nova. En carpetes sensibles, escull actualització manual i exclou les incorporacions noves.

## Protecció, correu i marca

L’administrador defineix per separat els valors de cada modalitat. Una única alternativa permesa fa obligatòria aquella protecció. L’accés pot ser directe, amb contrasenya de deu caràcters com a mínim o amb un codi d’un sol ús enviat a una adreça autoritzada. El codi dura deu minuts i admet cinc intents. Si envies una contrasenya, utilitza un altre canal.

En descarregar, el primer accés al contingut consumeix un ús per sessió del navegador, inclosa la previsualització. Els fragments i les baixades posteriors de la mateixa sessió comparteixen aquest ús durant un dia. Obrir la pàgina o consultar les capçaleres no en consumeix cap. En una sol·licitud, l’ús es consumeix en reservar un lot i es manté si el remitent el cancel·la. La caducitat parteix de la creació.

A l’administració pots editar la marca general i les regles de caducitat. Cada enllaç en conserva una còpia i admet canvis propis de nom, logotip, imatge, color, tipografia, disposició i textos. Revisa la pàgina a les vistes d’escriptori i mòbil i comprova el correu. Les imatges admeses són JPEG i PNG de fins a 4 MiB i sis megapíxels. Les imatges que identifiquen la marca apareixen abans de la verificació del destinatari. Evita incloure-hi informació privada.

Activa les notificacions al compte i a l’enllaç si vols rebre avisos. Els rebuts automàtics de correu requereixen una adreça verificada amb un codi. A la bústia de proves pots previsualitzar els missatges dels teus enllaços. El registre general indica l’estat de cada enviament. Els avisos de lliuraments pendents remeten els administradors a la llista filtrada segons els permisos de la carpeta.
