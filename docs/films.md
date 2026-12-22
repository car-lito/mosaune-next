# Accueil Films

La rubrique Films est découpée en pages, chacune à son adresse. L’accueil général de Mosaune, qui réunira toutes les bibliothèques, est un autre chantier.

| Page | Adresse | Version |
|---|---|---|
| Découvrir (par défaut) | `/x/films/` | 0.15.0 |
| Bibliothèque | `/x/films/bibliotheque` | 0.15.0 |
| Collections | `/x/films/collections` | 0.16.0 |
| Catégories | `/x/films/categories` | 0.16.0 |

Un onglet n’apparaît qu’avec son contenu.

## Lots

1. **0.15.0** : navigation, Découvrir et ses premières rangées, Bibliothèque triée et filtrée, dates d’ajout.
2. **0.16.0** : Collections (saga par identifiant, affiche, fond, description, films manquants) et Catégories (genres, décennies, années, acteurs, réalisateurs, pays, studios), qui ouvrent la Bibliothèque filtrée. À prévoir : pays, studios et identifiant de collection dans `Facts`, un appel TMDB par collection gardé en cache, donc un nouveau format du cache des fiches.
3. **0.17.0** : rangées à afficher, masquer et ordonner, disposition initiale, recommandations plus riches. À prévoir : un fichier de préférences avec révision. Chaque rangée a déjà un nom stable (`rowKinds`).

## Découvrir

Les règles sont dans `extensions/films/discover.go`, une ligne par type de rangée : ajouts, sorties des deux dernières années, mieux notés (7 sur 10 et 50 votes au moins), un réalisateur, jusqu’à trois genres, un acteur, une sélection au hasard, puis des films hors de la bibliothèque.

- Une rangée demande au moins 4 films, dont la moitié absents des rangées du dessus. Sinon, elle est masquée. Trois films ne donnent donc qu’une rangée.
- La longueur des rangées suit la taille de la bibliothèque, de 8 à 20 films.
- Ce qui varie change une fois par jour : au retour d’une fiche, la page est la même.
- Sans source de fiches, restent les ajouts, les sorties (à l’année du dossier) et la sélection au hasard.

## Trois dates distinctes

- **Ajout** : premier passage où Mosaune a vu le film, gardé dans `ajouts.json`. Un fichier déplacé ou renommé garde sa date (même taille et même date de fichier, sans ambiguïté). Un disque absent un temps ne perd rien.
- **Fichier** : date de modification. Elle départage seulement les films ajoutés ensemble.
- **Sortie** : date de la source si elle est dans l’année affichée, sinon l’année du dossier ou celle choisie par l’utilisateur.

Les films présents avant la 0.15.0 ont une date d’ajout inconnue : elle n’est pas inventée. Tant qu’il y a moins de 4 ajouts datés, la première rangée s’appelle « Fichiers les plus récents ».

## Bibliothèque

Tri (titre, ajout, sortie, note, durée), ordre, taille des affiches et filtres (genre, décennie, année, acteur, réalisateur, collection) sont dans l’adresse. Une valeur inconnue passe en dernier dans les deux ordres. Chaque choix indique le nombre de films qu’il donnerait avec les autres filtres. Les listes d’acteurs et de réalisateurs proposent les 150 plus présents.

Tri, ordre et taille sont gardés par ce navigateur (cookie `mosaune-films-affichage`, limité à Films) quand ils sont choisis dans la page, pas quand on suit un lien. Les films arrivent par 120.

## Contrat avec la source

`extension.Informer` : `Facts` (date de sortie, durée, note, genres, collection, réalisation, acteurs) et `Suggest` (éléments hors de la bibliothèque). Films les demande au noyau par `Services.Facts` et `Services.Suggest`, sans connaître la source. La source répond de ce qu’elle garde déjà, sans appel réseau.

TMDB tient pour cela `resume-films.json`, un résumé des fiches enregistrées. Il évite de relire des milliers de fichiers. Il ne contient rien d’unique : absent ou illisible, il est refait depuis les fiches ; une fiche écrite après lui est relue.
