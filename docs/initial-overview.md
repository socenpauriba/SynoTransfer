# Resum de l’estudi inicial de SynoTransfer

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

SynoTransfer és un projecte independent per enviar i demanar fitxers des d’una plataforma autogestionada que es connecta a un NAS Synology. Cada instal·lació podrà definir una **marca general** i personalitzar **cada enviament o sol·licitud** sense modificar el codi.

**Estat del 20 de desembre de 2026.** El projecte és en fase de disseny i proves de l’API. El repositori conté l’estudi de viabilitat, els contractes proposats i eines de laboratori en Python. Encara no hi ha cap versió instal·lable de la plataforma, cap prova de càrrega completada ni cap garantia de rendiment.

## Per començar

- Per provar les eines sense NAS, executa `python3 -B -m unittest discover -s tests -v` des de l’arrel del repositori. Només cal Python 3.10 o posterior.
- Per consultar les versions de File Station des de la xarxa local, segueix la [guia de laboratori](local-api-lab.md). Les proves d’escriptura estan separades i requereixen un compte temporal i autorització.
- Per veure què podrà canviar una organització i què es podrà personalitzar en un sol lliurament, consulta els [exemples de marca i les sis proves d’acceptació](branding.md).

## Resultats de la primera prova local

En un NAS amb un compte de laboratori sense administració, File Station ha permès consultar metadades, crear una carpeta i transferir mostres de 4 KiB. Quan la primera pujada ja havia acabat, totes dues versions assajades han rebutjat el nom repetit sense canviar els bytes inicials. En una altra sessió, el client ha reconstruït les mostres per intervals i n’ha verificat el resum.

**Cada aportació del pilot tindrà una subcarpeta pròpia.** En una prova simultània sobre el mateix camí, el NAS va indicar dos èxits i només va quedar un fitxer. Amb subcarpetes separades, es van recuperar tots dos continguts després de tancar sessió. [Decisió de recepció](technical-decisions.md).

Queden pendents la represa de pujades, l’exclusió entre comptes, el rendiment amb fitxers grans i els drets sobre carpetes de projecte. Els [criteris de prova](proof-of-concepts.md) indiquen què falta acreditar.

## Codi obert

SynoTransfer es prepara des del primer canvi per a un repositori Git públic. Queden pendents l’elecció de la llicència de codi obert i la publicació del repositori. El domini `example.org`, els subdominis i les rutes de les mostres són ficticis. Els secrets, les marques dels clients i els informes de cada instal·lació es mantenen fora de Git.

La [guia de contribució](../CONTRIBUTING.md) explica com preparar canvis reproduïbles. Per comunicar una vulnerabilitat, segueix la [guia de seguretat del projecte](../SECURITY.md). SynoTransfer no és un producte oficial de Synology.

## Decisió de viabilitat

| Funció | Proposta |
|---|---|
| Marca general i per element | Requisit del primer pilot. Personalitzar la pàgina i els correus, revisar el resultat i conservar la revisió publicada. |
| Enviar temporals | Primera candidata al pilot. Cal validar la represa després d’un tall, la integritat i la retirada després de l’última referència. |
| Rebre en una bústia genèrica | Viable si es pot limitar el compte a una carpeta corporativa aprovada, confirmar la recepció i aïllar els remitents. |
| Demanar fitxers per a una carpeta de projecte | Prioritat de la integració. Exigir drets vigents, destinació fixada i creació sense sobreescriptura. Si no es compleix, deixar la funció desactivada. |
| Compartir originals sense copiar-los | Ajornar fins a provar la identitat i versió del fitxer, la lectura autoritzada fora de sessió i la revocació. |

L’[estudi de viabilitat](research.md) recull les proves disponibles i els riscos que condicionen cada modalitat. El [pla de desenvolupament](development-plan.md) concreta quin seria el primer producte utilitzable, o MVP.

## Arquitectura recomanada

