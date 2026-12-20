# Identitat i autenticació reforçada

> Document de l’estudi inicial. Les propostes i els resultats descriuen la fase anterior al desenvolupament. Per a la beta, consulta el [funcionament actual](beta.md) i la [guia d’instal·lació](installation.md).

Es proposa l’opció híbrida. El personal entra per la xarxa privada, s’identifica amb Synology SSO Server si supera P01 i acredita el segon factor abans d’obtenir cap privilegi. SynoTransfer conserva una identitat interna i comprova les accions de negoci. Les operacions de fitxers requereixen, per separat, una identitat vàlida a Synology. L’accés del destinatari s’explica a [Permisos](permissions.md).

## Comparativa

| Criteri | A. Sessió nativa de DSM | B. Identitat pròpia | C. Híbrida proposada |
|---|---|---|---|
| Seguretat | DSM decideix per usuari. Exposar el formulari de contrasenya al connector amplia la confiança. | Es controla el nivell d’entrada. El compte tècnic pot tenir més drets que la persona. | SSO i verificació reforçada al panell, amb comprovació separada de cada dret a fitxers. |
| Complexitat | Baixa en una consulta interactiva, alta si cal conservar enllaços. | Cal gestionar tot el cicle d’altes, baixes i recuperació. | Cal vincular identitats i tractar divergències. |
| Manteniment | Provar l’entrada i els errors a cada actualització. | Actualitzar l’autenticador i revisar periòdicament el mapa d’arrels. | Mantenir client OIDC, connector i proves de denegació. |
| Compatibilitat amb DSM | Directa per a `Auth` i la sessió provada. | Només cal compatibilitat tècnica amb el NAS. | Depèn dels paquets SSO i de fitxers. Es poden provar per separat. |
| MFA | OTP documentat a l’API. L’entrada al portal pot admetre més factors. | WebAuthn o contrasenya i TOTP amb una biblioteca. | Prova fiable del proveïdor o repte WebAuthn local vinculat a l’entrada. |
| ACL originals | La sessió personal permet executar l’operació amb els drets de l’usuari. | Només s’apliquen les del servei. Cal restringir l’abast. | Sessió personal per explorar quan sigui viable. Publicació condicionada a la [revalidació](permissions.md). |
| Ús quotidià | Pot demanar contrasenya i OTP una altra vegada. | Compte i recuperació addicionals. | Un inici habitual i confirmació per a accions sensibles. |
| Persistència | Amb SID personal sol, insuficient després del tancament. | El servei funciona sense navegador. Risc de permisos obsolets. | Mandat limitat i sessió tècnica renovable si es pot comprovar el dret vigent. |
| Revocació | Provar efecte de baixa, canvi d’ACL i tancament a DSM. | Baixa a SynoTransfer independent de DSM. | Revocació local immediata i invalidació per esdeveniments i consultes d’autoritat. |
| Dependència de sessions | Alta. | La de l’aplicació i la tècnica tenen durades separades. | L’enllaç no depèn de la sessió del panell. |
| Credencials | La contrasenya pot transitar pel connector quan s’usa `Auth`. Mai guardar-la. | Resum de contrasenya si n’hi ha, claus públiques i secrets tècnics. | Secret OIDC, proves WebAuthn i comptes tècnics separats. SID personal efímer només si cal. |
| Actualització de DSM | Canvis d’API poden tallar l’entrada i les dades alhora. | Es manté el panell si falla el connector. | Inventari i proves per capacitat. Un error d’identitat impedeix accions protegides. |

L’opció A passaria al davant si Synology oferís delegació oficial revocable, útil fora de la sessió i limitada a objectes i operacions. L’opció B és la reserva si l’SSO no valida emissor, identitat o MFA de manera satisfactòria. Per si sola no permet oferir un explorador equivalent als permisos individuals de DSM.

## Contracte amb Synology

