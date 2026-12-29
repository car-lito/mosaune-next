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
2. **0.15.1** : menus déroulants de Mosaune, quatre modes d’affichage dont la liste, Découvrir sans liens « Tout voir ».
3. **0.15.2** : Découvrir enrichi (cinéma, saisons, redécouverte), [règles](decouvrir-enrichi.md).
4. **0.15.3** : navigation continue, écran de chargement, fuseau horaire.
5. **0.16.0**, par lots : [filmographies](tmdb.md#filmographie) (fait) ; [paramètres](parametres.md) (fait) ; [données gardées au retrait](parametres.md#retirer-une-extension) (fait) ; [collections automatiques](#collections) (fait, à relire) ; collections manuelles ; Catégories (genres, décennies, années, acteurs, réalisateurs, pays, studios), qui ouvrent la Bibliothèque filtrée. Pays et studios sont déjà dans `Facts` (0.15.2).
5. **0.17.0** : rangées à afficher, masquer et ordonner, disposition initiale, recommandations plus riches. À prévoir : un fichier de préférences avec révision. Chaque rangée a déjà un nom stable (`rowKinds`).

## Découvrir

L’ordre des rangées est dans `extensions/films/discover.go` ; les saisons dans `seasons.go`, la redécouverte dans `rediscover.go`, le cinéma et les films hors de la bibliothèque dans `cinema.go`, ce qui dépend de la date dans `period.go`. Règles détaillées : [decouvrir-enrichi.md](decouvrir-enrichi.md).

- Une rangée demande au moins 4 films, dont la moitié absents des rangées du dessus. Sinon, elle est masquée. Trois films ne donnent donc qu’une rangée de la bibliothèque ; les rangées de cinéma s’y ajoutent avec TMDB.
- La longueur des rangées suit la taille de la bibliothèque, de 8 à 20 films.
- Ce qui varie change une fois par jour ou par semaine : au retour d’une fiche, la page est la même.
- Une rangée n’a pas de lien vers une liste complète : trier et filtrer se fait dans la Bibliothèque.
- Sans source de fiches, restent les ajouts, les sorties et une décennie (à l’année du dossier), et la sélection au hasard.

## Trois dates distinctes

- **Ajout** : premier passage où Mosaune a vu le film, gardé dans `ajouts.json`. Un fichier déplacé ou renommé garde sa date (même taille et même date de fichier, si un seul fichier disparu et un seul nouveau correspondent ; sinon, c’est un ajout). Un disque absent un temps ne perd rien. Une écriture échouée est retentée au passage suivant.
- **Fichier** : date de modification. Elle a son propre tri, et départage les films ajoutés ensemble ou sans date d’ajout connue.
- **Sortie** : date de la source si elle est dans l’année affichée, sinon l’année du dossier ou celle choisie par l’utilisateur.

Les films présents avant la 0.15.0 ont une date d’ajout inconnue : elle n’est pas inventée. Tant qu’il y a moins de 4 ajouts datés, la première rangée s’appelle « Fichiers les plus récents » et suit seulement la date des fichiers.

## Bibliothèque

Tri (titre, ajout, fichier, sortie, note, durée), ordre, mode d’affichage et filtres (genre, décennie, année, acteur, réalisateur, collection) sont dans l’adresse. Une valeur inconnue passe en dernier dans les deux ordres. Chaque choix indique le nombre de films qu’il donnerait avec les autres filtres. Les listes d’acteurs et de réalisateurs proposent les 150 plus présents.

Quatre modes (`taille` dans l’adresse) : petites, moyennes et grandes affiches, et `liste`, une ligne par film avec miniature, titre, année, durée, trois genres au plus et note quand ils sont connus. Seule la liste envoie ces détails. Sur un écran étroit, ils passent sous le titre.

Tri, ordre et mode sont gardés par ce navigateur (cookie `mosaune-films-affichage`, limité à Films) quand ils sont choisis dans la page, pas quand on suit un lien. Les films arrivent par 120. Si le classement change entre deux chargements (titre modifié, note reçue), la liste affichée est reprise en entier, sans doublon ni film oublié.

Le filtre Collection porte l’identifiant de la source (`tmdb:123`). Un nom, venu d’une adresse d’avant la 0.16.0, est encore compris ; si deux collections le portent, la première dans l’ordre des titres est prise.

## Collections

Code : `collections.go` (pages) et `hidden.go` (choix). Une seule structure, `collection`, servira aussi aux collections manuelles : grille, page et cartes ne savent pas d’où elle vient. Adresses `collections/auto/<identifiant>` pour les automatiques ; `collections/<id>` est réservé aux manuelles.

- **Films d’une saga** : ceux que la source liste, plus ceux de la bibliothèque que leur fiche y rattache. Deux fichiers du même film comptent une fois.
- **Présent** seulement avec une correspondance établie. **À vérifier** : un film de la bibliothèque porte ce titre sans être associé, qu’il reste à chercher ou que la recherche n’ait rien trouvé ; il n’est relié à rien pour autant. **À venir** : date de sortie future. Sans date, le film n’est dit ni absent ni à venir. **Absent** : tous les autres.
- **Total** : films sortis, ou possédés. Il n’est donné que si la source a répondu et que tous ses films sont lisibles. Sinon, seul le nombre de films possédés est écrit.
- **Ordre** : date de sortie, ou année choisie par l’utilisateur ; dates inconnues à la fin.
- **Avant la première réponse, sans clé ou hors ligne** : titre et films possédés seulement.

### Masquer et désactiver

Les choix sont dans les données de **Films** (`collections-auto.json`), pas dans celles de la source : retirer TMDB, sa clé ou son cache n’en perd aucun. Une collection masquée le reste quel que soit le nombre de ses films, même aucun, jusqu’à « Afficher de nouveau » (Paramètres › Films, ou son adresse directe).

- Une révision par collection et une pour l’interrupteur, vérifiées sous le verrou qui couvre l’écriture. Une page périmée est refusée. Un masquage en cours est refusé aussi si l’interrupteur a changé entre-temps, même remis dans le même état.
- Le formulaire envoie l’état voulu, pas « l’inverse » : envoyé deux fois, il ne change pas deux fois. Le nom gardé vient du serveur.
- **Fichier illisible** : jamais écrasé. Les collections automatiques et leurs demandes sont suspendues, avec un message, car une collection masquée pourrait sinon réapparaître.

## Contrat avec la source

`extension.Collector` : `Collections` (résumés, pour les identifiants demandés) et `Collection` (une, avec description et fond), sans réseau. Le noyau n’interroge une source que sur ses propres identifiants, vérifie titres, adresses et présence ; un film refusé rend la collection incomplète (`Complete`), donc sans total. `extension.CollectionOwner` : l’extension propriétaire dit par `CollectionWanted` si une collection est utile. La source consulte `Services.CollectionWanted` avant **chaque** demande, et de nouveau juste avant l’envoi ; sans propriétaire, la réponse est non.

`extension.Lister` : `Lists`, les listes de cinéma que la source garde déjà, demandées par `Services.Lists`. `Generation` change quand une liste montrée doit disparaître aussitôt (autre région, autre clé). Chaque film d’une liste garde son titre et sa page extérieure ; `Local` donne la page du film du serveur au moment de la réponse. Films n’ouvre ce lien que si l’identifiant actuel du fichier ne le contredit pas. Les saisons lisent des thèmes communs (`Facts.Themes`), pas les mots-clés ni les numéros d’une source.

`extension.Informer` : `Facts` (date de sortie, durée, note, genres, collection, réalisation, acteurs) et `Suggest` (éléments hors de la bibliothèque). Films les demande au noyau par `Services.Facts` et `Services.Suggest`, sans connaître la source. La source répond de ce qu’elle garde déjà, sans appel réseau.

TMDB tient pour cela `resume-films.json`, un résumé des fiches enregistrées. Il évite de relire des milliers de fichiers. Il ne contient rien d’unique : absent ou illisible, il est refait depuis les fiches ; une fiche écrite après lui est relue. Une réponse plus ancienne que celle déjà connue ne remplace rien, ni en mémoire ni dans le cache.

Une personne créditée sous plusieurs noms a un seul nom dans les filtres et les rangées : celui de la fiche la plus récente, comme dans la recherche, ou celui choisi par l’utilisateur.
