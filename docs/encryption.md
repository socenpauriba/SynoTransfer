# Xifratge i custòdia de claus

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

Proposta de pilot amb tres proteccions. HTTPS per a tots els accessos, xifratge de l’espai de treball i de les còpies, i protecció addicional dels camps que farien mal encara que només es filtrés la base de dades. Els fitxers normals han de continuar sent llegibles amb les eines corporatives una vegada desats a Synology.

## Comunicacions

- Preferir TLS 1.3. Admetre TLS 1.2 només amb configuració moderna de biblioteca, intercanvi efímer i xifratge autenticat per als clients que ho necessitin. Excloure protocols antics, suites febles i 0-RTT per a ordres amb efectes. [RFC 9325](https://datatracker.ietf.org/doc/html/rfc9325) i [OWASP TLS](https://cheatsheetseries.owasp.org/cheatsheets/Transport_Layer_Security_Cheat_Sheet.html).
- Emetre sempre enllaços HTTPS i no acceptar cossos ni secrets per HTTP. Activar [HSTS](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Strict-Transport-Security) de manera gradual després de provar la renovació de certificats. Aplicar-lo a cada host. No activar `includeSubDomains` ni la precàrrega sense inventari i pla de recuperació de tots els noms afectats.
- TLS cap a DSM amb nom DNS fix, cadena i nom verificats. Distribuir l’arrel d’una CA privada si cal, en lloc d’ometre la comprovació. Provar renovació amb solapament. Un certificat caducat, aliè o desconegut ha d’aturar la connexió i generar avís. Cap excepció persistent de tipus `insecure`.
- Per al pilot, TLS mutu entre motor, control i connectors, amb identitats per servei i audiència comprovada. També entre màquines si es desplaça l’entrada. Al tram local entre proxy i servei, usar TLS autenticat o sòcol Unix amb permisos exclusius si es demostra l’aïllament. PostgreSQL amb TLS verificat si es fa servir TCP, identitats separades i autenticació amb [certificat](https://www.postgresql.org/docs/current/auth-cert.html) o [SCRAM-SHA-256](https://www.postgresql.org/docs/current/auth-password.html). No pressuposar que DSM accepti certificats de client.
- Galetes `Secure`, `HttpOnly`, d’un sol amfitrió i `SameSite` tan restrictiu com admeti el flux. Assajar `Lax` quan es torna d’OIDC. Excloure secrets del camí i la consulta de les URL de SynoTransfer. No registrar paràmetres del retorn OIDC, que pot contenir un codi efímer. `Referrer-Policy: no-referrer`, `Cache-Control: no-store` per a dades i sessions, sense analítica externa. [Bescanvi del fragment i verificació](permissions.md).

## Protecció per tipus de dada

| Dada | Protecció inicial | Límit o prova |
|---|---|---|
| Parcials, registres de fragments, quarantena, temporals i ZIP | Volum xifrat dedicat i permisos per procés. Incloure fitxers de treball, bolcats i espai d’intercanvi en la revisió. | El procés amb accés al volum desbloquejat veu les dades. Evitar qualsevol còpia del proxy en un altre volum. |
| Originals i recepcions definitives | Protecció nativa i permisos de l’arrel corporativa, verificats amb el responsable del NAS. | L’aplicació no xifra ni reescriu originals. No prometre una protecció que l’arrel real no tingui. |
| PostgreSQL, índexs, WAL i exportacions | Volum xifrat, rols separats i còpia xifrada fora del NAS. | Un bolcat lògic ja no queda protegit pel xifratge del volum. Tractar igualment els fitxers temporals de restauració. |
| Rutes, noms sensibles, correus, observacions, formularis i informació privada de connexió | Xifratge autenticat de camp quan siguin necessaris. Minimitzar o suprimir abans de xifrar. | Cercar per ID, data i estat. Evitar duplicar el mateix valor en clar a índexs, registres o missatges. |
| Credencials tècniques, secret OIDC, claus de servei i de correu | Gestor de secrets amb accés limitat al procés consumidor. En base, només identificador de secret i versió. | El connector pot necessitar una credencial recuperable per iniciar sessió. No és una contrasenya d’usuari que SynoTransfer hagi de validar. |
| SID, galetes DSM i tokens delegats | Preferir memòria de vida breu al connector. Si hi ha delegació oficial persistent, xifrar fora de la taula d’identitat i auditar cada ús. | No persistir una sessió personal per simular la delegació. |
| Secrets aleatoris d’enllaç, sessió i recuperació | Resum SHA-256 per a secrets opacs d’alta entropia amb unicitat, termini i revocació. | Només una safata de sortida xifrada i efímera pot contenir el secret necessari per a un correu pendent. |
| OTP i segon factor | Codi curt amb verificador HMAC de biblioteca i clau fora de la base, vida curta i intents limitats. Secret TOTP xifrat si s’utilitza. Per a WebAuthn, clau pública i metadades necessàries. | Un codi de pocs dígits no té l’entropia d’un secret de 32 bytes. No desar claus privades dels autenticadors. |
| Contrasenyes locals i de protecció d’enllaç | Argon2id amb sal aleatòria individual i paràmetres versionats dins el verificador. | Sense xifratge reversible. Les contrasenyes personals de DSM no es desen. |

[Synology documenta el xifratge de volum](https://global.download.synology.com/download/Document/Software/WhitePaper/Package/StorageManager/All/enu/Synology_Volume_Encryption_White_Paper_enu.pdf#page=4) per a dades i metadades del volum. Verificar [model i compatibilitat](https://kb.synology.com/en-me/DSM/tutorial/Which_models_support_encrypted_volumes), ubicació física dels volums Docker i disponibilitat del dipòsit de claus abans de l’arrencada. Custodiar la [clau de recuperació del volum](https://kb.synology.com/en-ph/DSM/tutorial/How_do_I_unlock_an_encrypted_volume) per separat.

Si el model no admet volums xifrats, avaluar [carpetes compartides xifrades](https://kb.synology.com/en-us/DSM/tutorial/How_to_encrypt_and_decrypt_shared_folders_on_my_Synology_NAS) pròpies de SynoTransfer. Provar compatibilitat amb Container Manager, noms, permisos, muntatge, sincronització i canvi de nom segur. Una carpeta no cobreix automàticament el directori de PostgreSQL, el motor Docker i els registres. Si no es pot protegir tot l’espai sensible, cal un amfitrió amb disc xifrat o aturar el pilot amb dades reals.

Per a Argon2id, prendre com a sòl de referència d’[OWASP](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html) 19 MiB, dues iteracions i paral·lelisme 1. Mesurar costos al NAS i pujar-los mentre hi hagi marge. Limitar verificacions simultànies abans d’assignar memòria i actualitzar paràmetres després d’una autenticació correcta. Validar l’algoritme real de la biblioteca d’autenticació, sense suposar-ne el valor per defecte. [RFC 9106](https://www.rfc-editor.org/rfc/rfc9106.html).

## Xifratge d’aplicació i rotació

Per a camps sensibles, fer servir una biblioteca mantinguda de xifratge autenticat amb dades associades, AEAD. Lligar el valor al tipus de registre, l’ID i el camp perquè no es pugui traslladar un xifrat vàlid a un altre context. Les dades associades no són secretes. Versionar l’esquema per poder restaurar registres antics.

| Opció | On té sentit | Precaució |
|---|---|---|
| [AES-256-GCM](https://csrc.nist.gov/pubs/sp/800/38/d/final) | Camps petits, interoperabilitat i equips amb acceleració AES. Primera candidata per al control. | La biblioteca ha de gestionar correctament els valors únics per missatge, l’autenticació i els límits d’ús de clau. No usar una sola invocació per a 100 o 500 GB. |
| [XChaCha20-Poly1305 de libsodium](https://doc.libsodium.org/secret-key_cryptography/aead/chacha20-poly1305/xchacha20-poly1305_construction) | Alternativa amb valors d’un sol ús de 192 bits si els clients són compatibles i el maquinari ho aconsella. | Verificar [suport, límits i portabilitat](https://doc.libsodium.org/secret-key_cryptography/aead). No pressuposar disponibilitat nativa al navegador ni afegir un segon format sense necessitat. |
| [Streaming AEAD de Tink](https://developers.google.com/tink/streaming-aead) | Fitxers molt grans quan cal separar les claus del volum i s’ha aprovat un format de flux. | Verificar en la implementació triada la represa d’escriptura, lectura aleatòria, detecció de truncament i comportament en actualitzar. Un flux autenticat segmentat no resol automàticament tus o els rangs HTTP. |

Proposta de **xifratge per embolcall** segons [OWASP](https://cheatsheetseries.owasp.org/cheatsheets/Cryptographic_Storage_Cheat_Sheet.html) i el [model de gestió de claus de dades](https://docs.cloud.google.com/kms/docs/envelope-encryption). No exigeix un proveïdor de núvol concret.

1. Una clau de dades, DEK, protegeix una unitat definida, com les dades personals d’una aportació. Una clau mestra, KEK, en un gestor separat, protegeix la DEK. Desar amb la dada la DEK embolcallada, l’identificador i la versió de clau i el resultat autenticat de la biblioteca.
2. Només la identitat que necessita llegir el camp pot demanar el desembolcall. Registrar l’ús sense valors. Claus i credencials d’accés separades entre prova, producció, còpies, correu i verificació de codis. Un fitxer de secret muntat al contenidor necessita també permisos i protecció a l’amfitrió.
3. En rotació ordinària, escriure amb la KEK nova, tornar a protegir les DEK en lots i comprovar que es llegeixen. Preservar versions antigues protegides mentre alguna còpia vigent les necessiti. Si s’ha exposat una DEK, tornar a xifrar les dades amb clau nova i investigar les còpies. Canviar només l’embolcall no recupera la confidencialitat perduda.
4. Custodiar material de recuperació xifrat fora del NAS amb responsables identificats. Assajar pèrdua del gestor, restauració d’una còpia anterior a la rotació i denegació al frontal. Si falta una clau, fallar sense gravar en clar ni regenerar el secret sobre les dades antigues. [Cicle de vida dels secrets](https://cheatsheetseries.owasp.org/cheatsheets/Secrets_Management_Cheat_Sheet.html).

Mesurar TLS extern i intern, xifratge de disc, càlcul de resums i compressió per separat i combinats al [banc de proves](benchmarking.md). Mesurar CPU per GiB, cabal, espera de disc, memòria i latència d’accés a claus. Evitar una crida remota al gestor per fragment. Xifrar dues vegades tot el temporal només seria útil si la segona capa tingués una custòdia i una amenaça diferents.

## Mode confidencial d’extrem a extrem (després de l’MVP)

La condició és que el servidor rebi text xifrat i no tingui la clau per desxifrar-lo. Per tant, començar, si s’aprova, amb temporals entre dos clients compatibles. Un fitxer ja accessible en clar a Synology no adquireix aquesta propietat per compartir-lo a través d’un proxy.

| Aspecte | Conseqüència i prova prèvia |
|---|---|
| Client i confiança | [Web Crypto](https://developer.mozilla.org/en-US/docs/Web/API/Web_Crypto_API) ofereix primitives de baix nivell. Seleccionar un protocol i format existents amb implementació auditada, límits coneguts i vectors de prova. [La matriu de Tink](https://developers.google.com/tink/supported-key-types) no és prova de disponibilitat del format al navegador. No dissenyar el protocol a mida. |
| Intercanvi de claus | Usar identitat i clau pública del destinatari verificades per un canal independent o un mecanisme de compartició revisat fora del servidor. Una pàgina modificada pel servidor podria capturar la clau. Si el model inclou aquest adversari, cal un client verificable independent del web servit. |
| Fitxers grans | Xifrar i desxifrar en segments autenticats amb memòria acotada. Verificar ordre, mida, final i integritat abans d’acceptar el resultat. Mesurar en mòbil i escriptori. |
| Represa | Desplaçaments de tus sobre bytes xifrats. Exigir que la implementació admeti reinici segur, frontera de segment i rangs autenticats. Si no és segur reprendre, descartar l’intent i tornar a xifrar amb clau nova. |
| Serveis que canvien | El servidor no pot previsualitzar, analitzar el contingut amb antivirus, calcular el resum del text en clar ni crear un ZIP dels originals. Agrupar al client abans de xifrar, o lliurar objectes xifrats separats. Ocultar també els noms si la política ho exigeix. La mida i el patró d’accés poden continuar sent visibles. |
| NAS i recuperació | Drive pot custodiar bytes opacs si l’API els accepta. La lectura i edició habituals requereixen desxifrar al client. Si no hi ha custòdia de recuperació acordada, perdre la clau comporta perdre l’accés. Una clau corporativa de recuperació canvia qui pot llegir les dades i s’ha d’explicar abans d’enviar. |

Descartar aquest mode en recepcions que necessitin anàlisi central obligatòria o documents directament utilitzables a File Station. Requerir revisió criptogràfica independent i proves d’interoperabilitat abans de canviar aquesta decisió.