[SSO Server](https://kb.synology.com/es-es/DSM/help/SSOServer/sso_server_service) documenta OIDC, SAML i Synology SSO. A OIDC hi figuren `iss`, `aud`, `exp`, `iat`, `email`, `groups`, `sub` i `username`. Descriu `sub` com a nom d’usuari, amb domini quan correspongui. Davant un canvi o reutilització de nom, suspendre la vinculació i exigir revisió. No fusionar per correu. Vincular un ID local aleatori a emissor i subjecte amb historial de baixa, data d’alta i identificador immutable de directori si n’hi ha. Provar especialment que un compte recreat no hereta materials.

[OAuth Service](https://kb.synology.com/en-us/DSM/help/OAuthService/oauth_service_desc) permet registrar aplicacions amb àmbits, caducitat i revocació. Aquesta informació no acredita cap àmbit de File Station, cap intercanvi d’un ID token per un SID ni capacitat per actuar en nom de l’usuari. [`SYNO.API.Auth`](https://kb.synology.com/en-global/DG/DSM_Login_Web_API_Guide/3) descriu un flux diferent. El sistema ha de refusar un testimoni d’identitat presentat com a permís per llegir.

[Secure SignIn a DSM 7.3](https://www.synology.com/en-us/dsm/7.3/software_spec/secure_signIn) documenta TOTP, aprovació i claus U2F/FIDO2 al portal. No se’n dedueix que `Auth` accepti directament una passkey, que l’SSO enviï `amr` o `acr` amb una semàntica prou forta o que admeti totes les claus sincronitzades. Provar el paquet i el navegador concrets. No desar la llavor personal de TOTP, la contrasenya de DSM ni una excepció de dispositiu de confiança.

## Entrada al panell

`admin.transfer.example.org` i el proveïdor de Synology només són accessibles per xarxa privada o VPN. Fer servir codi d’autorització amb PKCE S256, redirecció exacta, `state` i `nonce` vinculats a la sessió prèvia. Validar signatura amb les claus de l’emissor fixat, algoritmes acceptats, emissor, audiència, temps i, si escau, `azp`. El servidor fa l’intercanvi. No lliurar testimonis del proveïdor al JavaScript ni sol·licitar accés indefinit. [OpenID Connect Core](https://openid.net/specs/openid-connect-core-1_0.html) i [RFC 9700](https://www.rfc-editor.org/rfc/rfc9700.html).

```mermaid
sequenceDiagram
    actor U as Personal
    participant P as Panell privat
    participant I as Proveïdor OIDC
    participant A as Autorització de SynoTransfer
    participant S as Connector privat
    U->>P: Inicia sessió des de la xarxa privada
    P->>A: Inicia la transacció d’entrada
    A-->>P: URL del proveïdor amb repte PKCE, state i nonce
    P-->>U: Redirecció al proveïdor
    U->>I: S’identifica al proveïdor
    I-->>U: Redirecció a l’URL privada registrada
    U->>P: Retorna el codi i l’estat
    P->>A: Transmet el retorn i la sessió prèvia
    A->>I: Bescanvia el codi amb el verificador PKCE
    I-->>A: Identitat signada
    A->>A: Comprova la identitat i el vincle local
    alt Falta prova suficient del segon factor
        A-->>P: Repte WebAuthn vinculat al compte i a la sessió
        P-->>U: Demana el factor registrat
        U->>P: Resposta de l’autenticador
        P->>A: Verifica la resposta i la sessió
    end
    alt Identitat i factors vàlids
        A-->>P: Renova l’identificador de sessió
        P-->>U: Obre el panell
        U->>P: Tria una arrel
        P->>A: Demana explorar-la
        A->>S: Comprova identitat personal i dret
        S-->>A: Resultats autoritzats o denegació
        A-->>P: Pàgina filtrada o accés denegat
        P-->>U: Mostra el resultat
    else Identitat o factors insuficients
        A-->>P: Denega l’accés privat
        P-->>U: No obre el panell
    end
```

El control intern allotja el client OIDC i les sessions de Better Auth amb un rol de base de dades limitat a identitat. El panell transmet inici i retorn per una interfície privada, amb origen i redireccions fixats. Cap ruta pública del motor pot invocar l’entrada, llegir comptes o recuperar testimonis. El codi d’autorització del retorn s’ha d’excloure dels registres del proxy, del panell i del control.

### Si cal una segona entrada per explorar fitxers

Si l’SSO no permet la delegació, la identificació personal amb `SYNO.API.Auth` només es planteja amb acceptació interna expressa. El formulari s’ha de distingir de l’entrada ordinària al panell.

1. Després de l’MFA, el control emet un repte breu d’un sol ús vinculat al compte esperat, sessió i connector. El navegador l’envia amb la credencial transitòria a una única ruta privada del proxy cap al connector. No s’hi envia la galeta general del panell.
2. El connector consumeix el repte amb el control. Utilitza el compte ja fixat i envia la credencial només a l’origen aprovat, amb segona prova si cal. Cap cos o paràmetre sensible als registres. Descartar credencial i OTP en acabar. Comprovar que el subjecte obtingut correspon al mateix titular. En cas de dubte, tancar la sessió del NAS i denegar.
3. El SID queda al connector, en memòria i vinculat a la sessió privada. Una referència interna permet que el control demani operacions mentre sigui vigent. Sense vincle fiable o si es prohibeix aquest trànsit, desactivar aquesta ruta i restringir el selector a destinacions corporatives certificades.

## Biblioteques i proveïdors

| Alternativa | Evidència | Valoració |
|---|---|---|
| Better Auth 1.7.31 | [OAuth genèric](https://www.better-auth.com/docs/plugins/generic-oauth), [sessions i revocacions](https://github.com/better-auth/better-auth/blob/9ab3f9a48a6d8b96e93581fc812a0cd200bbcd16/packages/better-auth/src/api/routes/session.ts#L626-L872), [passkeys](https://github.com/better-auth/better-auth/blob/9ab3f9a48a6d8b96e93581fc812a0cd200bbcd16/packages/passkey/src/routes.ts#L1008-L1059) i [doble factor](https://www.better-auth.com/docs/plugins/2fa). | Primera prova amb Next.js i PostgreSQL. Activar només els fluxos previstos. La biblioteca gestiona identitat i sessió. El control d’accés de SynoTransfer és obligatori després de cada entrada. |
| Auth.js, `@auth/core` 0.41.3 | [Sessions JWT o de base de dades](https://github.com/nextauthjs/next-auth/blob/a1a16a5a7780488c7449feece410033f445d0b31/packages/core/src/lib/actions/session.ts#L42-L133) i [proveïdor WebAuthn](https://github.com/nextauthjs/next-auth/blob/a1a16a5a7780488c7449feece410033f445d0b31/packages/core/src/providers/webauthn.ts). La [guia de WebAuthn](https://authjs.dev/getting-started/authentication/webauthn) el qualifica d’experimental. | Vàlid per valorar OIDC amb un proveïdor que imposi MFA. No basar el control obligatori en el proveïdor experimental. |
| [Keycloak](https://www.keycloak.org/docs/latest/server_admin/) | Polítiques OTP i WebAuthn, federació i administració de sessions. | Preferible si ja opera com a proveïdor corporatiu verificat. Instal·lar-lo només per a SynoTransfer afegeix operació i no resol la delegació de fitxers. |

Hi ha un detall decisiu a Better Auth. El [conjunt de rutes](https://github.com/better-auth/better-auth/blob/9ab3f9a48a6d8b96e93581fc812a0cd200bbcd16/packages/better-auth/src/plugins/two-factor/index.ts#L52-L56) i el [filtre posterior](https://github.com/better-auth/better-auth/blob/9ab3f9a48a6d8b96e93581fc812a0cd200bbcd16/packages/better-auth/src/plugins/two-factor/index.ts#L501-L521) cobreixen correu, nom d’usuari i telèfon. No es pot confiar en aquest filtre per exigir MFA a la tornada d’OIDC. El complement de passkeys també pot crear una sessió i la [verificació de l’usuari](https://github.com/better-auth/better-auth/blob/9ab3f9a48a6d8b96e93581fc812a0cd200bbcd16/packages/passkey/src/routes.ts#L550-L558) s’ha de configurar explícitament com a `required`.

Per això, la sessió inicial és restringida fins que l’autoritzador veu una prova admesa de l’IdP o verifica un repte propi de la mateixa transacció amb [SimpleWebAuthn](https://simplewebauthn.dev/docs/packages/server). No habilitar l’entrada independent per passkey si només es vol un segon pas. Si aquesta combinació no permet provar el vincle entre repte i sessió sense dues vies d’entrada, centralitzar el factor en un proveïdor que l’imposi. No crear un verificador criptogràfic propi.

### Configuració que cal provar a Better Auth

| Control | Evidència al codi i criteri del pilot |
|---|---|
| Verificació OIDC | El [connector genèric](https://github.com/better-auth/better-auth/blob/9ab3f9a48a6d8b96e93581fc812a0cd200bbcd16/packages/better-auth/src/plugins/generic-oauth/index.ts#L291-L342) pot exigir `requireIdTokenVerification` amb emissor i URL de claus de signatura. Mantenir la [vinculació de `nonce`](https://github.com/better-auth/better-auth/blob/9ab3f9a48a6d8b96e93581fc812a0cd200bbcd16/packages/better-auth/src/plugins/generic-oauth/types.ts#L292-L304) i PKCE. Si el paquet de Synology no permet comprovar la resposta sencera, descartar aquesta combinació. |
| Comptes | Tancar [altes del proveïdor](https://github.com/better-auth/better-auth/blob/9ab3f9a48a6d8b96e93581fc812a0cd200bbcd16/packages/better-auth/src/plugins/generic-oauth/types.ts#L234-L242) i [vincles automàtics](https://github.com/better-auth/better-auth/blob/9ab3f9a48a6d8b96e93581fc812a0cd200bbcd16/packages/core/src/types/init-options.ts#L1201-L1230). Aprovisionar el compte i l’associació per un procediment autoritzat. Demostrar que una alta nova amb el mateix correu no hereta drets. |
| Persistència | Les [opcions de compte](https://github.com/better-auth/better-auth/blob/9ab3f9a48a6d8b96e93581fc812a0cd200bbcd16/packages/core/src/types/init-options.ts#L1313-L1356) i els camins d’[alta](https://github.com/better-auth/better-auth/blob/9ab3f9a48a6d8b96e93581fc812a0cd200bbcd16/packages/better-auth/src/oauth2/link-account.ts#L591-L601) i [actualització](https://github.com/better-auth/better-auth/blob/9ab3f9a48a6d8b96e93581fc812a0cd200bbcd16/packages/better-auth/src/oauth2/link-account.ts#L455-L486) són rellevants fins i tot si només cal saber qui ha entrat. Evitar la galeta de compte del proveïdor i l’actualització de testimonis quan no calguin. Comprovar cada camp desat, inclòs `idToken`, tant a la primera vinculació com a les entrades següents. |

Per a identitat simple, descartar els testimonis del proveïdor un cop validats. Provar els [controls previs d’escriptura de comptes](https://github.com/better-auth/better-auth/blob/9ab3f9a48a6d8b96e93581fc812a0cd200bbcd16/packages/core/src/types/init-options.ts#L1584-L1636) o un adaptador compatible amb aquest requisit. Si no es pot garantir la minimització, canviar d’integració. Una futura autorització delegada de fitxers tindria custòdia, revocació i retenció pròpies.

## Factors i recuperació

- Per a administració, exigir identificació corporativa i clau FIDO2 amb verificació local. Registrar dues claus per persona privilegiada, una de reserva. Per a la resta del personal, demanar igualment MFA i preferir WebAuthn. Verificar origen exacte, RP ID privat, repte aleatori d’un sol ús, credencial vinculada i indicador de verificació. Una passkey sincronitzada té un model de recuperació diferent del d’una clau física gestionada.
- La contrasenya amb TOTP és una alternativa per a personal ordinari només si s’aprova expressament. TOTP pot ser capturat en temps real. Limitar intents, impedir reutilització, mantenir rellotges sincronitzats i protegir el secret. Un correu o un codi de recuperació no obre el panell amb privilegis.
- L’alta inicial exigeix verificar la identitat pel procediment corporatiu. Per canviar factors cal un factor anterior verificat recentment. Si se n’han perdut tots, suspendre, validar la persona amb una segona persona responsable i limitar la sessió a tornar a registrar factors. Desar només resums dels codis aleatoris d’un sol ús, invalidar els anteriors, revocar sessions, avisar per un canal conegut i exigir una nova entrada completa.
- Tancar autoregistre, associació automàtica de comptes, enllaços màgics, inici local alternatiu i recuperació deficient. Provar també API, navegador antic, alta de dispositius, retorn d’OIDC, renovació i eines d’administració. Un compte d’emergència ha d’estar fora de l’accés públic, auditat i amb requisits equivalents.

Referències de control per a P02 i P21. [NIST SP 800-63B-4](https://pages.nist.gov/800-63-4/sp800-63b.html), [WebAuthn](https://www.w3.org/TR/webauthn-3/) i [OWASP sobre substitució de factors](https://cheatsheetseries.owasp.org/cheatsheets/Multifactor_Authentication_Cheat_Sheet.html). Les durades i els límits es defineixen a [Sessions](session-management.md).