El personal treballaria des d’un panell privat en Next.js amb autenticació multifactor. La web pública només permetria consultar l’enviament autoritzat o aportar fitxers. El control intern decidiria cada operació. Els connectors accedirien als documents permanents exclusivament a través de les API de Synology.

Les pujades anirien del navegador al motor Go amb tusd. Uppy gestionaria la cua. Cada fitxer rebut es conservaria temporalment fins a verificar-ne el lliurament a Synology. Així es pot repetir el tram intern sense tornar a enviar per internet un fitxer íntegre. PostgreSQL i pg-boss conservarien l’estat i les feines pendents.

La primera opció és Docker Compose al mateix NAS, condicionada als recursos disponibles i a l’aïllament. Proposo una entrada HTTPS directa, amb Cloudflare només per al DNS si s’utilitza. L’[estudi de desplegament](deployment.md) compara aquesta opció amb Coolify i explica els límits tècnics i contractuals de la CDN.

## Validacions pendents

1. Confirmar l’equip, les versions, els comptes de prova, les arrels autoritzades, la xarxa i les còpies. L’[API de peticions de Drive 4](synology-api.md) és posterior a l’esquema públic consultat. Cal contrastar-la amb el contracte oficial restringit.
2. Provar identitat, MFA, baixa del creador i autorització sense sessió personal. Contrastar la carpeta específica amb una bústia institucional. Una prova positiva en una no acredita l’altra.
3. Reproduir pujades interrompudes, reinicis i conflictes. Mesurar 100 GB, 500 GB, 200 × 5 GB i 10.000 fitxers petits sense perjudicar Drive i File Station. El [portal de peticions de Drive](https://kb.synology.com/index.php/es-es/DSM/help/SynologyDrive/drive_file_management) limita cada fitxer o carpeta a 250 GB. Per a 500 GB cal validar una via per API.

Abans d’admetre un fitxer de **500 GB**, el disseny proposat ha de preveure [almenys 1 TB de punta](performance.md) si el temporal i la recepció comparteixen discos. També cal decidir la [política d’antivirus](security.md). Si és obligatori analitzar tot el fitxer, ClamAV 1.5.1 no cobreix aquesta mida.

La validació de laboratori requeriria **14–24 jornades de persona**, incloses en les **101–175 de l’MVP**. Les deu fases sumen 125–219 jornades si es confirmen les hipòtesis. Els intervals expressen dedicació, no temps de calendari. Un pilot restringit a temporals o a bústia fixa tindria menys funcionalitat que l’MVP.

## Guia de lectura

| Per decidir o preparar | Documents |
|---|---|
| Viabilitat i reutilització | [Estudi i supòsits](research.md), [API de Synology](synology-api.md), [Codi obert, llicències i alternatives al fork](open-source-analysis.md) |
| Producte i sistema | [Fluxos de personal i clients](product-flows.md), [Arquitectura i estructura del repositori](architecture.md), [Model de dades](data-model.md) |
| Identitat i accés | [Autenticació](authentication.md), [Permisos i enllaços](permissions.md), [Sessions, renovació i revocació](session-management.md) |
| Moviment dels fitxers | [Motor i integritat](transfer-engine.md), [Fluxos, rangs i ZIP64](streaming.md), [Cues i concurrència](queues-and-concurrency.md), [Represa i reconciliació](recovery-and-resumability.md) |
| Capacitat | [Rendiment i maquinari](performance.md), [Metodologia i 12 proves de càrrega](benchmarking.md) |
| Protecció i operacions | [Amenaces i controls](security.md), [Xifratge i claus](encryption.md), [Desplegament i restauració](deployment.md), [Monitoratge i alertes](observability.md) |
| Proves i desenvolupament | [25 proves de concepte](proof-of-concepts.md), [Fases i esforç](development-plan.md), [Treball prioritzat i evolució](backlog.md), [16 decisions d’arquitectura](technical-decisions.md) |

Cada document enllaça les fonts al costat de les afirmacions corresponents. Els diagrames són Mermaid. Les durades, quotes i configuracions del pilot són valors proposats per als assaigs.
