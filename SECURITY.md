# Comunicar un problema de seguretat

SynoTransfer està en beta. Si el problema afecta una instal·lació concreta, avisa també la persona que l’administra.

**No obris una incidència pública amb informació sensible.** Fes servir el [formulari privat de GitHub](https://github.com/socenpauriba/SynoTransfer/security/advisories/new). Si GitHub indica que no està disponible, obre una incidència que només demani un contacte privat i reserva’n els detalls fins que el tinguis.

## Informació per a la notificació privada

- Component i versió o revisió de Git, comportament observat i impacte.
- Condicions necessàries i una reproducció mínima amb dades fictícies en un entorn autoritzat.
- Si és rellevant, nom i versió de l’API, codi d’error i diferència entre el resultat esperat i el rebut.

No hi incloguis contrasenyes, codis, galetes, SID, claus, enllaços actius, adreces internes, noms de fitxers reals, respostes completes ni dades de clients. No cal repetir el problema amb dades reals per documentar-lo.

## Si s’ha exposat un secret

El responsable de la instal·lació ha de revocar o renovar el secret afectat i revisar les sessions que en depenien. Retirar-lo del darrer canvi no invalida les còpies que ja hagin circulat. Conserva les evidències en un espai restringit. Consulta la [guia d’operacions](docs/operations.md) per revisar els accessos, les claus i l’historial de la beta.
