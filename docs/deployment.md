# Desplegament, manteniment i recuperació

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

**Primera opció**. Un projecte Docker Compose a Container Manager, amb entrada privada per VPN i un únic punt d’entrada públic per HTTPS. És una proposta per validar en una xarxa aïllada. No s’han creat registres DNS, serveis, usuaris ni regles de xarxa.

El NAS és preferible si permet aïllar els processos, disposa d’espai xifrat i té marge per sostenir Drive i File Station durant les transferències. El segon tram d’una recepció es queda al mateix equip i els originals no han de creuar un túnel cap a un servidor intermedi. Es comparteixen nucli, discos i domini de fallada. El [dimensionament](performance.md) i P21 decideixen si és acceptable.

## Comprovacions prèvies de la plataforma

1. Confirmar model, CPU i arquitectura real de l’espai d’usuari, RAM i memòria ampliable, DSM, File Station, Drive Server, SSO Server, versió de Container Manager, Docker Engine i funcions de Compose. La [documentació de Project](https://kb.synology.com/en-global/DSM/help/ContainerManager/docker_project) admet un fitxer Compose. No en deduir que implementi totes les opcions de l’edició actual de Docker.
2. Verificar suport natiu de `linux/amd64` i `linux/arm64` per **cada** imatge i dependència nativa, inclosos Prisma, biblioteques de contrasenyes i l’antivirus opcional. Provar cada variant en CPU real. No utilitzar emulació per a la transferència. Un NAS ARM de 32 bits no queda cobert per una imatge ARM64.
3. Identificar IP, conflictes amb ports 80/443, DNS públic i privat, IPv4, IPv6, CGNAT, ample de banda simètric o asimètric i possibilitat de dirigir el 443 només a l’entrada escollida. Sense una ruta entrant segura, usar passarel·la separada o mantenir la prova privada.
4. Verificar grups de discos, sistema de fitxers, quotes, espai lliure després de versions i instantànies, xifratge, accés a claus després d’un reinici, SAI, còpia remota i restauració. Confirmar que no s’han muntat carpetes de treball corporatives en cap contenidor.

## Mapa de Compose

Cada fila de xarxa descriu un flux permès. Denegar la resta. Separar ponts segons quines parelles necessiten parlar. [Una xarxa interna de Compose](https://docs.docker.com/compose/how-tos/networking/) no és un tallafoc direccional i un contenidor connectat a dues xarxes pot disposar d’una altra sortida. Aplicar identitat i política també als serveis i al perímetre exterior.

| Iniciador | Destí i permís | Accés persistent |
|---|---|---|
| Internet | Només TLS al frontal públic, port extern 443. Cap servidor virtual per defecte ha de conduir a DSM. | Cap. |
| Personal per LAN restringida o VPN | Només entrada privada per HTTPS i proveïdor d’identitat necessari per a l’accés. | Cap volum compartit amb el frontal. |
| Proxy públic | Motor, contracte públic. | Estàtics de la imatge i clau TLS pròpia de lectura. Sense muntatge del temporal. |
| Proxy privat | Next.js i ruta del motor per a dades. Si s’aprova l’entrada personal, també una sola ruta al connector per a aquesta operació. | Certificat propi. Retirar la galeta del panell i les capçaleres internes abans de passar al motor o al connector. Filtrar també les galetes que aquests poden establir. |
| Panell privat | Interfície privada del control, inclosos inici i retorn d’OIDC. | Identitat de servei. Sense credencials de la base ni de comptes tècnics del NAS. |
| Motor | Control limitat i lector. Rep ordres internes autenticades del treballador. | Volum exclusiu de parcials, objectes segellats, rebuts en preparació i derivats. |
| Control | PostgreSQL, emissor OIDC fix, lector per explorar i receptor per ordenar lliuraments. | Secret OIDC i de sessió, rol d’identitat, rol de domini amb accés acotat a cues i claus dels camps necessaris. |
| Treballador | Cua, ordres de domini al control, motor intern i passarel·la de correu definida. | Rol de cua i accés mínim a ordres i notificacions, sense permisos generals d’identitat. |
| Transformació de marca | Procés aïllat sense accés a la xarxa. Rep una imatge limitada i retorna les variants per un canal local. | Espai efímer limitat, sense secrets, directoris del NAS o rol de PostgreSQL. |
| Lector i receptor | Control per revalidar i API interna de Synology per HTTPS. Comptes i ponts diferenciats. | El lector no té volums de contingut. El receptor només llegeix la subcarpeta de fitxers segellats d’entrada. |
| PostgreSQL | Cap port publicat. Accés intern de control, cua, còpia i migració amb rols diferents. | Directori de dades i WAL de servei, fora de les carpetes públiques i del repositori. |

Els serveis amb sortida necessiten només les resolucions DNS i els destins autoritzats. La sincronització de temps es gestiona a l’amfitrió. La xarxa de mètriques és privada. Si el DSM instal·lat no permet restringir amb garanties l’accés del motor a l’amfitrió i la LAN, no improvisar regles sobre fitxers interns de DSM. Separar l’entrada i les xarxes en una màquina amb polítiques verificables o desactivar l’exposició.

### Contenidors i volums

- UID i GID propis, sense root, sense mode privilegiat, sense xarxa de l’amfitrió, dispositius, sòcol Docker ni capacitats Linux innecessàries. Sistema arrel de només lectura quan sigui possible, directoris d’escriptura explícits, `tmpfs` petit amb límit per a ús transitori i límits efectius de processos, memòria, CPU i descriptors. [Referència de serveis](https://docs.docker.com/reference/compose-file/services/) i [filtratge de ports](https://docs.docker.com/engine/network/packet-filtering-firewalls/).
- Configurar el proxy en port intern no privilegiat. Publicar només el port i IP d’entrada necessaris. Comprovar des de fora de cada xarxa la ruta efectiva, en IPv4 i IPv6. No donar per fet que el tallafoc visual de DSM filtri una publicació Docker. Evitar reenviaments automàtics del router.
- Dins l’espai propi, disposar parcials i segellats al mateix sistema de fitxers per permetre el canvi de nom. Premuntar la subcarpeta de recepció en lectura al connector només si el motor i Compose ho admeten de manera inequívoca. Comprovar visibilitat, permisos i absència d’altres carpetes amb P21. Alternativa amb lectura interna autoritzada del fitxer segellat pel motor i sense muntatge compartit, amb una còpia de xarxa local addicional.
- [Secrets de Compose](https://docs.docker.com/compose/how-tos/use-secrets/) o gestor dedicat, un per servei. No incloure valors en imatges, arguments de construcció, variables públiques de Next, repositori, còpies de configuració o registres. Verificar propietari i permisos reals dels fitxers font i muntats.
- [Arrencada ordenada](https://docs.docker.com/compose/how-tos/startup-order/). Volum i claus, PostgreSQL, migració única, control, connectors, motor, treballador i entrades. La sonda de vida verifica el procés. La de disponibilitat comprova esquema, muntatge, estat de recuperació i dependències de cada funció. Una caiguda de DSM suspèn funcions NAS sense reiniciar el motor de temporals en bucle.

### Configuració de cada instal·lació

La imatge distribuïda porta la marca neutra i plantilles revisades. El desplegament injecta els dominis i límits locals. El panell gestiona la [marca general i la de cada element](branding.md) sense construir una imatge diferent. El pilot inclou les variants aprovades a la còpia xifrada de PostgreSQL. En restaurar, reconciliar les retirades posteriors a la còpia abans de servir recursos i provar M04 i M05. Cap logotip de client ni configuració real entra al repositori.

## Domini, proxy i certificats

En els exemples s’utilitza el domini reservat [`example.org`](https://www.iana.org/help/example-domains). Substituir-lo pel domini propi. Al pilot, el nom equivalent a `transfer.example.org` serveix la pàgina pública i les dades. `admin.transfer.example.org` només en DNS privat i xarxa autoritzada. Dos certificats amb renovació comprovada, preferentment per repte DNS limitat als noms necessaris si el port 80 no es pot obrir. No lliurar una clau general de DNS al frontal. Aïllar l’amfitrió per defecte, validar el nom de servidor i `Host`, reconstruir capçaleres d’origen i no confiar en `X-Forwarded-For` del client.

El [proxy invers de Synology](https://kb.synology.com/en-my/DSM/help/DSM/AdminCenter/system_login_portal_advanced) ofereix regles, capçaleres i temps d’espera. Provar-lo si ja ocupa el 443 i garanteix que cap nom públic alternatiu, IP directa ni nom de servidor desconegut acabi al portal DSM. Examinar PATCH, HEAD, rangs, cos màxim, acumulació en disc, cancel·lació i SSE. Si no es poden provar aquests controls, fer arribar el port extern al Nginx dedicat amb una IP o traducció de port controlada. Si això és impossible, separar l’entrada. No editar la configuració generada per DSM. [Rellotges i búfers del proxy](streaming.md).

### Cloudflare

Per al pilot proposo **Cloudflare només com a DNS**. Les [condicions específiques del servei](https://www.cloudflare.com/service-specific-terms-application-services/), amb data del 14 de desembre de 2026, exigeixen serveis de pagament específics per distribuir vídeos i altres fitxers grans a través de la CDN als plans Free, Pro i Business. Cloudflare es reserva la possibilitat de limitar-ne l’accés. La [guia operativa](https://developers.cloudflare.com/fundamentals/reference/policies-compliances/delivering-videos-with-cloudflare/) descriu les mesures que pot prendre. Aquest punt afecta especialment les baixades, que són una funció central de SynoTransfer.

Ni dividir les pujades ni desactivar la memòria cau acredita que la distribució quedi coberta pel contracte. Si es vol enviar el contingut per aquesta xarxa, confirmar que el servei contractat admet el tipus de dades i el volum previstos. Amb Enterprise cal revisar les condicions aplicables. Es pot protegir només la interfície i mantenir els binaris en un domini directe si es compleixen els controls indicats més avall.

Els valors següents corresponen al proxy HTTP estàndard. Confirmar producte, pla i configuració efectiva de zona abans de cada prova. Un canvi de servei, com Workers o Tunnel, pot afegir altres límits.

| Límit | Referència | Efecte sobre SynoTransfer |
|---|---|---|
| Cos de pujada per petició | [Error 413](https://developers.cloudflare.com/support/troubleshooting/http-status-codes/4xx-client-error/error-413/). Free i Pro 100 MB, Business 200 MB, Enterprise fins a 5 GB d’autoservei. La zona pot tenir un límit inferior. | Un multipart de 500 GB no hi passa en aquestes condicions. Un PATCH de 64 MiB són 67.108.864 bytes, per sota de 100 MB si no s’ha reduït el límit. La suma de fragments no és la mida d’una sola petició. |
| Espera entre proxy i origen | [Límits de connexió](https://developers.cloudflare.com/fundamentals/reference/connection-limits/) i [error 524](https://developers.cloudflare.com/support/troubleshooting/http-status-codes/cloudflare-5xx-errors/error-524/). Lectura 125 s i escriptura 30 s. La taula distingeix espera inactiva de 900 s. | No equivalen a una durada màxima universal de baixada o a un límit del temps client → Cloudflare. Provar origen lent o bloquejat, temps fins al primer byte, buidatge i confirmació de PATCH. Retornar ID per a preparacions llargues. |
| Capacitat de memòria cau per objecte | [Comportament de la memòria cau](https://developers.cloudflare.com/cache/concepts/default-cache-behavior/). 512 MB per a Free, Pro i Business. Enterprise 5 GB per defecte. | No és el límit màxim d’una descàrrega en flux. Desactivar la memòria cau de contingut, pàgines amb estat, permisos, rangs i errors privats. Verificar que no es pugui reutilitzar una resposta després de revocar. |

| Opció | Benefici | Cost i control |
|---|---|---|
| [Només DNS](https://developers.cloudflare.com/dns/proxy-status/) per al públic, preferència inicial | Origen únic, TLS directe, menys intermediaris i galetes més simples. | IP visible i cap filtre HTTP de Cloudflare. Requereix tallafoc, límits al proxy, resposta a abusos i protecció de l’operador si es satura la línia. |
| Proxy per a tot, només amb cobertura contractual | Filtratge i protecció abans de l’origen. | Cloudflare acaba TLS i tracta les dades. [Full strict](https://developers.cloudflare.com/ssl/origin-configuration/ssl-modes/full-strict/), origen restringit, cap filtre que modifiqui el protocol, límits i privacitat validats amb B03–B12. Dividir pujades no soluciona totes les esperes. |
| Interfície amb proxy i `data.transfer.example.org` directe | Permet filtrar visites i formularis sense interposar el proxy als bytes. | El domini de dades revela la IP de l’origen si tots dos noms l’utilitzen. Separar IP o protecció per servei. No permetre esquivar la interfície via IP. CORS amb origen exacte, galetes exclusives i bescanvi curt per al domini de dades, sense compartir galeta general. |

Si es fa servir el proxy, restringir l’entrada de l’origen a [fonts de Cloudflare verificades](https://developers.cloudflare.com/fundamentals/concepts/cloudflare-ip-addresses/) i autenticar-ne el tram d’origen. Protegir qualsevol entrada directa amb les mateixes regles de negoci. Verificar el comportament real de revocació quan el proxy ja té bytes en memòria.

### Entrada del personal

Preferir VPN existent o [Tailscale amb permisos explícits](https://tailscale.com/docs/features/access-control/grants) cap al panell i l’emissor, sense accés general a la LAN. A [Synology amb DSM 7](https://tailscale.com/kb/1131/synology) l’accés sortint d’altres aplicacions per Tailscale no està habilitat per defecte. No pressuposar que un contenidor arribi a la xarxa privada. Assajar també accés des d’un dispositiu retirat.

[Cloudflare Access](https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/self-hosted-public-app/) és una alternativa si es vol evitar el client VPN. Tancar l’origen directe i [validar la prova d’accés](https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/authorization-cookie/validating-json/) amb l’emissor i l’audiència correctes. Manté la necessitat de MFA i permisos d’aplicació. Cal resoldre l’accés privat del navegador a l’IdP de Synology. Si el proxy també rep les pujades del panell, s’hi apliquen els límits anteriors.

## Alternativa amb Coolify

[Coolify admet projectes Compose](https://coolify.io/docs/services/configuration/docker-compose) i pot preparar xarxes, etiquetes i proxy. Revisar la definició final, [ports i tallafoc](https://coolify.io/docs/core/infrastructure/servers/firewall). Mantenir el tauler de Coolify i les seves claus d’administració en una xarxa privada. No lliurar-li privilegis d’administració sobre DSM.

| Distribució | Trajecte i avantatge | Inconvenient determinant |
|---|---|---|
| Tot al NAS | Els temporals, l’API i el segon tram són locals. Menys sistemes, menys trànsit. | Pressió de CPU i disc sobre l’eina corporativa i conseqüències d’una intrusió a l’amfitrió. |
| Frontal i control en servidor privat, motor i connectors al NAS | Es pot separar l’exposició pública i el processament d’interfície. Accedir al motor per un únic túnel restringit, sense publicar-lo. | Travessen el túnel els bytes públics i les revalidacions. Cal controlar la latència, els terminis de seguretat i la confiança del proxy. |
| Motor i temporals també a Coolify | Descàrregues de temporals des del servidor extern, recursos independents del NAS. Connectors pròxims al NAS i transport intern autenticat per llegir els segellats remots. | Còpia temporal fora de la seu, costos, jurisdicció, espai i nou contracte de recepció. Cada original i lliurament a DSM continua depenent de la connexió de la seu. |

Comparar un túnel directe amb una [connexió retransmesa](https://tailscale.com/docs/reference/connection-types) mesurant RTT, cabal en ambdós sentits, pèrdues i tall de túnel durant una còpia. Una màquina de Coolify a la mateixa LAN evita el tram WAN intermedi, però continua requerint separació i còpies. Escollir-la si el NAS no pot protegir les xarxes o si B03 i B06 mostren que l’entrada i TLS impedeixen el funcionament habitual.

## Publicació i manteniment de versions

1. Configurar GitHub Actions amb permisos mínims, accions de tercers fixades per SHA complet, dependències bloquejades i cap secret de desplegament en contribucions externes. Executar comprovacions de tipus i proves unitàries, d’integració i de seguretat. [Guia de seguretat d’Actions](https://docs.github.com/en/actions/reference/security/secure-use).
2. Generar variants natives amb [Buildx i Actions](https://docs.docker.com/build/ci/github-actions/multi-platform/), executar proves en cada arquitectura i publicar un índex únic al [GitHub Container Registry](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry). Crear inventari de components i [proves de procedència](https://docs.docker.com/build/metadata/attestations/), escanejar i verificar signatura abans del desplegament. Desplegar per digest immutable, sense etiquetes flotants.
3. Validar l’esquema Compose resultant, límits efectius, absència de ports nous, sondes, renovació de certificats i contractes de DSM. Per a [DNS-01](https://letsencrypt.org/docs/challenge-types/), restringir l’abast de la credencial i provar l’emissió abans de dependre’n.
4. Un procés de gestió privat obté l’artefacte aprovat amb credencial de lectura. Cap port d’administració obert per al desplegament ni executor de GitHub Actions que processi codi de tercers amb control general del NAS. Automatitzar validacions i preparació. Exigir revisió explícita per a canvis de dades, accés o xarxa de producció.
5. Comprovar còpia restaurable, espai, bloquejos i compatibilitat de la versió anterior. Afegir primer taules i camps compatibles. Executar [`prisma migrate deploy`](https://www.prisma.io/docs/orm/prisma-migrate/workflows/development-and-production) una vegada amb rol de migració. Versionar també l’esquema de pg-boss, registre de fragments, manifest i missatges. Migrar dades per lots. Retirar camps antics només quan no quedin consumidors ni necessitats de reversió.
6. Aturar admissions afectades, avisar, deixar acabar PATCH i confirmar l’estat durable. Deixar acabar les feines i lectures en curs, especialment les que no es poden reprendre. Si no hi ha finestra segura, ajornar-la o programar una interrupció comunicada. No activar dos motors escriptors sobre el mateix volum. Comprovar salut, permisos, HEAD de parcials, rangs i una recepció sintètica abans de reobrir.
7. Davant errors, tornar a tancar admissions i recuperar la definició i els digests anteriors compatibles. No executar un esquema antic sobre dades incompatibles. Preferir una correcció progressiva. Davant una [migració interrompuda](https://www.prisma.io/docs/orm/prisma-migrate/workflows/patching-and-hotfixing), comprovar què s’ha aplicat abans de marcar-ne la resolució. Restaurar una còpia només amb bústies i cues aturades i reconciliació dels efectes posteriors.

### Còpies i objectius de recuperació

Valors de proposta subjectes al risc acceptat, a la mida del NAS i a un simulacre. RPO és la pèrdua temporal màxima de dades que s’acceptaria. RTO és el temps per recuperar el servei especificat. Una interrupció amb disc sa i la pèrdua de l’amfitrió s’han de provar per separat.

| Àmbit | Estratègia | Objectiu inicial |
|---|---|---|
| Control i auditoria | Còpia base coherent de PostgreSQL, arxiu continu de WAL fora de l’amfitrió i registre separat de baixes. Comprovar retard i retenció de tota la cadena. | Pèrdua de l’amfitrió, RPO de 15 min i RTO de 4 h per al control en mode restringit, si hi ha equip alternatiu. Cap permís dubtós es reactiva. |
| Reinici amb disc sa | Dades i registres locals sincronitzats, cues persistents, comprovació d’identitat del volum i recuperació incremental. | RPO de zero fragments ja confirmats. Provar disponibilitat restringida en 15 min, amb verificacions llargues encara pendents i visibles. |
| Temporals de sortida i parcials del client | Al pilot, sense rèplica completa per defecte. Conservar manifests i política de pèrdua comunicada. | En pèrdua física es pot perdre el lot sencer. Si no s’accepta, cal replicació prèvia i mesurar cost i temps abans de prometre durabilitat. |
| Recepcions | Conservar el temporal fins al rebut del NAS. Verificar que la política corporativa protegeix la carpeta i saber quan entra a la còpia. | Abans del rebut, el remitent conserva l’original. Si s’exigeix supervivència immediata a la pèrdua del NAS, condicionar el rebut a una segona còpia independent confirmada. |
| Originals i recepcions definitives | Còpia corporativa separada, xifrada, amb una versió aïllada i restauració provada. | RPO i RTO a acordar amb el responsable del NAS. No inferir-los d’una instantània local o del RAID. |
| Configuració i claus | Definicions versionades sense secrets, versions de claus i recuperació fora del NAS amb accés separat. | Poder restaurar una versió anterior a la rotació sense recuperar sessions revocades. |

[PostgreSQL descriu la restauració a un instant](https://www.postgresql.org/docs/current/continuous-archiving.html) i [`pg_verifybackup`](https://www.postgresql.org/docs/current/app-pgverifybackup.html). Comprovar la còpia i executar una restauració real són proves diferents. No copiar en calent un directori de PostgreSQL com si fos un conjunt de documents. A 100 MB/s sostinguts, restaurar 1 TB de contingut ocupa almenys 2 h 46 min 40 s, abans de comprovacions i reconstrucció de serveis.

### Simulacre de restauració

1. En un entorn aïllat, sense sortida de correu o ordres reals, reconstruir xarxes, imatges, volums i claus. Verificar l’origen dels artefactes i de la còpia. Mantenir tancades les entrades i el consum de feines.
2. Restaurar la base i reproduir WAL fins al punt escollit. Aplicar revocacions i supressions posteriors des d’un registre independent. Invalidar sessions i permisos en curs, canviar la generació global i bloquejar tot enllaç del qual no es pugui establir la vigència. Verificar també caducitats avançades i usos únics ja consumits.
3. Confrontar objectes locals, registre de fragments, cues, intencions i rebuts amb el NAS de proves. No repetir un enviament ni una notificació amb resultat desconegut. Revalidar identitat i ACL de cada arrel. Un objecte restaurat amb el mateix nom pot ser un altre.
4. Provar denegació a un usuari de baixa, un enllaç revocat i una aportació antiga. Reprendre un parcial, verificar un rebut i validar una baixada amb SHA-256. Reobrir primer control intern i després les modalitats aprovades. Mesurar RPO i RTO reals, pèrdues i feina manual.
5. Repetir abans de la primera obertura, després de canvis de claus o d’emmagatzematge importants i inicialment cada trimestre. Revisar cada setmana alertes de dependències i capacitat i, cada mes, paginació, versions i permisos tècnics. Aplicar correccions urgents segons el risc, sense esperar el cicle mensual.
