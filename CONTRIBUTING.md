# Contribucions

Fes els canvis en una branca de `main`. A la proposta de canvi explica quin problema resols, com l’has reproduït i quines proves has executat. Si canvies els permisos o la conservació, inclou un cas en què l’operació hagi de quedar bloquejada.

## Afegir una llengua

1. Copia [locales/ca](locales/ca) en una carpeta nova sota `locales`. Utilitza un codi com `fr` o `pt-BR`. Mantén els noms dels fitxers.
2. Tradueix els valors. A `mail.json`, escriu el nom propi de la llengua a `_name`. El selector, les previsualitzacions i els correus utilitzen el mateix catàleg.
3. Conserva les claus, les variables com `{file}` i els salts de línia necessaris. Utilitza text pla i cometes tipogràfiques. Evita HTML, etiquetes i cometes dobles rectes dins dels valors.
4. Mantén `_one` i `_other` per a cada recompte. Si la llengua té altres formes per a enters, afegeix els sufixos que corresponguin entre `_zero`, `_two`, `_few` i `_many`. Conserva la variable `{n}` en cada forma. El navegador tria la forma amb `Intl.PluralRules`.
5. Afegeix a [la llista pública](.dockerignore) una entrada `!locales/fr/nom.json` per cada fitxer, amb el codi de la teva llengua i en ordre alfabètic. Fes `git add` només dels fitxers que hagis revisat.
6. Executa `make all`, `bin/synotransfer languages` i `go test -run TestCatalogs .`. Comprova els textos llargs, els recomptes, les sol·licituds i el correu local a l’[entorn de proves](docs/testing.md). Obre una PR amb els canvis.

Les claus s’han de definir una sola vegada per llengua. La compilació de la distribució comprova les variables i les formes de plural. Les marques i els textos específics d’una instal·lació es gestionen al tauler.

## Codi i proves

```sh
gofmt -w *.go internal/nas cmd/source
make all check test
git diff --check
git diff --cached --check
```

`make check` compara el codi font empaquetat amb la llista de fitxers de Git. Quan afegeixis un fitxer públic, registra’l explícitament a `.dockerignore` i prepara’l a Git. Si afegeixes una dependència, revisa també [els avisos de llicència](licenses/README.md). Crea una migració numerada per a cada canvi d’esquema. Editar una migració ja aplicada impedeix arrencar.

## Dades de prova

Utilitza mostres generades, dominis reservats i carpetes fictícies. Reserva `.local/` i `private/` per a credencials, captures i dades de laboratori. Evita afegir al repositori respostes de DSM, llistes de fitxers, noms de clients, enllaços, registres, claus o certificats reals.

Les proves automàtiques utilitzen l’adaptador local. Les proves sobre un NAS requereixen comptes de laboratori i autorització per a la carpeta concreta. Les dades de reproducció d’un problema de seguretat es comuniquen pel [canal privat](SECURITY.md).

Quan obris una proposta, confirma que pots distribuir la teva contribució amb la [llicència del projecte](LICENSE).

## Capçaleres del README

Els botons d’idioma enllacen [la versió en anglès](README.md) i [la versió en català](README.ca.md). Si canvies el text de la capçalera o la imatge de marca, revisa [la plantilla](scripts/readme.cjs). Amb Playwright i Chromium disponibles, executa `node scripts/readme.cjs` des de l’arrel i comprova les dues imatges abans de publicar-les.
