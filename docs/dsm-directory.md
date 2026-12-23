# Comptes personals de DSM

[English](dsm-directory.en.md)

Per defecte només poden entrar els comptes de `team`. La sincronització permet que les persones amb compte local de DSM i accés a File Station entrin amb el nom exacte del compte i la contrasenya del NAS. SynoTransfer manté el segon factor propi. Cada persona continua subjecta als permisos de les carpetes i als límits del compte de servei.

## Qui hi pot entrar

- Se n’exclouen els comptes del sistema, els paquets, el convidat, els administradors de DSM, el compte de servei configurat i les entrades de `team` amb `disabled`. No s’importen comptes de domini ni LDAP.
- Un compte tècnic creat a mà pot semblar un compte personal. Inclou-lo a `excludeUsers` o afegeix el seu grup a `excludeGroups`. Fes-ho també quan creïs un servei nou. Els noms de les exclusions es comparen sense distingir majúscules de minúscules.
- Només un membre de `team` amb `admin` pot administrar SynoTransfer. Per als comptes de `team` es conserven els valors de `publish` i les adreces de correu explícites. Si l’adreça és buida, s’utilitza el correu de DSM. Sense cap adreça vàlida es pot entrar, però no es reben avisos per correu.
- Els altres comptes poden enviar i demanar fitxers. Per defecte poden compartir originals que puguin llegir a les arrels habilitades. Per limitar aquesta última opció a grups concrets, afegeix `"publishGroups": ["editors"]` a `directory`. Aquesta llista no limita qui pot entrar al tauler.

El recompte indica quins comptes poden provar d’entrar. File Station comprova l’accés a cada inici de sessió. Les credencials d’administració del NAS no entren al contenidor.

Quan el compte nou s’hagi sincronitzat, obre **Administració → Equip** i crea un [codi d’alta](operations.md#incidències-habituals) per configurar el segon factor. El codi caduca al cap de 24 hores. Si en generes un altre, l’anterior deixa de ser vàlid. Els comptes que ja tenen el segon factor configurat no necessiten cap codi d’alta.

## Activació amb Docker Compose al NAS

Fes servir una versió que inclogui `check-directory` i la migració 008. Desa una còpia privada de la configuració anterior. Prepara `private/app/directory-preview.json` a partir de `private/app/config.local.json`. Conserva el propietari de l’aplicació i els permisos `0600`.

Dins de `nas`, afegeix la propietat `directory`. Canvia els noms d’exemple pels teus. Mantén un administrador de SynoTransfer a `team` que sigui un usuari normal de DSM.

```json
{
  "directory": {
    "file": "/run/synotransfer/dsm-users.json",
    "excludeUsers": ["backup-service"],
    "excludeGroups": ["automation"]
  }
}
```

El programa `scripts/dsm_directory.py` s’executa a l’amfitrió amb permís per consultar els usuaris locals. Revisa el codi i protegeix el programa i la carpeta que el conté contra canvis de tercers. No el descarreguis a cada execució. El directori `private/app` ha de ser privat (`0700`) i estar muntat només per a lectura al contenidor.

1. Executa les ordres des de la carpeta de Compose al NAS. La primera només mostra recomptes. La segona escriu una llista privada amb el nom, l’UID, el correu i els grups de cada compte candidat. La tercera simula la importació i desfà la transacció. Atura’t si hi ha conflictes o si el recompte d’administradors no és el previst.

```sh
python3 -I -B scripts/dsm_directory.py private/app/directory-preview.json --check
python3 -I -B scripts/dsm_directory.py private/app/directory-preview.json
scripts/compose exec -T -e ST_CONFIG=/run/synotransfer/directory-preview.json app /synotransfer check-directory
```

2. Programa l’actualització de la llista cada 15 minuts al NAS. Utilitza rutes absolutes a la tasca de DSM i el fitxer definitiu `config.local.json`. El programa substitueix la llista d’un sol cop i conserva l’anterior si no pot completar la lectura.

```sh
python3 -I -B scripts/dsm_directory.py private/app/config.local.json
```

3. Quan no hi hagi transferències en curs, substitueix `config.local.json` per la còpia validada i reinicia només el servei `app`. Comprova l’accés amb un compte normal i obre **Administració → Emmagatzematge → Accés de l’equip** per consultar el recompte i l’última sincronització.

## Baixes i recuperació

SynoTransfer llegeix la llista a l’arrencada i la revisa cada minut. Quan hi detecta una baixa, tanca les sessions del compte i deixa de servir els seus enllaços. En cas d’urgència, invalida també les sessions a DSM i força l’actualització de la llista. Un nom amb un UID diferent o un UID amb un nom diferent queda bloquejat. No reutilitzis alhora el nom i l’UID d’una persona anterior. Abans d’assignar-los a algú altre, revisa els enllaços i el segon factor.

Si la llista falta, és invàlida o té més de 45 minuts, es bloqueja l’accés al tauler i als enllaços dels comptes afectats, inclosos els de `team`. Les dades es conserven segons la política de cada enllaç. Revisa la tasca i torna a generar la llista. Pot caldre tornar a iniciar sessió per recuperar els permisos de File Station.

Per tornar al mode manual, atura l’exportació, retira només `nas.directory` i reinicia `app` quan no hi hagi activitat. Només els comptes habilitats de `team` podran entrar. Elimina la llista privada quan ja no et calgui.

El programa llegeix els noms i identificadors del [directori local del sistema](https://docs.python.org/3/library/pwd.html#pwd.getpwall) i els contrasta amb `synouser --get`. [Synology documenta els identificadors reservats de DSM](https://kb.synology.com/en-us/DSM/tutorial/UID_GID_reserved_by_Synology). Repeteix la comprovació després d’actualitzar DSM, perquè el format de la fitxa de cada compte pot variar.
