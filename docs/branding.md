# Marca general i personalització per enviament o sol·licitud

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

Cada instal·lació de SynoTransfer té una marca general. Qui prepara un enviament o una sol·licitud pot canviar-ne l’aspecte sense tocar la resta de la plataforma. **Tots dos nivells formen part de la primera versió**, també si el pilot comença només amb enviaments temporals o una bústia fixa.

Per exemple, un estudi fa servir un logotip blau i fons clar. En enviar un catàleg per a una exposició, hi posa la imatge de la mostra i canvia el color dels botons. Per demanar els originals a la impremta, manté el logotip general i afegeix instruccions en castellà. Un tercer enviament conserva la configuració de l’estudi. Cap de les tres accions requereix editar codi o tornar a desplegar el servei.

## Permisos i abast

| Àmbit | Qui el pot canviar | On s’aplica |
|---|---|---|
| Marca de la plataforma | Administració amb permís de marca. | Entrada pròpia, panell, pàgina pública neutra, enviaments, sol·licituds, rebuts i correus. La pàgina d’identificació del proveïdor extern queda fora del control de SynoTransfer. |
| Enviament | Titular o editor delegat d’aquell enviament amb permís de personalització. | Pàgina de baixada, avisos i confirmacions de l’enviament. Inclou originals compartits quan s’habiliti aquesta modalitat. |
| Sol·licitud de fitxers | Titular o editor delegat de la sol·licitud amb el mateix permís. | Formulari, instruccions, progrés, confirmació de recepció i correus d’aquella sol·licitud, tant per a bústia fixa com per a carpeta específica. |

Una persona externa pot canviar l’idioma de lectura. No pot alterar la marca ni substituir el destinatari, la carpeta o el remitent. El permís de gestionar la marca general no dona accés a les transferències dels altres.

## Camps de la primera versió

| Camp | Configuració general | Canvi per a una sola operació |
|---|---|---|
| Identitat | Nom visible del servei, logotip, text alternatiu i icona del navegador. | Nom de presentació, logotip i alternativa textual. La icona del lloc i la identitat verificada de l’operador es mantenen. |
| Aspecte | Colors de text, fons i botons, imatge de fons, font local i disposició entre opcions aprovades. | Canviar només el color, la imatge, la font o la disposició que convingui. Es pot ocultar el fons heretat. |
| Textos | Benvinguda, ajuda, instruccions, peu i missatge de confirmació en català, castellà i anglès. | Personalitzar títol, introducció, instruccions i agraïment per idioma. Els avisos obligatoris i els estats reals de la transferència els genera el sistema. |
| Correu | Plantilles aprovades, encapçalament, signatura, colors i idioma predeterminat. | Triar una plantilla aprovada, logotip, introducció i signatura dins dels camps permesos. El sistema manté l’adreça emissora verificada, l’enllaç i les dades d’expiració. |

L’administració pot bloquejar camps concrets. El servidor aplica els bloquejos i els permisos abans d’acceptar un canvi, també si arriba directament per API. Cap plantilla pot alterar el domini, la contrasenya, el límit d’usos, la destinació, els terminis ni les accions disponibles.

## Edició i publicació

1. A **Configuració → Marca**, l’administrador revisa com queden el panell, la pàgina pública i el correu. Si no configura res, s’utilitza la identitat neutra de SynoTransfer.
2. En crear un enviament o una sol·licitud, **Personalitza la marca** mostra els valors heretats. Cada camp permet heretar o substituir. **Amaga** només es pot aplicar a elements opcionals. **Utilitza la marca general** esborra els canvis locals de l’esborrany.
3. **Vista prèvia** mostra mòbil, escriptori i correu amb dades fictícies, abans i després del control d’accés. No crea cap enllaç ni envia correus. Si ha canviat la versió general des de l’última vista prèvia, cal revisar el resultat abans de publicar.
4. En publicar, el sistema desa la combinació de valors com una revisió immutable vinculada a l’enviament o la sol·licitud. Els enllaços d’un mateix enviament la comparteixen. Dos enviaments independents sobre els mateixos fitxers poden tenir marques diferents. Les aportacions d’una sol·licitud hereten la seva revisió.
5. Canviar la marca general afecta el panell, els nous elements i els esborranys que hereten camps. Els enllaços publicats mantenen la seva revisió. Per actualitzar-ne un, el titular revisa els canvis i publica una revisió nova per a aquell element. L’historial registra qui ho fa i quan. No s’allarga cap termini ni es restableix cap ús.

