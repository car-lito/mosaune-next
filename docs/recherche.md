# Index, recherche et notifications

Le noyau tient l’**index** de ce que le serveur possède et la **recherche**. Il ne connaît ni les films, ni les séries, ni la musique : chaque extension publie ses éléments, et les sources en ligne (TMDB) ajoutent leurs résultats. Une future rubrique Séries ou Musique n’aura qu’à publier les siens.

## Index (`extension.Catalog`)

- Une extension reçoit `Env.Catalog` au démarrage. `Publish(items)` remplace **tous** ses éléments d’un coup ; Films le fait après chaque indexation et après chaque modification d’un film.
- Un élément (`extension.Item`) a un identifiant stable dans l’extension, un type (`film`…), un titre, une année facultative, d’autres titres à chercher aussi (titre lu dans le dossier quand l’utilisateur l’a changé) et l’adresse de sa page.
- Un élément au nom ou à l’adresse invalide, sans titre, ou en double, est ignoré.
- Retirer une extension retire ses éléments de l’index au même moment que ses pages ; un appel tardif de l’extension qui s’arrête ne change plus rien.
- Les autres extensions lisent l’index avec `Services.Library(type)` et `Services.Entry(référence)`. La référence d’un élément est `<extension>/<identifiant>` (par exemple `films/3da9fb483f342150`).
- **Images** : une extension qui implémente `extension.Illustrator` donne l’image d’un élément (TMDB : l’affiche du film). `Services.Image(référence)` la demande ; Films s’en sert pour sa liste, la recherche pour ses résultats. Seuls des chemins de ce serveur sont acceptés.
- **Version et engagement** : chaque élément porte une `Version`, qui change avec son titre, son année, ses autres titres ou sa page. Elle reste la même tant que l’élément reste dans l’index, même republié à l’identique. Un élément qui quitte l’index puis revient, y compris par une réinstallation de son extension ou un redémarrage du serveur, reçoit une nouvelle version : une écriture préparée avant son départ est refusée. Une extension qui écrit une donnée décidée à partir d’un élément passe par `Services.CommitEntry(référence, version, écriture)`. L’écriture n’a lieu que si l’élément n’a pas changé, et l’index ne peut pas changer pendant qu’elle se fait. Elle doit rester courte, sans appel réseau ni appel aux `Services`.
- L’index vit en mémoire et se reconstruit au démarrage, à partir de ce que publient les extensions.

## Recherche

- **Ouvrir** : bouton « Rechercher » en haut de la barre latérale (une loupe quand la barre est réduite ou sur téléphone), touche `/` ou Ctrl+K. Un panneau s’ouvre en haut de l’écran ; Échap ou un clic à côté le ferme.
- **En direct** : les résultats arrivent pendant la frappe (après un court temps d’arrêt) : la bibliothèque d’abord, puis chaque source en ligne (« Sur TMDB »), chaque résultat avec son affiche quand elle est connue. Flèches haut et bas pour choisir, Entrée pour ouvrir. Entrée sans choix, ou « Voir tous les résultats », mène à la page `/recherche`. Dès qu’on tape ou change un filtre, les résultats encore affichés sont périmés : ils ne peuvent plus être choisis au clavier, et Entrée mène à la recherche du texte actuel. Seule la dernière demande s’affiche : une réponse arrivée en retard, réussie ou en erreur, est ignorée. L’onglet Correspondance de TMDB suit la même règle.
- **Filtre** : le bouton à droite du champ ouvre un petit menu « Rechercher dans » : les types de la bibliothèque (Films…), les sources en ligne (TMDB), et les années. Lancée depuis une rubrique qui déclare un type (`Section.Lists`), la recherche ne coche que ce type ; ailleurs tout est coché.
- **Sources en ligne** (`extension.Searcher`) : le noyau les interroge en même temps et n’attend pas plus de 5 secondes, même si une source ignore l’annulation. Chaque source a sa place réservée avant les appels. Une réponse arrivée après le délai, ou après l’annulation, est écartée, même réussie. Une source qui échoue est signalée à sa place, sans bloquer les autres. Seules les extensions qui participent sont retenues pendant l’appel : le retrait d’une autre extension n’attend pas, et le retrait d’une source attend la fin de son appel avant d’effacer ses données. Les illustrateurs reçoivent le contexte de la requête et sont consultés l’un après l’autre jusqu’à une image. Chacun n’est retenu que pendant son propre appel : le retrait d’un illustrateur qui n’est pas en train d’être consulté n’attend pas, et un illustrateur retiré entre deux appels est sauté. Le noyau vérifie ce que déclare une source avant toute page ou réponse JSON, en lisant les adresses comme un navigateur :
  - un chemin local commence par une seule `/`, sans schéma, hôte, partie utilisateur, fragment, segment `.` ou `..`, barre oblique inverse, espace, guillemet, `<`, `>` ni caractère de contrôle (tabulation et saut de ligne compris) ; il est rendu sous forme normalisée (caractères non ASCII encodés) ;
  - un lien externe doit être marqué `External`, en `https`, avec un nom d’hôte valide et sans partie utilisateur ; il s’ouvre dans un nouvel onglet ;
  - le titre est obligatoire, sans caractère de contrôle, et limité à 300 caractères ; une adresse ne dépasse pas 2 048 caractères ;
  - un résultat dont le titre ou l’adresse est refusé disparaît ; une image refusée est seulement omise, le résultat reste ; une année hors limites devient inconnue.
  Les illustrations suivent la même règle des chemins locaux : une image refusée fait consulter l’illustrateur suivant. Les adresses des éléments publiés dans l’index sont vérifiées de la même façon.
- Chaque mot tapé doit commencer un mot du titre (ou d’un autre titre), sans tenir compte de la casse, des accents ni de la ponctuation. Le titre exact passe d’abord, puis les titres qui commencent par les mots tapés.
- Une valeur inutilisable (année hors 1870–2200, type ou source inconnus) est ignorée **et signalée** par une notification.
- Adresses : `GET /recherche` (page) et `GET /api/recherche` (panneau, JSON). Paramètres : `q`, `type` et `source` répétés, `de`, `a`, `tri`, et `filtres=1` quand les cases décochées comptent.

## Notifications (`/noyau/notifications.js`)

- Petite bulle en haut au centre, un peu transparente, qui disparaît après 5 secondes (9 pour une erreur). Une barre fine montre le temps restant.
- Survolée, ou sélectionnée au clavier, elle reste. La croix la ferme tout de suite. Un clic sur le texte le copie dans le presse-papiers (« Copié »).
- Un texte très long est coupé à quatre lignes ; il se déroule au survol (un tiers de l’écran au plus) et la copie le reprend en entier. Quatre bulles au plus à la fois.
- Depuis le serveur : un élément `data-mosaune-notification="info|erreur"` devient une bulle ; `data-mosaune-retirer="etat"` retire ce paramètre de l’adresse, pour qu’un rechargement ne remontre rien. Sans script, l’élément reste affiché dans la page.
- Depuis un script : `document.dispatchEvent(new CustomEvent("mosaune:notifier", { detail: { texte, type } }))`.
