# Découvrir enrichi (0.15.2)

**État : développé, à relire avant publication. Reste à vérifier avec une vraie réponse de TMDB : les mots-clés reçus avec la fiche (`append_to_response`), par le bouton « Vérifier les mots-clés » des réglages TMDB. Sans eux, seule la rangée de Noël manque.** Règles actuelles : [films.md](films.md#découvrir).

But : une page qui change régulièrement et reste intéressante avec peu de films. Elle ne prétend pas connaître les goûts ni ce qui a été vu : aucun « Pour vous », « Parce que vous avez aimé » ou « À revoir » avant les comptes et le suivi de lecture.

## Qui fait quoi

| Partie | Rôle |
|---|---|
| Noyau | Transmet une nouvelle demande, `Services.Lists`, sans connaître TMDB ni les saisons. |
| Films | Choisit, ordonne et nomme les rangées ; calendrier des saisons ; stabilité ; répétitions. |
| TMDB | Demande, garde et renouvelle les listes de cinéma ; dit quels films sont dans la bibliothèque ; réglage de la région. |

Contrat proposé, facultatif et distinct d’`Informer` (une source ancienne continue de fonctionner) :

```go
type Lister interface {
	// Lists gives the lists the source already holds. Never the network.
	Lists(ctx context.Context, kind string) []List
}
type List struct {
	ID         string // "a-l-affiche", "a-venir", "populaires"
	Region     string // "FR", "" when the list has none
	Generation string // changes when a list shown must be dropped at once
	Fetched time.Time // Films leaves out a list too old to be true
	Items   []Result  // in the order of the source, with their release date
}
```

`Result` indique déjà si le film est dans la bibliothèque et où mène son lien. Il faudra y ajouter la date de sortie. `Facts` reçoit mots-clés, pays, studios et collection.

**Identifiants** : ceux de TMDB ne passent pas nus dans le contrat. Chacun est qualifié par sa source (`tmdb:…`) ou remplacé par un terme neutre. Pour les saisons, la source traduit ses mots-clés en thèmes communs (`noel`) : ni Films ni le noyau ne connaissent un numéro de TMDB, et une autre source peut donner les mêmes thèmes.

## Sources de données

| Rangée | Source | Renouvellement |
|---|---|---|
| Au cinéma | TMDB `discover/movie` : `region`, `with_release_type=3\|2`, sortie dans les 45 derniers jours | 24 h |
| Prochainement | même appel, sortie de demain à 60 jours | 24 h |
| Populaires en ce moment | TMDB `movie/popular` | 24 h |
| Saisons, redécouverte | fiches déjà enregistrées (`Facts`) | aucun appel |

- **`discover` plutôt que `now_playing` et `upcoming`** : TMDB décrit ces deux services comme un `discover` tout prêt, dont il choisit les dates. L’appel direct fixe la période et la région.
- **Dates de la région** : sans date connue pour le pays, TMDB peut revenir à la date de sortie d’origine. Un film dont la date reçue sort de la période est écarté.
- **`3\|2` et non `2\|3`** : TMDB donne la date du premier type écrit ; celle de la sortie nationale est plus utile que celle d’une sortie limitée.
- **Région** : réglage de la page TMDB, code de pays à deux lettres (ISO 3166-1). « Automatique », par défaut depuis la 0.15.3, suit le fuseau horaire du serveur (`TZ`) : Europe/Brussels donne la Belgique, Europe/Zurich la Suisse. La correspondance vient d’une table des fuseaux, jamais du décalage horaire. Sans pays connu (UTC, CET) ou proposé : France. Un pays choisi reste prioritaire, redémarrage et mise à jour compris ; choisi avec la 0.15.2, il compte comme tel. Formulaire habituel : champ déclaré, valeur inconnue refusée, révision vérifiée. Changer de région écarte les listes de l’ancienne.
- **Mots-clés** : ils servent à reconnaître un film de Noël, que ni le genre ni le titre ne donnent sûrement. À demander avec la fiche (`append_to_response`), sans appel de plus par film. **À vérifier avec une vraie réponse avant de coder** : la documentation lue ne nomme pas ce cas. Aucun appel supplémentaire systématique par film : si la vérification échoue, la solution est à revoir, sans passer par `movie/{id}/keywords` pour toute la bibliothèque.
- **Un seul changement de format** : les fiches passeraient au format 6 avec mots-clés, pays, studios et identifiant de collection. La 0.16.0 a besoin des trois derniers ; la bibliothèque ne serait redemandée qu’une fois. Les anciennes fiches restent lues et affichées jusqu’à leur renouvellement. Le résumé (`resume-films.json`) doit aussi être invalidé : sinon ses anciennes entrées cacheraient les données nouvelles.

## Appels et cache

- Deux pages au plus par liste, trois listes : **6 appels par jour**, quelle que soit la taille de la bibliothèque. Les affiches s’y ajoutent, à l’affichage, par le cache d’images existant.
- Renouvellement dans la tâche de fond existante, après les correspondances, avec le même espacement et la même annulation au changement de clé. Aucun appel à l’ouverture de Découvrir.
- Un fichier, `listes.json`, écrit en une fois, avec format, région et date. Absent ou illisible, il est refait.
- Échec : la liste précédente reste. Le délai avant un nouvel essai s’allonge à chaque échec de suite, jusqu’à un plafond, et revient au départ après une réussite : une panne ne provoque pas un appel à chaque passage.
- Changement de région ou de clé : listes enregistrées, listes gardées en mémoire pour la journée et réponses encore en vol sont toutes écartées. Une réponse n’est acceptée que si région et clé sont encore celles de sa demande, vérifiées au moment d’écrire.
- Attente après une panne : 5 minutes, puis le double à chaque échec, 6 heures au plus. Pour la reconnaissance des films et les fiches : de 3 à 30 minutes. Changer de clé ou de région relance aussitôt.
- Une réponse sans page, films ou totaux, ou dont les totaux contredisent les films, est une panne. Seule une liste qui se dit vide elle-même est vide ; les films populaires ne le sont jamais.
- Âge maximal : une liste de sorties de plus de 7 jours n’est plus montrée ; « Populaires » après 14 jours. Les conditions de TMDB interdisent de garder ses données plus de 6 mois : ces durées en sont loin.
- Clé retirée : plus d’appel, et les listes disparaissent aussitôt.
- Le renouvellement des fiches au format 6 suit le rythme actuel (0,4 s entre deux films, soit environ 7 minutes pour 1 000 films, réponses non comptées). Les anciennes fiches restent affichées pendant ce temps.

## Rangées et règles

Ordre de la page, chaque ligne étant masquée si elle n’a pas assez de contenu :

1. **Ajoutés récemment**, comme aujourd’hui.
2. **Saison**, s’il y en a une en cours.
3. **Au cinéma**.
4. **Sortis récemment**, **Les mieux notés**.
5. **Redécouverte** : 2 à 4 rangées, choisies parmi celles du tableau plus bas.
6. **Prochainement**, puis **Populaires en ce moment**.
7. **Au hasard**, puis **À découvrir, hors de votre bibliothèque**.

Dix rangées au plus. Dans une rangée de cinéma, au plus la moitié des films figurent déjà plus haut ; les autres répétitions sont retirées, et la rangée disparaît sous six films. S’il en faut une de moins, « Au hasard » cède sa place. « À découvrir » tire chaque jour vingt films parmi les soixante premières suggestions.

### Saisons

| Période | Rangée | Critère dans la bibliothèque |
|---|---|---|
| 1er au 31 décembre | Films de Noël | mot-clé Noël |
| 15 octobre au 2 novembre | Frissons d’Halloween | genre Horreur, puis Fantastique |
| 7 au 15 février | Comédies romantiques | genres Romance **et** Comédie |
| 21 juin au 31 août | Grandes aventures de l’été | genre Aventure, 7 sur 10 et 50 votes au moins |
| Vacances de fin d’année (20 décembre au 4 janvier) | En famille | genre Familial |

Une ligne par saison dans une table de `discover.go`. Deux saisons au plus en même temps. Les dates sont celles du serveur.

Les genres sont aujourd’hui comparés par leur nom français. Un identifiant qualifié par sa source, ou un thème commun, sera préféré, pour ne pas dépendre de la langue.

### Redécouverte

| Rangée | Règle | Change |
|---|---|---|
| Un genre | au moins 4 films | chaque jour |
| Un acteur, un réalisateur | au moins 4 films, hors personnes des 7 jours précédents si possible | chaque semaine |
| Une décennie | au moins 4 films | chaque semaine |
| Pour une soirée courte | durée connue, de 40 à 95 minutes | chaque jour |
| Les classiques de la bibliothèque | sortis il y a 25 ans ou plus, les mieux notés d’abord | chaque semaine |

« Pas vus depuis longtemps » n’existe pas : Mosaune ne le sait pas encore.

### Films hors de la bibliothèque

- Films du serveur d’abord dans chaque rangée de cinéma, puis les autres dans l’ordre de TMDB. Exception : « Prochainement » reste dans l’ordre des dates.
- Marque discrète existante (`data-absent`), lue aussi par les lecteurs d’écran. Le lien mène à la page Mosaune du film, sans bouton Lire.
- Trois rangées au plus contiennent des films extérieurs, « À découvrir » comprise. Si les trois listes de cinéma sont là, « Populaires » cède sa place.
- Un film extérieur n’apparaît qu’une fois sur la page.

### Répétitions, stabilité et petites bibliothèques

- Règle actuelle gardée : au moins 4 films, dont la moitié absents des rangées du dessus. Une rangée de cinéma demande au moins 6 films.
- La première rangée reste, même avec un ou deux films.
- Aucun complément artificiel : une rangée trop courte est masquée, jamais remplie avec autre chose que son titre.
- Le tirage dépend de la date (jour ou semaine ISO, à l’heure du serveur, `TZ`) et du nom de la rangée. Ajouter une rangée ne change donc pas les autres.
- **Dans la journée** : Films garde en mémoire les listes utilisées à la première visite du jour, pour qu’un renouvellement ne déplace rien. Un changement de région ou de clé les écarte aussitôt. Un film ajouté ou retiré se voit tout de suite. Un redémarrage peut reprendre des listes plus récentes ; l’accepter évite un fichier de plus.
- **Deux films** : Ajoutés récemment, puis les rangées de cinéma. Sans TMDB : une seule rangée, comme aujourd’hui.
- **Plusieurs milliers** : un seul passage sur les films par type de rangée, comme aujourd’hui. À mesurer avec 5 000 films avant publication, puis sur Raspberry Pi.

## Essais prévus

Date fixée dans les tests : chaque saison, veille et lendemain, passage d’année, deux saisons ensemble. Sans TMDB, sans clé, source en panne, liste périmée, réponse illisible, changement de région ou de clé pendant un appel, et avec des listes déjà gardées pour la journée. Panne prolongée : nombre d’appels compté. Fiches et résumé de l’ancien format : affichés, puis enrichis. Aucun appel réseau à l’ouverture de la page. 2, 30 et 5 000 films. Retour à la 0.15.1.

## Décidé

1. France par défaut, région configurable.
2. Format 6 des fiches dès la 0.15.2 : mots-clés, pays, studios et identifiant de collection.
3. Les cinq sélections saisonnières sont gardées.
4. Trois rangées avec des films extérieurs au plus, dix rangées au total.
