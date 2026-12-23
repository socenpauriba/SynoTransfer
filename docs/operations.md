# Administració i recuperació

## Supervisió

`/healthz` comprova la connexió amb PostgreSQL. Per validar l’accés al NAS, executa `scripts/compose run --rm app check` amb el perfil revisat. L’ordre obre una sessió tècnica i consulta les metadades de la bústia configurada al fitxer. La prova d’un lliurament comprova també el dret personal i l’escriptura.

Al tauler d’administració pots veure l’espai lliure, el marge de seguretat, les reserves de fitxers i la cua. L’historial registra els inicis, els bytes enviats i els resultats. Una baixada completa indica que el servidor ha acabat d’enviar el contingut. El servidor no pot assegurar que el navegador l’hagi desat al dispositiu.

El servidor admet una instància activa per base de dades i espai temporal. Si perd la connexió que en garanteix l’exclusió, s’atura. Una altra instància només ha de recuperar la mateixa base i el mateix volum. Els fitxers temporals es desen amb identificadors aleatoris. No els moguis ni els editis manualment.

## Incidències habituals

| Situació | Com actuar |
|---|---|
| Pèrdua de permisos | Comprova l’accés del creador, l’autorització de la carpeta i els permisos del servei. Un administrador amb dret d’escriptura pot autoritzar aquell lliurament a la mateixa destinació. |
| Confirmació incerta | Fes servir la comprovació de destinació. Si el contingut no coincideix o la destinació és ambigua, el servei conserva el temporal. Evita repetir l’escriptura. |
| Disc ple | Redueix les noves reserves o allibera espai extern a la cua. Les pujades en espera es reprenen soles si la pestanya continua oberta. |
| Autorització del NAS caducada | Demana a la persona titular que torni a entrar. En una [sol·licitud sense caducitat](beta.md#caducitat-dels-enllaços), es tornen a comprovar automàticament els lliuraments aturats només per aquest motiu si encara no s’havia intentat escriure el fitxer. Revisa la resta a Lliuraments pendents. |
| Correu incert | Comprova els registres del proveïdor abans d’enviar un altre missatge. El correu té una cua independent. Un error de correu no repeteix el lliurament d’un fitxer. |
| Pèrdua del segon factor | Verifica la identitat de la persona fora de l’aplicació. Executa `scripts/compose run --rm app reset-factor NOM`. Es retiren les sessions i l’ordre mostra un codi d’alta nou. |
| Compte sense segon factor | Crea un codi a Administració, a l’apartat Equip, o executa `scripts/compose run --rm app enroll-code NOM`. El codi caduca al cap de 24 hores i només serveix una vegada. Fes-lo arribar per una via en què puguis confirmar qui és la persona. |
| Massa intents | L’espera creix amb cada error fins a una hora i es reinicia quan la dada és correcta. Un navegador que ja ha completat el segon factor té un comptador propi. Si la persona titular no ha fet els intents, canvia la contrasenya de Synology. |

Els límits d’entrada i de codis utilitzen comptadors a PostgreSQL. Comprova el rellotge del NAS i del dispositiu abans de repetir un codi. La validesa local del segon factor és independent de l’autorització de File Station.

## Conservació

Els temporals d’un enviament s’alliberen després de la retirada o caducitat. Un fitxer rebut s’allibera quan s’ha comprovat la còpia del NAS. Les reserves de recepció que encara no han rebut cap byte s’alliberen després de 10 minuts d’inactivitat. Una pujada pública començada es cancel·la després d’un dia sense activitat. Si falta espai, n’hi ha prou amb una hora. També té un termini màxim de 12 hores més el temps necessari per enviar el fitxer a 128 KiB per segon. Les pujades de l’equip es cancel·len després de set dies sense activitat. Les imatges de marca que cap enllaç ni la configuració fan servir s’esborren al cap d’un dia. Els originals i els lliuraments ja desats queden fora de la neteja.

La conservació de pendents és de 14 dies inicialment. L’eliminació automàtica està desactivada. Si s’activa, el servei només pot retirar un fitxer pendent sense escriptura iniciada ni operació en curs, una vegada superat el termini i transcorregudes 24 hores des de l’avís registrat. L’avís es registra a l’historial i es posa a la cua de correu per als administradors amb adreça configurada. La manca d’adreça o el rebuig del proveïdor no equivalen a una confirmació de lectura. Mantén desactivada l’eliminació fins a validar el circuit d’avisos.

Les confirmacions incertes no caduquen automàticament. El servei torna a comprovar-les amb una espera creixent. El registre d’activitat dura 180 dies. La cua de correu esborra els continguts capturats al cap de 30 dies i els codis al cap de deu minuts. Els rebuts, les metadades dels enllaços i les dades dels formularis es mantenen a PostgreSQL. Revisa la política de dades de la instal·lació abans d’admetre material real.

## Límits compartits

Amb les vuit transferències simultànies del model, l’equip en té dues de reservades i els visitants en poden ocupar fins a sis. Per a altres valors, es reserva una quarta part de les places, arrodonida a la baixa, amb un mínim d’una si n’hi ha almenys dues. Cada visitant o xarxa pot ocupar fins a tres places. Una connexió que deixa de llegir durant 30 segons es tanca i allibera la plaça.

Si hi ha prou espai, el primer fitxer d’un enllaç pot ocupar tota la capacitat admesa. A partir del segon, les pujades sense acabar del mateix visitant poden ocupar una quarta part de l’espai temporal, i les de tot l’enllaç la meitat. Si cal recuperar espai, el servei comença per les pujades que fa més temps que estan inactives. Les conserva si cancel·lar-les totes tampoc permetria fer la reserva.

## Còpia coherent

Desa una còpia separada i protegida de la configuració, la clau mestra i els secrets dels connectors. Anota també la versió del codi i conserva la imatge o el binari anterior. Els originals i les aportacions definitives necessiten la còpia de seguretat pròpia del NAS.

Fes la còpia amb el servidor d’aplicació aturat i PostgreSQL actiu. L’eina obté el mateix bloqueig que el servei i crea una carpeta nova. Inclou el bolcat de PostgreSQL, els fitxers temporals i un inventari de SHA-256. Guarda’ls en un destí xifrat i amb accés restringit. L’inventari detecta canvis accidentals. Només s’han de restaurar còpies de procedència fiable.

```sh
scripts/compose stop app
python3 -B scripts/backup.py backup backups/abans-del-canvi --compose
python3 -B scripts/backup.py verify backups/abans-del-canvi
scripts/compose start app
```

El bolcat utilitza [pg_dump en format personalitzat](https://www.postgresql.org/docs/16/app-pgdump.html). Les credencials dels rols i la clau mestra de l’aplicació no formen part del bolcat. Les dades temporals sí que poden contenir informació privada.

## Restauració

1. Prepara una instal·lació separada amb la mateixa versió del codi, una base buida i un volum temporal buit. Mantén-hi tancat l’accés de clients. Restaura la configuració i la clau mestra originals. Si canvies les credencials de PostgreSQL, adapta també el fitxer de connexió.
2. En un amfitrió de recuperació, arrenca només PostgreSQL. La inicialització de Compose crea el rol de l’aplicació.
3. Verifica l’inventari, restaura i comprova les migracions. El procés rebutja sobreescriure una instal·lació existent.

```sh
scripts/compose up -d db
python3 -B scripts/backup.py verify backups/abans-del-canvi
python3 -B scripts/backup.py restore backups/abans-del-canvi --compose
scripts/compose run --rm app migrate
scripts/compose run --rm app check
```

4. Revisa les revocacions i els canvis de permisos posteriors a la còpia. Una còpia només coneix l’estat de la data en què es va fer. Mantén les entrades públiques desconnectades fins que hagis reconciliat aquests canvis.
5. Arrenca l’aplicació amb `scripts/compose up -d app`. Les sessions restaurades es retiren i els correus pendents queden per revisar. Torna a entrar, contrasta una mostra dels rebuts i comprova els fitxers pendents abans d’habilitar l’accés públic.

Amb PostgreSQL natiu, indica `PGHOST`, `PGPORT`, `PGUSER` i `PGDATABASE`. Utilitza un fitxer privat d’autenticació quan calgui. Substitueix `--compose` per `--spool /ruta/privada`. La restauració requereix una altra base buida i una altra carpeta.

## Actualització i retorn

Si has instal·lat la imatge publicada amb `scripts/update.py --install`, segueix la [guia d’actualitzacions i recuperació del contenidor](updates.md). Per evitar que una compilació local substitueixi la referència desada, reserva les ordres de compilació per a instal·lacions manuals.

En una instal·lació manual, atura l’aplicació i completa la còpia abans de canviar la versió. Construeix la imatge nova amb `scripts/compose build app`. Executa `scripts/compose run --rm app migrate`, comprova l’estat i arrenca amb `scripts/compose up -d app`. Les migracions es registren amb un resum. Si se n’ha modificat una, el servei s’atura.

Per tornar enrere després d’una migració, recupera junts la versió anterior, la base i els fitxers temporals d’abans del canvi. Si la versió nova ja ha rebut material, conserva’n també una còpia i reconcilia els lliuraments abans de reobrir. No despleguis un binari antic sobre una base de dades d’una versió posterior.
