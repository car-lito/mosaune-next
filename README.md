# Mosaune

Mosaune est un serveur multimédia personnel pour NAS. On installe les fonctions dont on a besoin. Une installation neuve ouvre une page d’accueil même si aucune famille de médias n’est installée.

Ce dépôt démarre le nouveau noyau. Les jalons ci-dessous décrivent les premières livraisons attendues.

**État : jalons 1 et 2 validés sur un serveur ARM64 de test ; jalon 3 : lecteur vidéo essayé avec la 0.3.0 (validation en attente), correctifs en 0.3.1, TMDB en 0.4.0 à essayer ; interface et thèmes d’essai en 0.5.0, fiche film refaite en 0.6.0, puis complétée en 0.7.0 (modifier un film, films suggérés, barre latérale réductible) ; recherche du noyau et films hors bibliothèque en 0.8.0, recherche en direct et notifications en 0.9.0, correctifs de revue et crédits TMDB en 0.10.0, liste de recherche unifiée en 0.11.0, chargement des fiches Films en 0.12.0, fiches des personnes et filtre Acteurs en 0.13.0, navigation des rangées et personnalisation des personnes en 0.14.0, pages Découvrir et Bibliothèque de Films en 0.15.0, menus déroulants et modes d’affichage en 0.15.1, Découvrir enrichi en 0.15.2, navigation continue et fuseau horaire en 0.15.3, filmographies, paramètres, collections et catégories en 0.16.0, saisie des collections manuelles corrigée en 0.16.1.** Le serveur (`cmd/mosaune`) affiche une page brute avec sa version, l’état de son dossier de données et du dossier médias, et les extensions disponibles. Installer Films installe aussi le lecteur vidéo. Depuis la fiche d’un film, **Lire** ouvre le lecteur Mosaune, qui continue dans un bandeau pendant la navigation. L’extension TMDB, installée à part avec une clé personnelle, complète la fiche. Historique : [CHANGELOG](CHANGELOG.md). Suite prévue : [feuille de route](docs/feuille-de-route.md).

## Développer

Go (version de `go.mod`) suffit :

```sh
go test ./...
go run ./cmd/mosaune -media <dossier-d-essai>   # http://127.0.0.1:47841/, données dans ./data
```

Une construction locale affiche la version `dev`. Seule la CI donne un numéro, à partir de l’étiquette Git `vX.Y.Z`. La CI lance trois scripts :

- `scripts/test-image.sh` démarre les images comme en production : racine en lecture seule, aucun privilège, volume propre ;
- `scripts/test-films.sh` y joue le parcours Films avec un dossier d’essai synthétique monté en lecture seule ;
- `scripts/test-lecteur.sh` lit une vidéo synthétique dans un vrai navigateur sans fenêtre (`tests/navigateur/lecteur.mjs`, Node 22 ou plus, sans dépendance).

Pour un essai du lecteur sur PC :

```sh
go run ./scripts/mp4-essai "essai/Film d'essai (2026)/Film d'essai (2026).mp4"
go run ./cmd/mosaune -media essai -data "$(mktemp -d)"
node tests/navigateur/lecteur.mjs http://127.0.0.1:47841 <chemin de Chrome ou Brave>
```

## Architecture

- **Noyau** (`internal/core`).
  - Il sert la page d’accueil et les [paramètres](docs/parametres.md), et garde, dans le volume, l’instance et la liste des extensions installées.
  - Il donne à chaque extension un dossier de données privé et le dossier médias en lecture seule. Il monte ses pages sous `/x/<id>/` et affiche ses rubriques.
  - Il refuse les formulaires envoyés depuis un autre site, pour lui comme pour les extensions.
  - Il ne contient aucune règle propre aux films. Les responsabilités communes y entrent lorsqu’un parcours concret en a besoin.
