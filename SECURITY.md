# Comunicar un problema de seguretat

SynoTransfer està en beta. Envia els informes al responsable de la instal·lació o al canal privat del repositori que distribueix la teva versió.

**No obris una incidència pública amb informació sensible.** Si l’allotjament disposa d’un canal privat de seguretat, utilitza’l. A GitHub, quan estigui habilitat, és [Security → Report a vulnerability](https://docs.github.com/en/code-security/how-tos/report-and-fix-vulnerabilities/report-privately). El projecte encara no té un canal públicament anunciat. Abans de publicar el repositori cal activar i provar aquesta via o indicar una adreça privada de contacte.

Si el canal encara no està disponible, comunica al responsable del projecte que necessites una via privada. Reserva’n els detalls fins que la tinguis.

## Informació per a la notificació privada

- Component i versió o revisió de Git, comportament observat i impacte.
- Condicions necessàries i una reproducció mínima amb dades fictícies en un entorn autoritzat.
- Si és rellevant, nom i versió de l’API, codi d’error i diferència entre el resultat esperat i el rebut.

No hi incloguis contrasenyes, codis, galetes, SID, claus, enllaços actius, adreces internes, noms de fitxers reals, respostes completes ni dades de clients. No cal repetir el problema amb dades reals per documentar-lo.

## Si s’ha exposat un secret

El responsable de la instal·lació ha de revocar o renovar el secret afectat i revisar les sessions que en depenien. Retirar-lo del darrer canvi no invalida les còpies que ja hagin circulat. Conserva les evidències en un espai restringit. Consulta la [guia d’operacions](docs/operations.md) per revisar els accessos, les claus i l’historial de la beta.
