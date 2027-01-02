# Accueil Films

La rubrique Films est découpée en pages, chacune à son adresse. L’accueil général de Mosaune, qui réunira toutes les bibliothèques, est un autre chantier.

| Page | Adresse | Version |
|---|---|---|
| Découvrir (par défaut) | `/x/films/` | 0.15.0 |
| Bibliothèque | `/x/films/bibliotheque` | 0.15.0 |
| Collections | `/x/films/collections` | 0.16.0 |
| Catégories | `/x/films/categories` | 0.16.0 |

Un onglet n’apparaît qu’avec son contenu. Collections est là dès le premier film, puisqu’on peut y créer la sienne.

## Lots

1. **0.15.0** : navigation, Découvrir et ses premières rangées, Bibliothèque triée et filtrée, dates d’ajout.
2. **0.15.1** : menus déroulants de Mosaune, quatre modes d’affichage dont la liste, Découvrir sans liens « Tout voir ».
3. **0.15.2** : Découvrir enrichi (cinéma, saisons, redécouverte), [règles](decouvrir-enrichi.md).
4. **0.15.3** : navigation continue, écran de chargement, fuseau horaire.
5. **0.16.0**, par lots : [filmographies](tmdb.md#filmographie) (fait) ; [paramètres](parametres.md) (fait) ; [données gardées au retrait](parametres.md#retirer-une-extension) (fait) ; [collections automatiques](#collections) (fait) ; [collections manuelles](#collections-manuelles) (fait) ; [catégories](#catégories) (fait).
6. **0.17.0** : rangées à afficher, masquer et ordonner, disposition initiale, recommandations plus riches. À prévoir : un fichier de préférences avec révision. Chaque rangée a déjà un nom stable (`rowKinds`).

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

Tri (titre, ajout, fichier, sortie, note, durée), ordre, mode d’affichage et filtres (genre, décennie, année, acteur, réalisateur, pays, studio, collection) sont dans l’adresse. Une valeur inconnue passe en dernier dans les deux ordres. Chaque choix indique le nombre de films qu’il donnerait avec les autres filtres. Les listes d’acteurs, de réalisateurs et de studios proposent les 150 plus présents.

Quatre modes (`taille` dans l’adresse) : petites, moyennes et grandes affiches, et `liste`, une ligne par film avec miniature, titre, année, durée, trois genres au plus et note quand ils sont connus. Seule la liste envoie ces détails. Sur un écran étroit, ils passent sous le titre.

Tri, ordre et mode sont gardés par ce navigateur (cookie `mosaune-films-affichage`, limité à Films) quand ils sont choisis dans la page, pas quand on suit un lien. Les films arrivent par 120. Si le classement change entre deux chargements (titre modifié, note reçue), la liste affichée est reprise en entier, sans doublon ni film oublié.

Le filtre Collection porte l’identifiant de la source (`tmdb:123`). Un nom, venu d’une adresse d’avant la 0.16.0, est encore compris ; si deux collections le portent, la première dans l’ordre des titres est prise. Une collection de l’utilisateur s’écrit `manuelle:<id>`.

## Catégories

Code : `categories.go`. Genres, décennies, années et pays. Une catégorie est un choix d’un filtre de la Bibliothèque (`dimensions`) : les deux comptent toujours les mêmes films. Acteurs, réalisateurs et studios n’y sont pas : la recherche et les filtres de la Bibliothèque les donnent.

- **Présentation** : les plus présents d’abord ; les plus récentes pour les périodes. Les pays montrent les 8 premiers ; au-delà, `categories?par=pays` donne tout, avec recherche et ordre alphabétique. Une carte déjà affichée est corrigée au chargement de la suite si son nom ou son nombre a changé.
- **Page d’une catégorie** : `categories?<filtre>=<valeur>` (`genre`, `decennie`, `annee`, `pays`). Titre, nombre de films et grille, par titre et par 120 ; ni tri, ni filtre. Les affiches ont la taille choisie dans la Bibliothèque ; le mode Liste y donne la taille moyenne. Une catégorie qui n’a plus de film le dit.
- **Images** : les affiches des films les plus votés, celles de la Bibliothèque ; rien de plus n’est demandé à la source pour elles. Un film n’illustre deux catégories de la page que faute d’autre.
- **Sans source de fiches** : décennies et années seulement, d’après les dossiers. Un critère sans valeur n’est pas montré, ni l’onglet s’il n’y en a aucun.
- **Coût** : calculées à chaque affichage depuis l’index et `Facts`, déjà en mémoire. Aucun fichier de plus.

## Collections

Code : `collections.go` (pages), `hidden.go` (masquer, désactiver), `collection_display.go` (films absents, fichier des choix) et `collection_custom.go` (textes et images). Une seule structure, `collection`, sert aussi aux [manuelles](#collections-manuelles) : même grille, même page, mêmes cartes. Adresses `collections/auto/<identifiant>` pour les automatiques, `collections/<id>` pour les manuelles.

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

### Films absents

« Masquer les absents (3) », sur la page d’une collection automatique, retire les films **Absent** de la grille ; « Afficher les absents (3) » les remet. Présents, à vérifier, à venir et sans date restent, et les nombres sous le titre ne changent pas. Sans film absent, pas de bouton ; le choix est gardé.

- **Un choix par collection**, commun à tous les appareils, dans `collections-affichage.json`, par identifiant qualifié (`tmdb:123`) sous `shared`. Des choix par compte se rangeront à côté. Le fichier est à part de `collections-auto.json`, qu’une version antérieure réécrit en entier : un retour arrière ne perd donc rien.
- **Révision** propre à ce choix, vérifiée sous le verrou qui couvre l’écriture ; le formulaire envoie l’état voulu. Demander l’état déjà en place n’écrit rien. Refusé si la collection est masquée entre-temps.
- **Fichier illisible** : jamais écrasé. Les collections sont montrées telles que la source les donne, avec tous leurs films ; Paramètres › Films le dit. Un bloc présent doit être complet : `absent` sans `hidden` vrai ou faux rend le fichier illisible.
- **Sur place** : la page garde ses éléments, sa position et le lecteur. Les cartes masquées ne sont pas envoyées, donc leurs affiches ne sont pas demandées.

### Personnaliser une collection automatique

« Modifier », sur sa page, ouvre une fenêtre à quatre onglets : Général (titre, titre pour le tri, description), Affiche, Fond et Visibilité. Chaque onglet s’enregistre seul ; la saisie des autres reste, et la fenêtre aussi.

- **Seul ce qui a changé est gardé**, dans `collections-affichage.json`, à côté des films absents : `texts`, `poster` et `backdrop`, chacun avec sa révision. Une écriture garde les autres blocs. Le reste suit la source, y compris ses corrections.
- **Description** : absente du fichier, elle suit la source ; `""`, l’utilisateur n’en veut aucune. Remettre le texte de la source la fait suivre de nouveau. « Revenir aux textes de TMDB » le fait pour les trois.
- **Titre choisi** : partout, y compris les filtres, le tri, les collections masquées et la fiche d’un film, écrite par TMDB (`Services.CollectionTitle`). Les adresses par ancien nom restent comprises.
- **Choix gardés** : une description vidée reste vide, même si la source n’en avait pas et en ajoute une ensuite. Un titre pour le tri reste celui choisi, même égal au titre. Le titre ou la description de la source, retapés, la suivent de nouveau. Si la source ne répond pas, « À l’origine » donne le titre reçu avec les films, jamais celui de l’utilisateur.
- **Image pas encore enregistrée** : elle garde son aperçu, son avertissement et sa révision pendant que les textes ou l’autre image sont enregistrés. Si l’image en place a changé ailleurs, « Utiliser cette image » est refusé (409) et l’image de l’autre reste ; la fenêtre montre les deux et propose de garder l’actuelle ou de la remplacer. Cette confirmation ne vaut que pour l’image montrée.
- **Images** : « Automatique (TMDB) » suit la source. Une image proposée par la source (vérifiée dans sa liste à l’enregistrement), celle d’un film présent ou un fichier est un choix : il ne change plus tout seul. Un film déplacé est suivi.
- **Image indisponible** : l’automatique la remplace et la fenêtre le dit ; le choix reste. Elle revient avec le film, la source ou le réseau.
- **Fichiers envoyés** : mêmes règles que ceux des [manuelles](#images-envoyées), dans `collections-auto/images/`, un dossier que la 0.16.1 ne nettoie pas. Rien n’y est effacé si `collections-affichage.json` est illisible.
- **Coût** : aucune demande de plus pour montrer une collection. La liste des images se charge à l’ouverture de l’onglet ([TMDB](tmdb.md#sagas)).

### Tout lire

« Tout lire », sur la page d’une collection automatique ou manuelle, lit ses films à la suite dans la [file du lecteur](lecteur.md#file-de-lecture). Code : `queue.go`. Adresses `collections/<id>/file` et `collections/auto/<identifiant>/file`.

- **Films pris** : ceux de la bibliothèque, dans l’ordre de la page, ordre choisi compris. Ni absent, ni à venir, ni à vérifier, ni introuvable. Masquer les absents ne change rien.
- **Pas de bouton** sans film à lire, ou sans lecteur qui fournit `file-lecture`.
- **Calculée au clic**, par le même code que la page : une modification faite depuis l’affichage compte. Collection supprimée, masquée ou désactivée entre-temps : 404, et c’est dit. Plus aucun film : liste vide, et c’est dit.
- **Une file lancée ne change plus.** L’adresse du bouton porte une empreinte des films et de leur ordre : si la liste a changé, la page propose « Tout lire », et non la pause de l’ancienne.
- **Coût** : une demande, au clic. Aucun fichier n’est ouvert. La source n’est interrogée que sur ce qu’elle garde en mémoire (`Services.Collections`).

## Collections manuelles

Code : `manual.go` (données), `manual_pages.go` (pages) et `pictures.go` (images envoyées). Elles appartiennent à Films : aucune source ni l’interrupteur des automatiques n’y change rien.

- **Un fichier par collection** (`collections/<id>.json`) : une modification n’écrit que lui, et un fichier illisible, gardé tel quel et signalé, n’empêche pas les autres de servir. Chaque film y a son identifiant, et le titre et l’année qu’il avait, pour le nommer s’il disparaît.
- **Révision** : chaque page porte celle qu’elle montre, vérifiée sous le verrou qui couvre l’écriture. Une page périmée est refusée. Pour les textes, le formulaire renvoie aussi ce qu’il avait reçu (`titre-vu`…) : au refus, un champ laissé tel quel prend la valeur enregistrée, un champ changé des deux côtés montre les deux, et rien n’est écrit avant un nouvel « Enregistrer ». L’identifiant d’une nouvelle collection vient de la page : un formulaire envoyé deux fois n’en crée qu’une.
- **Ce qui attend, ce qui est immédiat** : films (ajout, retrait, ordre) et images sont enregistrés à chaque geste. Titre, titre pour le tri et description attendent « Enregistrer », toujours en vue, qui dit s’il reste quelque chose à enregistrer.
- **Saisie gardée** : ces trois textes survivent à toute navigation dans l’onglet du navigateur ([brouillon](themes.md#saisie-en-cours)). La page revient alors avec une révision à jour : le serveur compare donc aussi chaque texte enregistré à celui que l’utilisateur avait vu (`titre-vu`…), et refuse s’il a changé entre-temps. Revenir au texte vu au départ alors qu’un autre a été enregistré est encore une modification (`titre-repris`…). Sans script, la page demande d’enregistrer d’abord.
- **Films cochés** : ils restent cochés d’une recherche à l’autre, même sans script (200 au plus). « Terminé » les ajoute ; sans script, le bouton s’appelle « Ajouter et terminer ».
- **Ordre** : `films` garde toujours l’ordre choisi ; `byDate` ne change que l’affichage.
- **Limites provisoires** : 500 collections et 1 000 films chacune.

### Film introuvable

Un film sans fichier garde sa place. Le changement d’identifiant d’un fichier déplacé n’est suivi que si un seul fichier a disparu et un seul est arrivé avec cette taille et cette date, si le fichier n’est pas vide et si l’indexation est complète. La comparaison part de la dernière indexation complète, gardée dans `ajouts.json` (`before`) tant que les suivantes ne le sont pas : ce qu’une indexation incomplète laissait croire ne décide de rien, ni pour les collections, ni pour les dates d’ajout. Une date transmise trop tôt à une copie est rendue à l’original ; `seen` garde, jusque-là, la première observation de chaque nouveau film. Sinon, la référence reste, et l’utilisateur désigne le film ; le remplacement vaut pour toutes ses collections.

Un remplacement, automatique ou choisi, touche plusieurs fichiers (`relink.go`). Il est d’abord noté dans `collections/reprise.json`, avec la révision de chaque collection, puis appliqué. Après une erreur ou une coupure, il est terminé au démarrage, à l’indexation ou à la modification suivante. Une collection en attente refuse toute autre modification, sa suppression comprise (409, la saisie est gardée), comme un second choix pour le même film : « Votre choix est enregistré » n’est dit que d’un remplacement noté. Les déplacements suivants s’ajoutent à la note, même si la collection est alors illisible. Une collection illisible sans rien en attente ne les suit pas : le film y sera à retrouver ; la révision notée évite de l’appliquer deux fois. Si la note ne peut pas être écrite, rien ne change.

### Images envoyées

10 Mio, 12 000 points de côté et 128 Mio de mémoire au plus, estimés sur l’en-tête avant de décoder, au plus défavorable (gris avec transparence, PNG entrelacé, JPEG progressif ou à convertir) ; une image à la fois. Le type vient du contenu, jamais du nom. L’image est redressée, réduite (780 × 1170 ou 1920 × 1080) et réécrite dans `collections/images/`, sans les métadonnées. Une image remplacée est effacée ; au démarrage, celles qu’aucune collection n’utilise le sont aussi.

### Mesures

Bibliothèque de 3 000 films, sur un PC de développement, pas sur un Raspberry Pi. Mémoire : ensemble de travail.

| | Aucune | 30 × 50 films | 500 × 1 000 films |
|---|---|---|---|
| Démarrage | 0,24 s | 0,25 s | 1,1 s |
| Mémoire au repos | 26 Mio | 26 Mio | 61 Mio |
| Mémoire après navigation | 48 Mio | 43 Mio | 130 Mio |
| Déplacer un film | — | 2 ms, 4 Kio écrits | 3 ms, 77 Kio écrits |
| Onglet Collections | 1 ms | 1 ms | 65 ms |
| Bibliothèque | 4 ms | 4 ms | 119 ms |
| Page de modification | — | 2 ms, 52 Kio | 13 ms, 918 Kio |

## Contrat avec la source

`extension.Collector` : `Collections` (résumés, pour les identifiants demandés) et `Collection` (une, avec description et fond), sans réseau. Le noyau n’interroge une source que sur ses propres identifiants, vérifie titres, adresses et présence ; un film refusé rend la collection incomplète (`Complete`), donc sans total. `extension.CollectionOwner` : l’extension propriétaire dit par `CollectionWanted` si une collection est utile. La source consulte `Services.CollectionWanted` avant **chaque** demande, et de nouveau juste avant l’envoi ; sans propriétaire, la réponse est non.

Deux ajouts facultatifs. `extension.CollectionIllustrator`, pour la source : `CollectionPictures` donne les images à choisir (elle peut attendre le réseau) et `CollectionPicture` l’adresse de l’une d’elles, de mémoire. `extension.CollectionNamer`, pour le propriétaire : `CollectionTitle`, le titre choisi par l’utilisateur. Une extension qui ne les a pas marche comme avant : aucune image proposée, titre de la source.

`extension.Lister` : `Lists`, les listes de cinéma que la source garde déjà, demandées par `Services.Lists`. `Generation` change quand une liste montrée doit disparaître aussitôt (autre région, autre clé). Chaque film d’une liste garde son titre et sa page extérieure ; `Local` donne la page du film du serveur au moment de la réponse. Films n’ouvre ce lien que si l’identifiant actuel du fichier ne le contredit pas. Les saisons lisent des thèmes communs (`Facts.Themes`), pas les mots-clés ni les numéros d’une source.

`extension.Informer` : `Facts` (date de sortie, durée, note, genres, collection, réalisation, acteurs) et `Suggest` (éléments hors de la bibliothèque). Films les demande au noyau par `Services.Facts` et `Services.Suggest`, sans connaître la source. La source répond de ce qu’elle garde déjà, sans appel réseau.

TMDB tient pour cela `resume-films.json`, un résumé des fiches enregistrées. Il évite de relire des milliers de fichiers. Il ne contient rien d’unique : absent ou illisible, il est refait depuis les fiches ; une fiche écrite après lui est relue. Une réponse plus ancienne que celle déjà connue ne remplace rien, ni en mémoire ni dans le cache.

Une personne créditée sous plusieurs noms a un seul nom dans les filtres et les rangées : celui de la fiche la plus récente, comme dans la recherche, ou celui choisi par l’utilisateur.