- **Contrat d’extension** (`internal/extension`, version 2, publiée par `/api/extensions`) : manifeste, démarrage, pages, rubriques, arrêt, capacités.
  - Les extensions sont pour l’instant du code Go approuvé, compilé dans l’image (`cmd/mosaune/extensions.go`).
  - Être compilée rend une extension *installable*, pas installée : le propriétaire l’installe depuis la page.
  - La retirer coupe ses pages immédiatement et efface ses secrets (clé, mot de passe). Ses autres données restent pour une réinstallation, sauf demande contraire. Les médias ne sont jamais touchés. Voir [docs/parametres.md](docs/parametres.md#retirer-une-extension).
  - Une extension peut fournir une capacité (`Provides`) ou en avoir besoin (`Needs`). Le noyau installe un fournisseur avec l’extension qui en a besoin. Il refuse de retirer un fournisseur encore nécessaire, et retire avec elle un fournisseur installé seulement pour elle.
  - Une capacité dont le protocole change de façon incompatible prend une nouvelle version, écrite après son nom (`fiche-film@2`) ; la version 1 n’a pas de suffixe. Les noms sont comparés en entier : un fournisseur de l’ancienne version n’est jamais choisi pour la nouvelle. Les extensions d’une image sont compilées avec le noyau et partagent toujours la version de son contrat.
- **Pages et thèmes** : une coquille commune (barre latérale des rubriques installées) et des thèmes remplaçables faits seulement de jetons (couleurs, polices, arrondis, icônes), en mode clair et sombre. `/noyau/mosaune.js` garde le lecteur en vie pendant la navigation. Les pages n’acceptent ni script ni style intégrés. Voir [docs/themes.md](docs/themes.md).
- **Films** (`extensions/films`). Une seule extension possède sa rubrique, les règles de classement, l’indexation des films, leurs fiches et l’envoi du fichier à lire. Ces éléments vivent dans plusieurs fichiers du paquet. Un contributeur peut modifier Films ou fournir une autre extension qui la remplace ; pour l’instant, cela passe par une autre image.
- **Lecteur vidéo** (`extensions/lecteur`), capacité `lecteur-video`, partagé par Films et bientôt Séries.
  - Le navigateur décode ; toutes les commandes visibles sont celles de Mosaune et se règlent par le thème.
  - Choix de la base, formats lus directement ou à convertir, options prévues : [docs/lecteur.md](docs/lecteur.md).
- **Fournisseurs.** TMDB (`extensions/tmdb`, capacité `fiche-film@2`) est une extension indépendante. Une collection locale reste consultable quand il est absent, sans clé ou injoignable. Clé, recherche, cache et limites : [docs/tmdb.md](docs/tmdb.md).
- **Lecture audio.** Musique apportera le lecteur audio, remplaçable lui aussi.
- **Interface.** Organisation proche des serveurs multimédias connus (barre latérale, grille de jaquettes, fiche riche), avec une identité propre. Quatre thèmes d’essai sont à comparer sur la vraie interface. Les règles de classement et de lecture restent indépendantes de la présentation.

Les interfaces entre paquets se dessinent à partir de leur premier usage. Une fonction interne devient un point d’extension lorsqu’il existe une raison concrète de la partager ou de la remplacer. Le [prototype précédent](https://github.com/car-lito/mosaune) sert de référence pour les comportements, les tests et le code réutilisable. La compatibilité avec ses paquets, sa base et ses anciennes routes ne fait pas partie des critères de cette nouvelle installation. Pour TMDB, par exemple, on peut reprendre la logique de recherche et adapter le paquet au nouveau noyau.

## Premières livraisons

| Jalon | Preuve attendue |
| --- | --- |
| 1 · Noyau vide et mise à jour | Une installation de test neuve affiche sa version. Après les vérifications GitHub, une deuxième image est publiée sous un nouveau numéro ; l’instance l’adopte quand ce numéro est saisi dans la configuration du conteneur. La page affiche la nouvelle version. Un retour à la première image est essayé. |
| 2 · Films | Depuis l’installation vide, installer Films fait apparaître sa rubrique. Un dossier d’essai monté en lecture seule fournit un film visible. Retirer Films puis redémarrer laisse un noyau utilisable. Le noyau n’a besoin d’aucune règle particulière aux films. |
| 3 · Première lecture | Ouvrir la fiche du film local et lire un fichier dans un format pris en charge par le navigateur, via le lecteur vidéo séparé et ses commandes Mosaune : pause, position, volume, plein écran, bandeau pendant la navigation. La lecture locale fonctionne sans fournisseur. Avec une clé disponible, installer TMDB enrichit la fiche (0.4.0). |

## Développement et instance d’essai

Le développement se fait sur PC et la vérification automatisée sur GitHub. La CI construit l’image Linux ARM64 (et amd64) et la publie après réussite des contrôles. Chaque version porte un numéro fixe, jamais remplacé : `ghcr.io/car-lito/mosaune-next:X.Y.Z`. Un serveur se met à jour à la demande : on change ce numéro dans la configuration du conteneur (fichier Docker Compose ou interface du NAS). Le retour arrière se fait de la même façon. Aucun service de mise à jour n’est intégré à Mosaune. Voir le [guide de l’instance d’essai](deploy/README.md).

L’instance d’essai dispose de son propre port et de son propre volume de données. Le premier jalon se teste sans média. Les suivants utilisent un petit dossier d’essai monté en lecture seule. La compilation et les suites de tests tournent hors du serveur. Il n’y a pas encore de comptes : sur l’instance d’essai, toute personne qui atteint le port peut installer ou retirer une extension.

La première décision d’architecture s’est prise sur le jalon Films : une extension approuvée, compilée dans l’image et activée depuis la page. Installer ou retirer Films n’a demandé aucune règle de cinéma dans le noyau. Un format de paquet chargé à part (téléversé, isolé) reste possible plus tard, quand un besoin concret le justifiera.
