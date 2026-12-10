# Mosaune

Mosaune est un serveur multimédia personnel pour NAS. On installe les fonctions dont on a besoin. Une installation neuve ouvre une page d’accueil même si aucune famille de médias n’est installée.

Ce dépôt démarre le nouveau noyau. Il contient pour l’instant le cadrage du projet. Les jalons ci-dessous décrivent les premières livraisons attendues.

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
| 1 · Noyau vide et mise à jour | Une installation de test neuve affiche sa version. Après les vérifications GitHub, une deuxième image publiée sur le canal de test est adoptée automatiquement par cette instance. La page affiche la nouvelle version. Un retour à la première image est essayé. |
| 2 · Films | Depuis l’installation vide, installer Films fait apparaître sa rubrique. Un dossier d’essai monté en lecture seule fournit un film visible. Retirer Films puis redémarrer laisse un noyau utilisable. Le noyau n’a besoin d’aucune règle particulière aux films. |
| 3 · Première lecture | Ouvrir la fiche du film local et lire un fichier dans un format pris en charge par le navigateur, via le lecteur vidéo séparé. Avec une clé disponible, activer TMDB enrichit la fiche. La lecture locale fonctionne aussi sans fournisseur. |

## Développement et essai sur NAS

Le développement se fait sur PC et la vérification automatisée sur GitHub. Le canal de test distribue une image Linux ARM64 construite par la CI après réussite des contrôles. Chaque publication doit pouvoir être identifiée et la version précédente retrouvée. Le mécanisme de mise à jour devra être choisi et essayé avec CasaOS 0.4.15.

L’instance d’essai sur NAS dispose de son propre port et de son propre volume de données. Le premier jalon se teste sans média. Le deuxième utilise un petit dossier d’essai monté en lecture seule. La compilation et les suites de tests tournent hors du NAS.

La première décision d’architecture se prend sur le jalon Films. Si installer ou retirer cette extension oblige à écrire des règles de cinéma dans le noyau, revoir la frontière avant de développer Séries ou Musique.
