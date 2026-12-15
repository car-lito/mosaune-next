# TMDB

L’extension `tmdb` (`extensions/tmdb`) complète la fiche locale d’un film avec les données de TMDB : titre, titre original, date de sortie, durée, genres, réalisation, distribution avec photos, note, résumé, affiche et image de fond. Elle remplit les emplacements que la page de Films déclare (voir `extension.FilmDetails`). Elle fournit la capacité `fiche-film@2` : la version 2, depuis la 0.8.0, désigne le film par sa référence dans l’index du noyau ; un fournisseur de l’ancienne version (`fiche-film`, titre et année) n’est plus choisi. Films ne l’exige pas : sans elle, ou sans clé, la fiche locale et la lecture restent identiques.

## Crédits et conditions de TMDB

- La page de l’extension (`/x/tmdb/`) a une section **Crédits** : le logo approuvé de TMDB, la mention demandée par TMDB et sa traduction. Le logo est « Alt short (blue) » de la page officielle [Logos & Attribution](https://www.themoviedb.org/about/logos-attribution), intégré sans modification (`extensions/tmdb/web/tmdb-logo.svg` ; son SHA-256 est celui qui figure dans le nom du fichier chez TMDB, vérifié par `TestCredits`). Il est servi par Mosaune, sans clé ni appel extérieur. Plus discret que la marque de Mosaune, il est posé sur une plaque sombre (jeton `--mosaune-plaque-marque`) pour rester lisible dans chaque thème sans changer ses couleurs.
- Mention : « This product uses the TMDB API but is not endorsed or certified by TMDB. » Elle figure dans les crédits et, en petit, sous chaque fiche, avec un lien vers TMDB.
- La clé gratuite de TMDB n’autorise qu’un **usage non commercial**, avec mention de TMDB comme source des données et des images. Un usage commercial demande une licence auprès de TMDB. Mosaune ne fournit aucune clé : chacun utilise la sienne, à ces conditions.
- Le logo de TMDB reste la propriété de TMDB ; sa présence dans le dépôt sert seulement à cette attribution.

## Clé

- Chaque propriétaire utilise **sa propre clé**, gratuite, créée dans les réglages d’un compte TMDB (rubrique API). Mosaune accepte la clé API (v3, 32 caractères hexadécimaux) ou le jeton d’accès en lecture (v4).
- Seuls les espaces autour du texte collé sont retirés ; la clé n’est pas autrement modifiée.
- La clé est vérifiée auprès de TMDB avant d’être enregistrée. Une clé refusée, ou une vérification impossible, n’est pas enregistrée.
- Elle est stockée dans le dossier de données de l’extension (`cle.json`, lisible par le seul processus), n’est jamais réaffichée ni écrite dans le journal, et disparaît quand on retire l’extension.
- Formulaires : champs attendus seulement, un champ vide ne retire pas la clé (bouton « Retirer la clé » à part), et chaque page porte un numéro de révision. Une page affichée avant un changement de clé est refusée (« La clé a changé… »).
- Il n’y a pas encore de comptes : toute personne qui atteint le port peut remplacer ou retirer la clé, comme elle peut installer une extension.

## Correspondances et fiches

- Chaque film de la bibliothèque (élément de l’[index du noyau](recherche.md)) est associé à **un film TMDB**, par son identifiant. Ces correspondances sont gardées dans `films.json`, avec les images choisies.
- Correspondance automatique : le titre et l’année affichés par Films (ceux du dossier, ou ceux corrigés avec « Modifier »). Le premier résultat de TMDB **de la même année** est retenu ; une autre année n’est pas prise pour le bon film. Sans année, le premier résultat est retenu. Un film dont le titre ou l’année change est cherché de nouveau.
- Correspondance à la main : onglet « Correspondance » de la fenêtre « Modifier ». Elle n’est plus jamais remplacée par la recherche automatique, jusqu’à « Revenir à la recherche automatique ». Changer de film TMDB oublie les images choisies pour l’ancien.
- **Recherche en arrière-plan** : avec une clé, l’extension trouve peu à peu la correspondance de tous les films (une recherche toutes les 0,4 s au plus, un passage toutes les 3 minutes pour les nouveaux films), sans attendre qu’on ouvre leur page. Elle s’arrête quand on retire l’extension.
- Langue : français (`fr-FR`) ; images en français, en anglais et sans texte.
- Les fiches sont gardées par identifiant TMDB (`fiches/m<id>.json`) 30 jours ; « aucun film correspondant » est gardé 1 jour. Une erreur (TMDB injoignable, clé refusée, pause demandée) est affichée et jamais gardée. Si une fiche plus ancienne existe, elle reste affichée avec la date et la raison de l’échec. Les fiches des versions précédentes, gardées par titre, ne sont plus lues.
- **Changement ou retrait de la clé** : chaque appel à TMDB part avec la clé du moment et s’annule dès qu’elle change. Le passage en arrière-plan s’arrête, et aucun appel suivant n’utilise l’ancienne clé. Un résultat obtenu avec l’ancienne clé n’est jamais enregistré : correspondance, fiche, affiche de TMDB ou réponse de recherche gardée en mémoire. La révision de la clé est vérifiée sous le verrou qui couvre l’écriture. Une réponse réussie de TMDB n’est acceptée que si la clé n’a pas changé à son arrivée : sinon la page ne montre ni la fiche ni les choix de l’onglet Correspondance obtenus avec l’ancienne clé, mais « la clé TMDB a changé », ou la fiche déjà enregistrée avec une note. Ce qui était déjà enregistré avant le changement reste, y compris après un redémarrage.
- **Images publiques** : les images (`image.tmdb.org`) se téléchargent sans clé. Une affiche déjà référencée par une fiche enregistrée reste donc servie, et téléchargée au besoin, après le retrait de la clé.
- **Écritures liées au film** : une correspondance ou un choix d’image n’est écrit que si le film est encore tel qu’il était dans l’index au moment de la décision. Le noyau vérifie sa version avec `Services.CommitEntry`, qui fige l’index pendant l’écriture, sans appel réseau ni attente pendant ce temps. Les formulaires portent cette version (`version`) avec la révision. Un film renommé, réindexé ou retiré entre-temps donne `?probleme=conflit`, sans rien écrire. La recherche de l’onglet Correspondance prend la révision avant d’appeler TMDB.
- Retirer la clé garde les fiches déjà enregistrées ; aucune nouvelle demande n’est faite sans clé.
- Les images (affiches, fonds, portraits) passent par Mosaune (`/x/tmdb/affiche/…`) : les pages n’acceptent aucune image d’un autre site. Elles sont gardées dans le volume ; seules des images JPEG ou PNG reconnues par leur contenu sont servies.
- Seuls `api.themoviedb.org` et `image.tmdb.org` sont appelés, en HTTPS, sans suivre de redirection, avec des réponses de taille bornée et au plus une demande toutes les 50 ms.

## Dans la page d’un film

Films ajoute `<div data-mosaune-fiche-film data-element="films/…" data-externe="…">` et charge `fiche.js` quand un fournisseur de `fiche-film@2` est installé (contrat dans `extension.FilmDetails`). Le script demande le fragment de fiche à l’extension et l’insère sans exécuter de code. Il fonctionne aussi pendant la navigation sur place avec le bandeau du lecteur.

**Chargement.** La page locale (titre, année, jaquette, Lire, Modifier) s’affiche sans attendre TMDB. Films place l’indicateur d’attente du noyau là où la fiche viendra : la ligne du sous-titre sur la fiche d’un film de la bibliothèque, le titre sur la page d’un film hors bibliothèque. L’indicateur n’apparaît qu’après un court délai : une fiche déjà en cache s’ouvre sans lui. Pendant l’attente, la lecture et la navigation restent possibles ; une réponse arrivée après qu’on a quitté la page est ignorée. `fiche.js` charge d’abord les images de la fiche (affiche, fond, logo), puis montre tout en une fois. Lire et Modifier restent à leur place (#20, #21) : Films les place sous l’affiche, hors de la colonne du texte, si bien qu’un logo, un titre ou un sous-titre long, sur plusieurs lignes, ne les déplace pas ; la ligne du sous-titre reste aussi réservée même vide (après un échec, ou sans sous-titre sur TMDB). Il retire les indicateurs (`[data-mosaune-attente]`) dans tous les cas :
- **Fiche reçue** : elle est montrée. Une image en erreur est laissée de côté : l’affiche se pose sur la jaquette locale, qui reste dessous ; un logo manquant laisse le titre en texte ; un fond manquant n’est pas montré. Une image encore en route après 4 s est posée quand même et prend sa place à son arrivée.
- **Échec ou pas de réponse en 15 s** : « La fiche TMDB n’a pas pu être chargée. », et la page locale reste entière.

- **Titre et année choisis** : ce qui est choisi dans l’onglet « Général » de Films passe avant TMDB. Le titre choisi reste affiché ; si le titre de TMDB est différent, il est rappelé sous le titre (« Sur TMDB : … »). L’année choisie, ou laissée vide (inconnue), remplace celle de TMDB ; durée, genres et note restent ceux de TMDB. Un logo choisi dans l’onglet « Logo » reste montré à la place du titre, avec le titre choisi comme texte. « Revenir aux informations du dossier » rend la main à TMDB.
- **Note** : la note des membres de TMDB, sur 10, suivie de l’étiquette « TMDB » qui en donne la source.
- **Liens vers le site de TMDB** (« Voir sur TMDB ») : ils s’ouvrent dans un nouvel onglet (`target="_blank" rel="noopener noreferrer"`), Mosaune reste ouvert.
- **Films suggérés** : les recommandations de TMDB pour ce film, ou ses films similaires quand il n’en a pas (12 au plus). Un film suggéré est dans la bibliothèque quand un film de l’index a **le même identifiant TMDB** ; pour les films dont la correspondance n’est pas encore connue, le titre ou le titre original est comparé (sans casse, accents ni ponctuation), avec l’année quand les deux la connaissent, et seulement si ce rapprochement est unique parmi les suggestions et les fichiers non associés. Les films présents passent en tête, marqués « Dans la bibliothèque », et mènent à leur fiche. Les autres sont atténués, marqués « Pas dans la bibliothèque », et mènent à une **page de Mosaune** pour ce film (`/x/films/externe/<id TMDB>`) : même mise en page, sans lecture, avec ses propres suggestions. Cette page dit aussi quand le film est finalement dans la bibliothèque : le lien vers la fiche n’y apparaît qu’une fois la correspondance établie (choix automatique ou manuel), car une page seule ne distingue pas deux films TMDB de même titre et de même année. Avant, elle signale seulement qu’un film de la bibliothèque porte ce titre sans être encore associé.
- Les rangées (distribution, suggestions) se placent sous la fiche, sur toute la largeur (emplacement `data-mosaune-fiche-suite`). Pas de barre de défilement : flèches au survol, glissement au doigt.

## Dans la recherche et les listes

- **Source en ligne** de la recherche du noyau (`extension.Searcher`) : les films trouvés par TMDB, ceux de la bibliothèque menant à leur fiche, les autres à leur page Mosaune (capacité `pages-film` de Films). TMDB déclare trouver des films (`extension.KindSearcher`) : il est coché dans la recherche de la rubrique Films, pas dans les autres rubriques. Un film de la bibliothèque trouvé par TMDB n’apparaît qu’une fois, sous le titre de la bibliothèque. Un résultat mène à un film de la bibliothèque par la correspondance enregistrée ; à défaut, par titre et année, seulement si le rapprochement est unique dans la réponse entière et parmi les fichiers non associés. Deux films TMDB homonymes de la même année restent donc séparés, chacun vers sa page, jusqu’à ce que la correspondance du fichier soit établie. Les suggestions de la fiche suivent la même règle. Les réponses sont gardées 10 minutes en mémoire : effacer et retaper ne rappelle pas TMDB. Sans clé, la source le signale.
- **Affiches** (`extension.Illustrator`) : l’affiche choisie dans « Modifier », sinon celle de TMDB, pour les films associés. La liste des films et les résultats de recherche les montrent. Pour un acteur de l’index : son portrait, tiré de la distribution.

## Personnes

- **Adresse unique** : une personne a sa page dans Films, `/x/films/personne/<identifiant TMDB>` (capacité `pages-personne`). La distribution et la ligne « Réalisé par » d’une fiche y mènent, et l’index du noyau aussi : depuis la recherche, c’est la même adresse. L’identifiant TMDB sépare les homonymes ; une personne sans identifiant (fiche enregistrée avant cette version) n’a pas de lien.
- **Films de la bibliothèque, sans attendre TMDB** : TMDB garde en mémoire les crédits des fiches déjà lues. La page reçoit aussitôt les films de la bibliothèque auxquels la personne a participé, avec son rôle (personnage, ou Réalisation, Scénario, Production), les plus récents d’abord. Seuls les films à la correspondance confirmée comptent, comme pour le lien « Dans la bibliothèque » (#19). La distribution d’une fiche ne garde que 12 personnes : un acteur plus loin dans le générique n’est connu que par sa filmographie TMDB.
- **Ce que TMDB sait d’autre** : biographie, naissance, et filmographie (40 films au plus de chaque liste, les plus connus d’abord ; les films de la bibliothèque non listés plus haut d’abord, les autres vers leur page Mosaune). Cette partie est demandée ensuite par `fiche.js` (`personnes/fiche?reference=…&en-ligne=1`) et s’ajoute en dernier bloc de la page, sans rien déplacer au-dessus ; elle est gardée 7 jours (`personnes/`), puis montrée avec une note si TMDB ne répond plus. Si TMDB ne répond pas, un message remplace l’indicateur et le reste de la page demeure. Une personne qu’aucune fiche enregistrée ne connaît est demandée à TMDB d’emblée.
- **Acteurs dans la recherche** : TMDB publie dans l’index du noyau (type `acteur`, `Item.Page` vers la page de Films) chaque personne qui joue dans un film associé de la bibliothèque. Films déclare ce type dans sa rubrique (`Section.Also`, « Acteurs ») : la case « Acteurs » des filtres, cochée dans Films. Une personne seulement créditée derrière la caméra n’y est pas, mais garde sa page. La liste est republiée quand une fiche est lue, une correspondance choisie, et à chaque passage en arrière-plan.
- **Crédits de toute la bibliothèque** : le passage en arrière-plan enregistre peu à peu la fiche des films associés qui n’en ont pas encore, ou seulement dans l’ancien format sans identifiants (format 4). Une fiche de l’ancien format reste montrée tout de suite en attendant.
- **Pas encore fait** : chercher sur TMDB les acteurs absents de la bibliothèque ; la liste des acteurs suit un film retiré de la bibliothèque au passage suivant (3 minutes au plus).

## Fenêtre « Modifier »

Films y place ses onglets « Général » (titre, tri, année) et « Info » (fichier). TMDB ajoute les siens entre les deux :

- **Étiquettes** : genres, réalisation, scénario, production, pays, studios, collection, lus sur TMDB. Ils ne se modifient pas encore.
- **Affiche**, **Fond d’écran**, **Logo** : les images que TMDB propose pour ce film (30 au plus de chaque, JPEG ou PNG). Un choix s’enregistre avec la révision du film : un formulaire affiché avant un autre changement est refusé. « Celle de TMDB » revient au choix de TMDB ; pour le logo, « Aucun » garde le titre en texte. Une image que TMDB ne propose pas pour ce film est refusée.
- **Correspondance** : film TMDB actuel, recherche par titre et année, et bouton « Choisir » pour chaque résultat.

Après un choix, le navigateur revient sur la fiche avec un message fixe (`?etat=enregistre`, ou `?probleme=conflit` / `echec`), montré dans une notification du noyau ; le paramètre est ensuite retiré de l’adresse.

## Essais

- `go test ./extensions/tmdb` : formulaire de clé (champs inconnus, vide, forme, refus par TMDB, révision périmée, retrait, clé jamais réaffichée, permissions du fichier), fiches (choix par année, contenu échappé, cache, absence d’appel sans clé, erreurs non gardées), présence des films suggérés par identifiant puis par titre, page d’un film hors bibliothèque, choix d’images (révision, image non proposée, champs), correspondance à la main et retour à l’automatique, recherche en arrière-plan, fiche interrompue par le retrait de la clé, affiches (noms refusés, contenu non image), erreurs réseau sans clé ni adresse. Toutes les réponses viennent d’un faux TMDB local : aucune vraie clé n’est utilisée.
- `scripts/test-films.sh` : sur l’image Docker, installation et retrait de TMDB sans clé, emplacement de la fiche, certificats racine présents dans l’image.

## Pas encore fait

- Modifier les étiquettes ; « Art carré » (TMDB n’en fournit pas) ; réglages avancés par film.
- Envoyer sa propre image (fichier ou adresse).
- Séries (capacité séparée, à venir avec l’extension Séries).
