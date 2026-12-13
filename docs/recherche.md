# Index et recherche

Le noyau tient l’**index** de ce que le serveur possède. Il ne connaît ni les films, ni les séries, ni la musique : chaque extension y publie ses propres éléments, et la recherche du noyau les lit tous. Une future rubrique Séries ou Musique n’aura qu’à publier les siens.

## Index (`extension.Catalog`)

- Une extension reçoit `Env.Catalog` au démarrage. `Publish(items)` remplace **tous** ses éléments d’un coup ; Films le fait après chaque indexation et après chaque modification d’un film.
- Un élément (`extension.Item`) a un identifiant stable dans l’extension, un type (`film`…), un titre, une année facultative, d’autres titres à chercher aussi (titre lu dans le dossier quand l’utilisateur l’a changé) et l’adresse de sa page.
- Un élément au nom ou à l’adresse invalide, sans titre, ou en double, est ignoré.
- Retirer une extension retire ses éléments de l’index au même moment que ses pages ; un appel tardif de l’extension qui s’arrête ne change plus rien.
- Les autres extensions lisent l’index avec `Services.Library(type)` et `Services.Entry(référence)`. La référence d’un élément est `<extension>/<identifiant>` (par exemple `films/3da9fb483f342150`). TMDB s’en sert pour savoir quels films suggérés sont dans la bibliothèque.
- L’index vit en mémoire et se reconstruit au démarrage, à partir de ce que publient les extensions : il n’a pas de fichier à lui.

## Recherche (`/recherche`)

- Le champ est en haut de la barre latérale. Barre réduite : une icône qui mène à la page de recherche. Sur téléphone : une ligne sous la barre du haut.
- **Filtre automatique** : lancée depuis une rubrique qui déclare un type (`Section.Lists`, par exemple Films), la recherche se limite à ce type. Le champ l’annonce (« Rechercher dans Films »).
- **Filtres manuels** : sur la page de résultats, chaque filtre actif est une pastille qu’on retire d’un clic ; le bouton « + Filtre » ouvre une fenêtre pour choisir le type, les années (de, à) et le tri (pertinence, titre, plus récents, plus anciens).
- Chaque mot tapé doit commencer un mot du titre (ou d’un autre titre), sans tenir compte de la casse, des accents ni de la ponctuation. En pertinence, le titre exact passe d’abord, puis les titres qui commencent par les mots tapés.
- Une valeur inutilisable (année hors 1870–2200, tri inconnu, type qu’aucune rubrique ne liste) est ignorée **et signalée** sur la page.
- 500 résultats au plus sont affichés ; le nombre total est indiqué.

## Pas encore fait

- Images dans les résultats (jaquettes teintées pour l’instant, comme la liste des films).
- Résultats hors bibliothèque (par exemple TMDB) et filtres par genre, qui demandent que la source des fiches enrichisse l’index.
