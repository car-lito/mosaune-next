# Mosaune

Mosaune est un serveur multimédia personnel pour NAS. On installe les fonctions dont on a besoin. Une installation neuve ouvre une page d’accueil même si aucune famille de médias n’est installée.

Ce dépôt démarre le nouveau noyau. Les jalons ci-dessous décrivent les premières livraisons attendues.

**État : jalon 1 en cours de validation.** Le serveur (`cmd/mosaune`) affiche une page brute avec sa version et l’état de son dossier de données, et `/api/version`. Aucune extension n’existe encore. Historique : [CHANGELOG](CHANGELOG.md).

## Développer

Go (version de `go.mod`) suffit pour ce jalon :

```sh
go test ./...
go run ./cmd/mosaune            # http://127.0.0.1:47841/, données dans ./data
```

Une construction locale affiche la version `dev`. Seule la CI donne un numéro, à partir de l’étiquette Git `vX.Y.Z`. Le script `scripts/test-image.sh` démarre les images comme sur le NAS : racine en lecture seule, aucun privilège, volume propre. Il est utilisé par la CI.

## Architecture

- **Noyau.** Au premier jalon, il sert une page web et expose sa version. Il accueillera ensuite les extensions. Les responsabilités communes entrent dans le noyau lorsqu’un parcours concret en a besoin.
- **Films.** Une seule extension possède sa rubrique, les règles de classement, l’indexation des films et leurs fiches. Ces éléments peuvent vivre dans plusieurs fichiers du paquet. Un contributeur peut modifier Films ou fournir une autre extension qui la remplace.
- **Fournisseurs.** TMDB est une extension indépendante. Une collection locale reste consultable quand il est absent ou désactivé.
- **Lecture.** Films et Séries partageront un lecteur vidéo, livré avec la première famille qui en a besoin. Musique apportera le lecteur audio. Les lecteurs seront remplaçables et leur apparence suivra le thème.
- **Interface.** Les premiers écrans servent à tester les parcours. La direction visuelle sera définie à partir de maquettes Figma. Les règles de classement et de lecture doivent rester utilisables quand la présentation change.

Les interfaces entre paquets se dessinent à partir de leur premier usage. Une fonction interne devient un point d’extension lorsqu’il existe une raison concrète de la partager ou de la remplacer. Le [prototype précédent](https://github.com/car-lito/mosaune) sert de référence pour les comportements, les tests et le code réutilisable. La compatibilité avec ses paquets, sa base et ses anciennes routes ne fait pas partie des critères de cette nouvelle installation. Pour TMDB, par exemple, on peut reprendre la logique de recherche et adapter le paquet au nouveau noyau.

## Premières livraisons

| Jalon | Preuve attendue |
| --- | --- |
| 1 · Noyau vide et mise à jour | Une installation de test neuve affiche sa version. Après les vérifications GitHub, une deuxième image est publiée sous un nouveau numéro ; l’instance l’adopte quand ce numéro est saisi dans CasaOS. La page affiche la nouvelle version. Un retour à la première image est essayé. |
| 2 · Films | Depuis l’installation vide, installer Films fait apparaître sa rubrique. Un dossier d’essai monté en lecture seule fournit un film visible. Retirer Films puis redémarrer laisse un noyau utilisable. Le noyau n’a besoin d’aucune règle particulière aux films. |
| 3 · Première lecture | Ouvrir la fiche du film local et lire un fichier dans un format pris en charge par le navigateur, via le lecteur vidéo séparé. Avec une clé disponible, activer TMDB enrichit la fiche. La lecture locale fonctionne aussi sans fournisseur. |

## Développement et essai sur NAS

Le développement se fait sur PC et la vérification automatisée sur GitHub. La CI construit l’image Linux ARM64 (et amd64) et la publie après réussite des contrôles. Chaque version porte un numéro fixe, jamais remplacé : `ghcr.io/car-lito/mosaune-next:X.Y.Z`. Le NAS se met à jour à la demande : on change ce numéro dans les paramètres de l’application CasaOS. Le retour arrière se fait de la même façon. Aucun service de mise à jour n’est intégré à Mosaune. Voir le [guide de l’instance d’essai](deploy/README.md).

L’instance d’essai sur NAS dispose de son propre port et de son propre volume de données. Le premier jalon se teste sans média. Le deuxième utilise un petit dossier d’essai monté en lecture seule. La compilation et les suites de tests tournent hors du NAS.

La première décision d’architecture se prend sur le jalon Films. Si installer ou retirer cette extension oblige à écrire des règles de cinéma dans le noyau, revoir la frontière avant de développer Séries ou Musique.