Per a cada idioma es combinen el catàleg base, la revisió general i els canvis locals permesos, en aquest ordre. Si falta un text local, s’utilitza el text general en el mateix idioma i després el del producte. Si no hi ha traducció del producte, el valor de reserva és el català. La tria de l’usuari preval sobre la llengua suggerida per l’enllaç.

## Visibilitat i confidencialitat

Abans de validar un enllaç i superar els reptes que requereix, la pàgina només mostra la identitat general pública. Un enllaç invàlid, revocat o caducat no ha de revelar el client ni el projecte al títol, a les metadades socials, a l’HTML o al nom de cap imatge. Els correus previs a un repte també han de ser neutres si la política protegeix la identitat del projecte.

Un cop autoritzada la visita, el motor demana al control la revisió permesa per a aquella sessió. Les respostes personalitzades duen `Cache-Control: private, no-store`. Els recursos d’una altra sol·licitud no són accessibles per identificador. En revocar, es deneguen les consultes noves. Un correu ja enviat o una imatge ja descarregada no es poden recuperar.

Els avisos pendents conserven la revisió triada en generar-los. Abans d’enviar-los, cal comprovar vigència, destinatari i recursos retirats. Una retirada urgent de marca té prioritat sobre una revisió publicada. Si falta un recurs o se n’ha prohibit l’ús, es mostra el disseny neutre amb els avisos obligatoris.

## Recursos i accessibilitat

- El pilot admet PNG i JPEG. Es proposa limitar cada entrada a 2 MiB i 4 megapíxels, comptant les dimensions abans de reservar memòria. En un procés aïllat, validar el contingut, descodificar, eliminar metadades i generar variants limitades per a web i correu. Rebutjar contingut actiu, formats animats i fitxers que excedeixin els límits. [Recomanacions d’OWASP](https://cheatsheetseries.owasp.org/cheatsheets/File_Upload_Cheat_Sheet.html).
- El [model de dades](data-model.md) només conserva les variants aprovades, amb una quota per instal·lació. Els logos i fons de clients no formen part del repositori ni del paquet distribuït. Les fonts s’escullen d’un catàleg local amb drets d’ús comprovats.
- Els missatges són text pla. Les plantilles admeten variables conegudes i [codificació segons el context](https://cheatsheetseries.owasp.org/cheatsheets/Cross_Site_Scripting_Prevention_Cheat_Sheet.html). No s’accepten HTML, JavaScript o CSS lliures, recursos externs ni píxels de seguiment. El correu té versió de text i es pot entendre sense imatges.
- Exigir [contrast mínim del text](https://www.w3.org/WAI/WCAG22/Understanding/contrast-minimum.html) de 4,5 a 1 per al text corrent i 3 a 1 per al text gran. Els [indicadors visuals essencials](https://www.w3.org/WAI/WCAG22/Understanding/non-text-contrast.html) requereixen 3 a 1. Situar els textos sobre una superfície de color conegut si hi ha fotografia. Marcar l’error al camp i proposar un color llegible abans de publicar.

## Proves d’acceptació

| Cas | Acció | Resultat exigible |
|---|---|---|
| M01 | Instal·lar sense marca i desar després una configuració general. | El panell, les pàgines i els correus nous fan servir els valors corresponents sense recompilar. |
| M02 | Crear dos enviaments amb el mateix contingut i canviar el logotip d’un. | Només canvien la pàgina i els correus del primer. La resta de camps s’hereten. |
| M03 | Editar per separat una bústia i una sol·licitud a una carpeta. Amagar el fons i restablir-lo en una. | Formulari, progrés, rebut i avisos són coherents. No canvien el destí ni l’altra sol·licitud. |
| M04 | Publicar, modificar la marca general, reintentar un correu i actualitzar només un element antic. | L’enllaç manté la revisió fins al canvi explícit. El reintent conserva la versió prevista si continua autoritzada. Un conflicte de revisions obliga a revisar. |
| M05 | Obrir dues sessions, provar un recurs aliè, ometre el repte, revocar i retirar un logotip. | No apareix la marca privada abans d’hora ni en una altra sessió. Els recursos retirats deixen de servir-se i no es pot editar cap element aliè. |
| M06 | Provar les tres llengües, lector de pantalla, teclat, mòbil, contrast insuficient, camps bloquejats i una imatge invàlida. | Hi ha alternativa textual i focus visible. Els valors prohibits es rebutgen al servidor. En cap vista s’executa contingut aportat per l’editor. |

Els perfils desats per reutilitzar una combinació en molts encàrrecs i les biblioteques de plantilles compartides s’amplien a [F7](development-plan.md). Els controls d’edició individual, la vista prèvia, l’herència i la publicació de revisions ja són necessaris al primer pilot.
