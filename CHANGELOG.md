# Historique

## Non publié — personnes, catégories et collections automatiques

**Mise à jour** : même volume, même format de données. La page enregistrée d’une personne est redemandée une fois à TMDB, à son ouverture ; elle reste montrée si TMDB ne répond pas. Retour arrière possible vers la 0.16.1.

- **Films connus** : tous vos films d’abord, puis les plus connus de la personne, jusqu’à 20 cartes. Remplace « Dans la bibliothèque ».
- **Coche** près du titre des films de la bibliothèque, comme dans la recherche, à la place de la mention répétée.
- **Filmographie** en texte, rangée par année, 30 films au départ. L’ordre s’inverse d’un bouton discret ; les filtres sont derrière « Filtrer ».
- **Catégories** : chacune a sa page, avec son titre, son nombre de films et sa grille, au lieu d’ouvrir la Bibliothèque filtrée. L’onglet garde genres, décennies, années et pays. Acteurs, réalisateurs et studios restent dans la recherche ou les filtres de la Bibliothèque.
- **Films absents** : sur la page d’une collection automatique, un bouton les masque ou les montre de nouveau. Le choix est gardé pour chaque collection. Nouveau fichier `collections-affichage.json` ; la 0.16.1 l’ignore sans le perdre.
- **Collections automatiques** : « Modifier » permet de choisir le titre, le titre pour le tri, la description, l’affiche et le fond, parmi les images de TMDB, celles de vos films ou un fichier. Ce que vous ne changez pas suit TMDB. Une image choisie et pas encore enregistrée ne remplace jamais, sans le demander, celle qu’un autre appareil vient d’enregistrer ; un double clic ou une touche tenue ne vaut pas confirmation. Les images envoyées sont dans `collections-auto/images/`, que la 0.16.1 garde aussi.
- **Lecture et pause** : sur la fiche du film ouvert, le bouton et l’affiche montrent Pause pendant la lecture, puis Reprendre. Ils suivent le bandeau et le clavier. Le film fini, ils redeviennent Lire.
- **File de lecture** dans le lecteur : plusieurs vidéos à la suite, avec Précédent, Suivant, la liste et un décompte de 5 secondes annulable.
- **Tout lire** : sur la page d’une collection, automatique ou non, lit à la suite les films présents dans la bibliothèque, dans l’ordre de la page.
- **« Voir dans la Bibliothèque »** disparaît de la page des collections. Le filtre Collection de la Bibliothèque reste.
- **Contrat** : `mosaune-chronologie` groupe ses lignes par année ; classe `mosaune-chronologie-filtres` ajoutée ; `-fonction`, `-etat` et `data-repete` retirés, comme `mosaune-personnes`. Ajouts facultatifs : `CollectionIllustrator`, `CollectionNamer`, `Collection.Source` ; attributs `data-mosaune-contenu`, `data-mosaune-repli`, `data-mosaune-choix-image`, `data-mosaune-lecture`, `data-mosaune-file` ; capacité `file-lecture` (`VideoQueue`, `WriteQueue`) ; jetons `--lecteur-zones-*-file`, `--lecteur-colonnes-*-file` ; jeton `--mosaune-icone-pause` ; classes `mosaune-comparer`, `mosaune-image-legende`, `mosaune-si-repli`.

## 0.16.1 — saisie des collections manuelles

**Mise à jour** : même volume, aucun format de données ne change. Retour arrière possible vers la 0.16.0.

- **Saisie gardée** : le titre, le titre pour le tri et la description d’une collection ne sont plus perdus en ajoutant des films, en changeant l’affiche, le fond ou l’ordre, ni en ouvrant une autre page. Ils reviennent avec la page, dans le même onglet du navigateur. Si la collection a changé ailleurs entre-temps, rien n’est écrasé : les deux textes sont montrés. Si le navigateur ne peut plus garder la saisie, elle suit encore d’une page à l’autre et la page prévient.
- **Enregistrer toujours en vue**, avec ce qui attend : « Textes pas encore enregistrés », Annuler, puis Rétablir. La page dit que films et images sont enregistrés aussitôt.
- **Films cochés** : ils restent cochés d’une recherche à l’autre, et « Terminé » les ajoute au lieu de les oublier. Sans script, le bouton s’appelle « Ajouter et terminer ».
- **Aperçu** de l’affiche ou du fond choisi sur l’appareil, avant l’envoi.
- **Cartes** : la mention « Ma collection » disparaît.
- **Contrat** : `data-mosaune-brouillon` et champs `<nom>-vu`, `<nom>-repris` (`/noyau/brouillon.js`), `data-mosaune-apercu` (`/noyau/apercu.js`), `data-mosaune-valider`. Classes `mosaune-barre-saisie`, `mosaune-apercu`.

## 0.16.0 — personnes, paramètres, collections et catégories

**Mise à jour** : même volume. Les pages de personnes enregistrées sont redemandées une fois à TMDB, à leur ouverture ; le reste ajoute seulement des fichiers. Retour arrière possible vers la 0.15.3, avec une précaution : [ne pas y retirer d’extension](#retrait-des-extensions).

### Catégories

Aucun nouveau fichier de données.

- **Catégories** : un onglet de Films pour parcourir sa bibliothèque par genre, décennie, année, acteur, réalisateur, pays et studio. Chacune ouvre la Bibliothèque filtrée, où l’on peut affiner.
- **Tous les acteurs**, réalisateurs, pays et studios ont leur page, avec recherche et ordre alphabétique.
- **Bibliothèque** : filtres Pays et Studio.
- **Pays en français**, aussi dans les fiches : TMDB les donne en anglais.
- **Écran étroit** : l’onglet en cours d’une rubrique est amené en vue.
- **Contrat** : `Portraitist` et `Services.Portraits` (portraits de plusieurs personnes, sans réseau). `Named.SortName` : nom de tri choisi pour une personne. Classes `mosaune-categories`, `mosaune-categorie`, `mosaune-personnes`.

### Collections manuelles

Nouveaux fichiers seulement, dans le dossier `collections/` des données de Films. La 0.15.3 les ignore et les laisse en place. Un film déplacé pendant qu’elle est utilisée sera « Introuvable » au retour : sa place est gardée et on le retrouve à la main.

- **Vos collections** : bouton « Nouvelle collection » dans l’onglet Collections, qui est donc toujours là. Titre, titre pour le tri, description, affiche et fond. Elles ne demandent ni TMDB ni les collections automatiques. Un film peut être dans plusieurs.
- **Même onglet que les automatiques**, avec un choix Toutes, Automatiques ou Manuelles. Elles filtrent aussi la Bibliothèque.
- **Ordre** : glisser à la souris ou au doigt, flèches du clavier, ou boutons ↑ et ↓, qui marchent sans script. « Par date de sortie » ne perd pas l’ordre choisi.
- **Images** : celle d’un film, ou un fichier JPEG ou PNG de 10 Mio au plus. Contenu, dimensions et mémoire nécessaire sont vérifiés avant lecture. Mosaune garde une copie réduite, sans les informations de l’appareil photo ; l’original n’est pas modifié.
- **Film introuvable** : il garde sa place. Un fichier déplacé n’est suivi que sans aucun doute ; sinon, « Retrouver ce film » laisse choisir le bon.
- **Depuis la page d’un film** : ajouter, retirer, ou créer une collection avec ce film.
- **Supprimer** une collection demande confirmation et ne touche ni aux films ni aux fichiers.
- **Limites provisoires** : 500 collections, 1 000 films chacune. Au-delà, un refus expliqué ; rien n’est coupé.
- **Contrat** : `BackdropIllustrator` et `Services.Backdrop` (fond d’un film, sans réseau). `/noyau/ordonner.js` (liste à ranger) ; un formulaire `multipart/form-data` peut envoyer un fichier sans recharger la page.

### Collections automatiques

Nouveaux fichiers seulement : `collections-auto.json` (Films) et `collections/` (TMDB). La 0.15.3 les ignore et les laisse en place ; ses filtres nomment de nouveau les collections masquées.

- **Collections** : un onglet de Films réunit les films d’une même saga, dès qu’une est connue. « Vos sagas » (deux films ou plus), puis « Un seul film ». « 4 films sur 6 » ne compte que les films sortis.
- **Page d’une saga** : fond, affiche, description et films dans l’ordre de sortie. Films présents, absents, à venir et incertains (un fichier porte ce titre sans être associé, même après une recherche sans résultat) sont distingués. Titres, années et affiches choisis sont gardés.
- **Masquer une collection** depuis sa page : elle quitte l’onglet, les filtres et les fiches de ses films, et le reste après une réindexation, un ajout de films ou un changement de source. **Paramètres › Films** les liste et les réaffiche.
- **Interrupteur général** dans Paramètres › Films. Les choix sont gardés.
- **Sobriété** : une demande à TMDB par saga et par mois, en arrière-plan. Aucune pour une collection masquée, ni quand les collections automatiques sont désactivées. Aucune page n’attend TMDB.
- **Bibliothèque** : le filtre Collection utilise l’identifiant, pour ne pas mélanger deux sagas de même nom. Les anciennes adresses restent comprises.
- **Écran étroit** : à 320 px, les onglets d’une rubrique défilent au lieu d’élargir la page.
- **Contrat** : `Collector`, `CollectionOwner`, capacité `pages-collection`, `Services.Collections`, `Collection` et `CollectionWanted`. Classes `mosaune-reglage`, `mosaune-interrupteur`, `mosaune-ligne-affiche`.

### Retrait des extensions

**Avant de revenir à la 0.15.3** : elle ignore les données conservées et les laisse en place. Mais retirer une extension **depuis la 0.15.3** efface toutes ses données, sans confirmation, y compris celles que la 0.16.0 avait conservées si l’extension a été réinstallée entre-temps. Si Mosaune a été coupé pendant un effacement, la 0.15.3 n’ouvre aucune extension et refuse d’en installer : redémarrer d’abord la 0.16.0, qui termine l’effacement.

- **Retirer une extension garde ses données** : la réinstaller retrouve réglages, personnalisations et caches. Une case, décochée par défaut, les efface aussi. Les extensions qui partent avec elle gardent toujours les leurs.
- **Clé TMDB** : effacée à chaque retrait de TMDB, même si le reste est conservé ; la confirmation le dit. Une mise à jour, un redémarrage ou le retrait de Films n’y touchent pas.
- **Données conservées** : annoncées dans la liste des extensions et effaçables à la demande, y compris celles d’une extension que cette version n’a pas.
- **Confirmation périmée** : si les extensions concernées ont changé depuis son affichage, même réinstallées à l’identique, rien n’est fait et Mosaune redemande confirmation.
- **Effacements confinés** : Mosaune n’efface que dans le dossier de données de l’extension. Si ce dossier est un lien ou un montage, ou si les montages ne peuvent pas être vérifiés sous Linux, il refuse et ne change rien.
- **Interruption ou erreur du disque** : ce qui reste à effacer est noté avant de commencer, puis terminé au démarrage suivant ou avant une réinstallation.
- **Contrat** : `Manifest.Secrets` (fichiers effacés à chaque retrait). `extensions.json` reste au format 1 et gagne `secrets`, ignoré par la 0.15.3. Il passe au format 2 le temps d’un effacement (`pending`).

### Paramètres

- **Paramètres** : une seule page, ouverte par l’engrenage de la barre latérale, réunit les réglages de Mosaune et ceux des extensions. L’état de l’instance (Général), l’apparence et les extensions quittent l’accueil. Les réglages de TMDB y sont listés et gardent leur adresse.
- **Accueil** : les rubriques seules, et ce qui ne va pas (volume, fuseau horaire, dossier médias, extension) avec un lien vers la page qui l’explique.
- **Retirer une extension** demande une confirmation, qui nomme les extensions qui partent avec elle.
- **Contrat** : `Section.Scope` (`ScopeServer`, `ScopeBrowser`), adresse `SettingsPath`, classes `mosaune-parametres`. La classe `mosaune-barre-groupe` disparaît.

### Filmographies

Les pages de personnes enregistrées passent au format 3. Les anciennes restent lues et affichées, puis sont redemandées une fois à TMDB, à l’ouverture de la page. Retour arrière possible vers la 0.15.3 : elle ignore ces pages et les redemande ; les noms et portraits choisis ne changent pas.

- **Filmographie** : tous les films d’une personne en une liste chronologique, films de la bibliothèque compris, au lieu des 40 plus connus. Chaque film une seule fois, avec tous ses personnages et fonctions. Ordre réversible, filtre par participation, filtre « Dans ma bibliothèque » ; chacun n’apparaît que s’il est utile. Les rôles connus par la fiche du film et par la personne sont réunis. Films à venir annoncés, dates inconnues à la fin.
- **Limite** : 600 films par personne, ceux de la bibliothèque d’abord, puis les plus connus ; la page le dit.
- **Dans la bibliothèque** : en carrousel, complété par les films où la personne est loin dans la distribution.
- **Retour depuis une fiche** : ordre, filtres, nombre de films affichés et position sont retrouvés.
- **Performance** : la page d’une personne ne calcule plus qu’elle, au lieu de toutes les personnes de la bibliothèque. Trier et filtrer ne demande rien, ni à Mosaune ni à TMDB.
- **Contrat** : `Item.YearChosen`, attribut `data-mosaune-garde`, événement `mosaune:garde`, classes `mosaune-chronologie`.

## 0.15.3 — navigation continue et écran de chargement

Aucun format de données ne change. Le réglage du pays garde un champ de plus, ignoré par la 0.15.2 ; retour arrière possible.

- **Navigation** (noyau, toutes les extensions) : la barre latérale, ses icônes et le lecteur restent les mêmes éléments d’une page à l’autre ; seul le contenu change, une fois la page suivante prête. Historique, adresses, positions et focus sont gardés. Des clics rapprochés ou des réponses dans le désordre ne montrent que la dernière page demandée ; une page abandonnée ne laisse ni adresse, ni titre, ni étape en trop dans l’historique. Un clic commencé pendant l’arrivée d’une page n’est pas perdu.
- **Panne réseau pendant une lecture**, ou erreur d’un serveur placé devant Mosaune : la vidéo et la page restent ; un avis propose de réessayer. Une demande d’action n’est jamais renvoyée seule.
- **Bibliothèque** : trier, filtrer ou changer de taille garde les commandes, les cartes et leurs images. La taille change dès le clic et garde tous les films déjà chargés. Des réglages rapprochés se cumulent. Un retour montre la disposition, le tri et le sens d’alors ; une nouvelle visite reprend les derniers choisis.
- **Écran de chargement** (noyau) : une page qui attend une source montre le fond du thème et une boucle au centre, puis apparaît complète, en fondu de 0,2 s. Une page prête aussitôt s’ouvre sans lui. Délai limité : sans réponse de TMDB en 8 s, la page locale s’ouvre et la lecture reste possible.
- **Fuseau horaire** : la variable `TZ` règle les heures affichées, le changement de jour et les saisons, heure d’été comprise. Les données restent datées en UTC. Un fuseau inconnu est signalé sur l’accueil, et UTC est utilisé.
- **Pays des sorties** : « Automatique » le déduit du fuseau horaire. Un pays choisi à la main reste prioritaire.
- **TMDB** : un film dont la date n’existe pas (31 février) est écarté des listes de cinéma.
- **Contrat** : `Shell.Waits`, `Shell.View`, `data-mosaune-preparer`, `data-mosaune-commun`, `data-mosaune-garder`, `data-mosaune-genere`, `data-mosaune-regle`, `data-mosaune-tant-que`, `data-mosaune-disposition`, `data-mosaune-titre`, `data-mosaune-adresse`, événements `mosaune:depart`, `mosaune:reprise` et `mosaune:panne` ; `Env.Zone`. L’événement `mosaune:suite` devient `mosaune:adresse`. `data-mosaune-reserve` est retiré.

## 0.15.2 — Découvrir enrichi

Les fiches TMDB enregistrées passent au format 6 et leur résumé au format 2. Les anciennes restent affichées, puis sont redemandées une fois, en arrière-plan. Retour arrière possible vers la 0.15.1 : elle redemande simplement ces fiches à TMDB ; films reconnus, images et noms choisis ne changent pas. Nouveaux fichiers de TMDB : `listes.json` et `reglages.json`, ignorés par la 0.15.1.

- **Au cinéma, Prochainement, Populaires en ce moment** : trois rangées, renouvelées une fois par jour. Les films du serveur passent d’abord ; les autres sont atténués et annoncés aux lecteurs d’écran. Prochainement suit les dates de sortie et les affiche.
- **Pays des sorties** : à choisir dans les réglages de TMDB, France par défaut.
- **Saisons** : Noël, Halloween, comédies romantiques, aventures de l’été, en famille, à leurs dates, avec les films de la bibliothèque.
- **Redécouverte** : de deux à quatre rangées parmi un genre, un acteur, un réalisateur, une décennie, une soirée courte et les classiques. Le choix change chaque jour ou chaque semaine.
- **Suggestions** : tirées chaque jour parmi les soixante plus proches de la bibliothèque.
- **Limites** : dix rangées au plus, dont trois avec des films extérieurs. Même page toute la journée.
- **Panne de TMDB** : les nouvelles tentatives s’espacent, et les dernières listes restent affichées sept jours (quatorze pour les films populaires). Un film retiré de TMDB ne bloque plus la mise à jour des autres.
- **Réponse de TMDB incomplète** : page, totaux, nombre de films ou dates manquants ou contradictoires. Elle ne remplace jamais une liste valide ; elle compte comme une panne.
- **Correspondances** : la sélection du jour reste la même, mais le lien vers un film du serveur suit toujours la correspondance actuelle.
- **Diversité** : une rangée de cinéma ne répète pas les rangées du dessus ; au plus la moitié de ses films y figurent déjà.
- **Mots-clés** : un bouton des réglages TMDB vérifie qu’ils arrivent bien, avec la clé enregistrée, sans rien modifier.
- **Vitesse** : la comparaison des titres de films pas encore reconnus se fait avec un index construit une fois par passage.
- **Contrat** : `extension.Lister` et `Services.Lists` ; `Facts` reçoit identifiant, thèmes, pays, studios et identifiant de collection ; `Result` reçoit identifiant, date de sortie et, dans une liste, `Local` : la page du film du serveur. Les identifiants du film, de sa collection et de ses studios sont qualifiés par leur source.

## 0.15.1 — menus déroulants et modes d’affichage

Aucun format de données ne change. L’affichage choisi avec la 0.15.0 est gardé. Retour arrière possible : la 0.15.0 montre des affiches moyennes si la liste avait été choisie.

- **Menus déroulants** (noyau, toutes les extensions) : les tris et les filtres s’ouvrent dans une liste aux couleurs du thème, à la souris, au doigt ou au clavier. Elle s’ouvre du côté où il y a de la place. Sans script, le menu du navigateur reste utilisé. Si les options changent pendant que la liste est ouverte (nombres mis à jour), l’option désignée le reste.
- **Bibliothèque** : quatre boutons remplacent le menu « Affiches » : petites, moyennes et grandes affiches, et une liste avec miniature, titre, année, durée, genres et note.
- **Découvrir** : les liens « Tout voir » sont retirés. Trier et filtrer se fait dans la Bibliothèque.
- **Contrat** : `data-mosaune-deroulant`, `data-nombre`, `mosaune-modes`, `data-mosaune-infobulle`, `data-taille="liste"` ; six icônes de plus. La classe `mosaune-section-tete` est retirée.

## 0.15.0 — Découvrir et Bibliothèque

Nouveaux fichiers dans le volume : `ajouts.json` (Films, dates d’ajout) et `resume-films.json` (TMDB, résumé reconstruit au besoin). Aucun format existant ne change ; la 0.14.0 ignore ces deux fichiers.

- **Films** a deux pages, chacune à son adresse : Découvrir, ouverte par défaut, et Bibliothèque. Collections et Catégories viendront avec leur contenu ([films.md](docs/films.md)).
- **Découvrir** : rangées d’affiches (ajouts, sorties récentes, mieux notés, réalisateur, genres, acteur, hasard, films hors de la bibliothèque), sans répétitions excessives. Une rangée sans contenu suffisant est masquée.
- **Bibliothèque** : tri par titre, date d’ajout, date du fichier, date de sortie, note ou durée, dans les deux ordres ; filtres combinables par genre, décennie, année, acteur, réalisateur et collection ; trois tailles d’affiches ; affichage gardé par le navigateur ; films envoyés par 120, la suite en défilant.
- **Date d’ajout** : enregistrée au premier passage, distincte des dates de fichier et de sortie. Inconnue pour les films déjà présents avant cette version.
- **Retour d’une fiche** : la page et ses rangées reviennent où elles étaient, y compris pendant une lecture. « ← Films » ramène à la dernière page de la rubrique.
- **Réindexer** est en bas de la Bibliothèque.
- **Contrat** : `extension.Informer`, `Services.Facts`, `Services.Suggest`, `extension.Tab` et le gabarit `pages` ; `data-mosaune-auto`, `data-mosaune-suite`, `data-mosaune-classement`, `data-mosaune-avant`, `data-mosaune-suivi`, `data-mosaune-retour`.

## 0.14.0 — rangées, lecture et personnalisation des personnes

Les pages TMDB des personnes enregistrées passent au format 2 (avec les portraits proposés) : celles du format 1 restent montrées, puis sont redemandées à TMDB. Retour arrière possible vers la 0.13.0 : elle redemande simplement ces pages, et ignore les personnalisations des personnes (`personnes-personnalisees.json`), qu’elle ne supprime pas.

- **Rangées horizontales** (noyau, toutes les extensions) : les flèches réapparaissent au survol de la souris, y compris sur un PC hybride (écran tactile) qui se dit sans survol, et seulement vers où il reste du contenu. Molette verticale sur une rangée, flèches comprises : elle défile en largeur, chaque petit pas compté, puis rend la main à la page au bout ; hors de la rangée, la page défile normalement. Les cartes s’aimantent au doigt seulement. Barres de défilement toujours masquées ; doigt, pavé tactile et clavier inchangés. Une rangée remplie après coup (filmographie) suit son contenu.
- **Rond de lecture sur l’affiche** : seulement au survol de la souris ou au clavier ; il disparaît quand la souris quitte l’affiche. Au doigt, il ne reste plus affiché (Lire est sous l’affiche), et toucher l’affiche lance toujours la lecture.
- **Lire et Modifier** : alignés sur le bord gauche de l’affiche.
- **Fiche d’une personne** : la biographie se place à droite du portrait, sous le nom, et tient dans la hauteur du portrait ; « Voir plus » n’apparaît que si elle dépasse. Sur téléphone, quelques lignes sous le portrait. La mention « Web recherché » que TMDB place en tête de certaines biographies (Vin Diesel) est retirée, sans toucher au reste du texte.
- **Rôles et fonctions** : sous chaque affiche, le titre et l’année sur une ligne, le personnage joué en italique entre guillemets, les fonctions (Réalisation, Production…) en petites étiquettes.
- **Modifier une personne** : bouton discret dans le coin du portrait (au survol, au clavier, toujours au doigt). Nom affiché, nom pour le tri, portrait parmi ceux que propose TMDB, retour aux informations de TMDB. Les choix passent avant TMDB, après une actualisation comme après un redémarrage, partout où la personne apparaît (sa page, la distribution, la réalisation et les étiquettes des films, la recherche, l’index), et restent attachés à son identifiant TMDB. Mêmes garanties que pour les films : champs déclarés, champ inconnu refusé, nom vide refusé (jamais pris pour une suppression), révision vérifiée au moment de l’écriture. Seul ce qui est choisi est gardé : un portrait ou un nom de tri choisis seuls laissent le nom suivre TMDB, et le nom de TMDB retapé redevient le sien. Un nom laissé tel qu’affiché n’est jamais pris pour un choix, même si TMDB le corrige entre-temps. Si les films enregistrés donnent des noms différents à une personne, le plus récemment reçu de TMDB est retenu. Rien n’est écrit pour une personne que rien ne fait connaître ici (aucun film de la bibliothèque, aucune page enregistrée).
- **Contrat** : `Item.SortTitle` (titre pour l’ordre alphabétique ; Films publie aussi le titre de tri choisi), classes `mosaune-repliable`, `mosaune-carte-personnage`, `mosaune-carte-fonctions`, `mosaune-affiche-modifier`, attribut `data-mosaune-pointeur`.

## 0.13.0 — fiches des personnes et filtre Acteurs

Le cache des fiches TMDB passe au format 5. Retour arrière possible vers la 0.12.0 : elle ne lit pas ces fiches et les redemande simplement à TMDB ; les pages des personnes enregistrées (`personnes/`) sont ignorées. Aucune donnée choisie par l’utilisateur ne change.

- **Fiches des personnes** : dans la distribution et la réalisation d’une fiche, chaque personne ouvre sa page dans Films (`/x/films/personne/<identifiant TMDB>`). La page montre aussitôt les films de la bibliothèque auxquels elle a participé, avec son rôle, à partir des fiches déjà enregistrées ; la biographie et la filmographie de TMDB arrivent ensuite, en dernier bloc. Si TMDB ne répond pas, les films de la bibliothèque restent et l’attente se termine par un message. Deux personnes de même nom ont chacune leur page, distinguées par leur identifiant TMDB.
- **Filtre « Acteurs »** : TMDB publie dans l’index du noyau les acteurs des films de la bibliothèque, chacun vers la même page que depuis la distribution. La recherche les propose avec la case « Acteurs », cochée dans Films. Une personne seulement créditée à la réalisation garde sa page mais n’est pas dans ce filtre. Avec la source TMDB cochée, les autres acteurs trouvés sur TMDB viennent ensuite, chacun une fois et vers la même page ; deux homonymes restent deux lignes. TMDB ne garde que les personnes connues pour jouer. Films et acteurs cochés ensemble : une seule demande à TMDB, dans son ordre.
- **Bibliothèque d’abord dans le panneau** : le panneau de recherche affiche aussitôt les résultats de la bibliothèque, utilisables au clavier, puis ajoute ceux des sources en ligne dessous. Les liens déjà affichés restent en place, tels quels : le choix fait au clavier est gardé, et un clic commencé avant la réponse ouvre bien le lien (#22). Si la source tarde, un indicateur d’attente le montre ; si elle échoue, son message vient sous les résultats et la bibliothèque reste.
- **Contrat** : capacité `pages-personne` (Films), type d’élément `acteur`, `Item.Page` (page montrée par une autre extension), `Section.Also` (autres types montrés par une rubrique, avec leur titre dans les filtres), `extension.FilteredSearcher` (une source n’est interrogée que sur les types cochés), paramètre `etape=bibliotheque` de `/api/recherche`.
- **Cache TMDB** : les fiches enregistrées gardent l’identifiant de chaque personne (format 5). Les fiches du format 4 restent affichées tout de suite, puis sont renouvelées peu à peu en arrière-plan ; en retour à la 0.12.0, les fiches du format 5 sont simplement redemandées à TMDB.
- **Commandes sous l’affiche** (#21) : sur la fiche d’un film, Lire et Modifier sont placés sous l’affiche. Un titre ou un sous-titre long, sur plusieurs lignes, ne les déplace plus à l’arrivée de la fiche, et reste lisible en entier, sur téléphone comme sur grand écran. Le logo reprend sa taille normale (la limite à la hauteur du titre de la 0.12.0 n’est plus utile).
- **Petits écrans** : sur une page plus courte que l’écran, la barre du haut n’est plus étirée ; le contenu ne remonte plus quand la page s’allonge.

## 0.12.0 — chargement des fiches Films

Aucun format de données ne change : retour arrière possible vers la 0.11.0.

- **Chargement des fiches Films** : la page locale d’un film s’affiche sans attendre TMDB. Le noyau fournit un indicateur d’attente discret, aux couleurs du thème (`mosaune-attente`, gabarit `attente`) ; Films le place dans la ligne du sous-titre, qu’il réserve. Il n’apparaît qu’après 0,4 s : une fiche en cache s’ouvre sans lui. Pendant l’attente, Lire et la navigation restent disponibles. La fiche et ses images arrivent ensemble, sans déplacer Lire ni Modifier (#20) : la ligne du sous-titre reste réservée même après un échec, et un logo prend la hauteur qu’occupait le titre. Si TMDB échoue ou ne répond pas en 15 s, ou si une image manque, la page locale reste entière et l’attente se termine.
- **Croix du champ de recherche** : elle reprend l’icône et la couleur du thème, en clair comme en sombre.

## 0.11.0 — liste de recherche unifiée et homonymes TMDB

Aucun format de données ne change : retour arrière possible vers la 0.10.0.

- **Sources cochées par rubrique** (choix du propriétaire, à la place de la règle de la 0.10.0) : dans une rubrique, la recherche coche les sources en ligne qui trouvent son type d’élément. TMDB est coché dans Films et reste décoché dans une future rubrique Musique. Une source le déclare par `extension.KindSearcher` ; sans déclaration, elle n’est cochée dans aucune rubrique. Ailleurs, tout reste coché.
- **Une seule liste de résultats** : le panneau et la page `/recherche` n’ont plus de sections « Bibliothèque » et « Sur TMDB ». Les films de la bibliothèque passent en premier, avec une petite coche près du titre ; les mentions « Dans la bibliothèque » et « Pas dans la bibliothèque » disparaissent. Le nom de la source est rappelé sous les autres résultats ; une source en panne est signalée au-dessus de la liste.
- **Un film, une ligne** : un résultat de TMDB qui correspond à un film de la bibliothèque n’apparaît qu’une fois, avec le titre, l’année et l’affiche de la bibliothèque, et mène à sa fiche (« Fast & Furious X » trouvé pour « F10 - Fast X »). Le noyau le vérifie dans son index par l’adresse de la fiche. Deux films distincts au même titre restent séparés.
- **Homonymes sur TMDB** (#19) : sans correspondance confirmée, un film de la bibliothèque n’est rapproché d’un résultat TMDB par titre et année que si ce rapprochement est le seul possible. Deux films TMDB de même titre et de même année restent deux lignes, chacune vers sa propre page ; dès que la correspondance du fichier est établie, le bon résultat se fond sous le titre local. Même règle pour les suggestions de la fiche, et un film TMDB n’est plus rapproché au hasard de l’un de deux fichiers homonymes. La page Mosaune d’un film TMDB ne propose le lien « Dans la bibliothèque » qu’une fois la correspondance établie (choix automatique ou manuel) ; avant, elle indique seulement qu’un film de la bibliothèque porte ce titre sans être encore associé.
- **Défilement** : la barre de défilement du panneau est masquée ; la molette, le doigt et les flèches du clavier font toujours défiler.

## 0.10.0 — correctifs de la revue 0.9.0 et crédits TMDB

Aucun format de données ne change : retour arrière possible vers la 0.9.0.

- **Crédits TMDB** (#18) : la page de l’extension TMDB a une section Crédits avec le logo approuvé de TMDB (fichier officiel inchangé, servi par Mosaune sans appel extérieur), la mention demandée et sa traduction. Le logo reste lisible dans chaque thème (nouveau jeton `--mosaune-plaque-marque`). La documentation précise que la clé gratuite n’autorise qu’un usage non commercial.
- **Fond des fiches** : l’image de fond passe sous les coins arrondis de la barre, quelle que soit sa largeur.
- **Résultats des sources** (#13) : le noyau vérifie les adresses comme un navigateur (chemin local unique, lien externe `https` avec hôte valide), refuse les caractères de contrôle et borne titres et adresses avant l’affichage et le JSON. Une image refusée est seulement omise ; un lien refusé retire le résultat. Même règle pour les illustrations et les adresses de l’index. Un port hors de 1–65 535 est refusé ; le nom d’une source et le texte de ses erreurs sont bornés et nettoyés des caractères de contrôle.
- **Versions des contrats** (#14) : le contrat d’extension passe en version 2 (index du noyau à la place du service de présence), publiée par `/api/extensions` depuis la constante, avec les capacités de chaque extension. Les capacités prennent une version (`fiche-film@2`) : un fournisseur de l’ancienne `fiche-film` n’est plus choisi ni installé pour Films.
- **Dernière recherche seulement** (#15) : dans le panneau de recherche et l’onglet Correspondance, une nouvelle saisie ou recherche rend aussitôt la précédente caduque. Sa réponse tardive, réussie ou en erreur, est ignorée, et Entrée n’ouvre plus un ancien choix. Pendant l’attente, les anciens résultats et « Voir tous les résultats » sont inertes : un clic ou le clavier ne mènent plus aux anciennes adresses. Nouvel essai dans un vrai navigateur face à un faux service (`tests/navigateur/recherche.mjs`), lancé par la CI.
- **Périmètre de la recherche** (#16) : depuis une rubrique (Films), aucune source en ligne n’est cochée ; le texte n’est envoyé à TMDB que si on le coche. Avec des années, une source est interrogée sur ses 40 premiers résultats avant le filtre, pour ne pas manquer un film plus loin dans sa liste. Le panneau affiche les valeurs ignorées. Le rôle de `filtres=1` et la portée du tri sont documentés.
- **Titre et année choisis** (#17) : sur la fiche d’un film, le titre et l’année choisis dans « Modifier » restent affichés une fois la fiche TMDB chargée (attributs `data-mosaune-personnalise` et `data-mosaune-fait` du contrat `fiche-film@2`). Le titre de TMDB, s’il diffère, est rappelé sous le titre avec sa provenance. Un logo choisi reste montré, avec le titre choisi pour texte. Essai dans un vrai navigateur sur le vrai noyau, avec une source fictive : modification, actualisation, logo, année inconnue, rétablissement.
- **Clé TMDB** (#10) : une clé remplacée ou retirée annule les appels en cours et arrête le passage en arrière-plan. Aucun résultat de l’ancienne clé n’est enregistré (correspondance, fiche, affiche, recherche gardée en mémoire). Une réponse réussie arrivée juste avant le changement n’est pas affichée non plus (fiche, choix de l’onglet Correspondance) ; une fiche déjà enregistrée reste consultable.
- **Écritures liées à l’index** (#11) : nouvelle `Entry.Version` et `Services.CommitEntry`. Correspondances et choix d’images ne sont écrits que si le film n’a pas changé dans l’index, vérifié jusqu’à l’écriture. Les formulaires portent la version. Les résultats de l’onglet Correspondance prennent la révision avant l’appel à TMDB. Un film qui quitte l’index puis revient à l’identique (republication, réinstallation de Films, redémarrage) reçoit une nouvelle version.
- **Recherches simultanées** (#12) : une place réservée par source, seules les extensions participantes retenues, délai respecté même par une source qui ignore l’annulation, réponse tardive écartée. Le contexte est transmis aux illustrateurs (`Illustrator.Image(ctx, …)`), qui sont consultés jusqu’à une image, chacun retenu seulement pendant son appel. `SearchName` est appelé hors du verrou global. La CI lance aussi les tests sous `-race`.

## 0.9.0 — recherche en direct et notifications

- **Recherche en direct** (noyau) : un bouton « Rechercher » en haut de la barre (loupe quand elle est réduite ou sur téléphone), la touche `/` ou Ctrl+K ouvrent un panneau en haut de l’écran. Les résultats arrivent pendant la frappe, avec leurs affiches ; flèches et Entrée pour choisir. La page `/recherche` reste pour tout voir ; sa fenêtre de filtres et ses pastilles disparaissent.
- **Filtre façon Plex** : un bouton à droite du champ ouvre un menu « Rechercher dans » (types de la bibliothèque, sources en ligne, années). Depuis une rubrique, seul son type est coché.
- **Sources en ligne** (`extension.Searcher`) : TMDB propose ses films (« Sur TMDB »), ceux de la bibliothèque menant à leur fiche, les autres à leur page Mosaune. Interrogées en parallèle, 5 secondes au plus ; une panne est signalée à sa place. Nouvelle capacité `pages-film` fournie par Films.
- **Affiches dans les listes** (`extension.Illustrator`, `Services.Image`) : la liste des films et les résultats montrent l’affiche choisie ou celle de TMDB.
- **Notifications** (noyau, `/noyau/notifications.js`) : petites bulles en haut, quelques secondes, croix pour fermer, arrêt au survol, clic pour copier le texte, textes longs coupés puis déroulés. Elles remplacent les bandeaux « Choix enregistré » et autres messages, et retirent `?etat=` de l’adresse.
- **Fiche** : distribution et films suggérés passent sous l’affiche, sur toute la largeur (emplacement `data-mosaune-fiche-suite`). Le cadre d’une affiche survolée n’est plus rogné en haut ni sur la première.

## 0.8.0 — recherche et films hors bibliothèque

- **Index du noyau** : chaque extension publie ce qu’elle possède (`Env.Catalog`) ; les autres le lisent (`Services.Library`, `Services.Entry`). Films y publie ses films ; retirer une extension retire ses éléments. Le noyau ne connaît aucune règle de film : Séries et Musique pourront publier les leurs. Détails : [docs/recherche.md](docs/recherche.md).
- **Recherche** (noyau) : champ en haut de la barre latérale, page `/recherche`. Lancée depuis une rubrique, elle se limite à son type (`Section.Lists`). Filtres manuels dans une fenêtre « + Filtre » (type, années, tri), pastilles pour les retirer. Une valeur inutilisable est ignorée et signalée.
- **Suggestions justes** : TMDB associe chaque film de la bibliothèque à son identifiant TMDB (`films.json`), au fil des pages vues et en arrière-plan. Un film suggéré est présent quand l’identifiant correspond, même si le dossier porte un autre titre. Le rendu se fait côté serveur ; l’adresse `presents` de Films disparaît.
- **Films hors bibliothèque** : une suggestion absente ouvre une page Mosaune (`/x/films/externe/<id>`), remplie par TMDB, qui dit si le film est finalement dans la bibliothèque.
- **Fenêtre « Modifier » à onglets** : Général et Info (Films) ; Étiquettes (lecture seule), Affiche, Fond d’écran, Logo et Correspondance (TMDB, emplacement `data-mosaune-fiche-onglets`). Images choisies parmi celles que TMDB propose pour le film, avec révision ; correspondance choisie à la main, jamais remplacée automatiquement. Le logo choisi remplace le titre.
- **Rangées sans barre de défilement** : flèches au survol (`/noyau/interface.js`), glissement au doigt.
- Fiches TMDB gardées par identifiant (format 4, avec images et étiquettes) ; les fiches gardées par titre ne sont plus lues.
- Téléphone : le champ de recherche passe sous la barre du haut, les réglages n’y gardent que leur icône.
- Icônes MingCute ajoutées : recherche, filtre, ajouter, flèches.

## 0.7.0 — fiche film, suite

- **Modifier un film** : bouton crayon sur la fiche, qui ouvre une fenêtre (élément `popover`, sans script) pour changer le titre, le titre de tri et l’année. Ces changements sont gardés à part de l’index (`personnalisation.json` de Films) et survivent à une réindexation. La liste et la recherche TMDB les utilisent. Champs fixes et numéro de révision par film : un formulaire affiché avant un autre changement est refusé. Un titre vide est refusé. « Revenir aux informations du dossier » est un bouton à part.
- **Films suggérés** : rangée des recommandations TMDB (ou des films similaires). Ceux que la bibliothèque possède passent en tête, marqués et reliés à leur fiche ; les autres sont atténués et mènent à TMDB. Films répond via une nouvelle adresse `presents`, décrite dans le contrat `fiche-film`. Fiches TMDB au format 3.
- **Note** : l’étiquette « TMDB » indique sa source.
- **Liens TMDB** : ouverts dans un nouvel onglet.
- **Boutons de lecture** : le triangle est centré. La règle commune des boutons alignait l’icône à gauche.
- **Barre latérale réductible** (noyau) : un bouton la réduit aux icônes, avec l’intitulé en bulle d’aide. Le choix est gardé par le navigateur. Sur petit écran, rien ne change.
- Icônes MingCute ajoutées : crayon, fermer, présent, barre réduite ou ouverte.

## 0.6.0 — fiche film

- **Fiche condensée** : réalisation et titre original sous le titre, puis année, durée, genres et note TMDB sur une ligne. Les doublons (titre, date complète, taille) ont disparu ou sont repliés dans « Fichier ».
- **Lecture** : bouton rond avec la seule icône de lecture. L’affiche lance aussi le film, avec un rond de lecture au survol (toujours visible sur écran tactile).
- **Distribution** : rangée défilante de portraits ronds (photo TMDB, sinon initiales) avec le rôle. Image de fond TMDB estompée derrière l’en-tête.
- **Contrat `fiche-film`** : la source remplit des emplacements déclarés par la page (affiche, fond, titre, sous-titre, faits courts). Fiches TMDB gardées au format 2 ; une fiche plus ancienne reste affichée et est recherchée de nouveau quand une clé le permet.
- **Apparence** : icônes MingCute (Apache 2.0), arrondis plus marqués dans les quatre thèmes.

## 0.5.0 — interface et thèmes

- **Coquille commune** : barre latérale avec Accueil, les rubriques installées et un groupe Réglages ; elle passe en haut sur petit écran. Le noyau et les extensions la partagent (`extension.Page`, `extension.NewShell`, `Services.Navigation`). Une rubrique déclare son icône et son groupe (`Section.Icon`, `Section.Kind`).
- **Thèmes remplaçables** : un thème est un fichier de jetons (couleurs, polices, arrondis, ombres, icônes, logo) avec modes clair et sombre. Quatre thèmes d’essai : Olive et terre cuite (par défaut), Sapin et cuivre, Papier et brique, Bleu canard et orange. Le choix du thème et du mode se fait sur l’accueil et reste propre au navigateur.
- **Films** : grille de jaquettes (titre composé sur une teinte du thème tant qu’il n’y a pas d’affiche) ; fiche avec jaquette, bouton Lire, fiche TMDB et détails du fichier repliés. L’affiche TMDB prend la place de la jaquette.
- **Accueil** : rubriques en tuiles, extensions et état de l’instance en panneaux. Les réglages TMDB utilisent la même coquille.
- Détails : [docs/themes.md](docs/themes.md).

## 0.4.0 — TMDB (fin du jalon 3)

- **Extension TMDB** (`extensions/tmdb`), capacité `fiche-film`, installée séparément. Elle complète la fiche d’un film : titre original, sortie, durée, genres, réalisation, distribution, note, résumé et affiche. Films reste identique sans elle ou sans clé.
- **Clé personnelle** vérifiée par TMDB avant d’être enregistrée, jamais réaffichée, retirée par un bouton à part ; formulaires à champs fixes et numéro de révision.
- **Fiches et affiches gardées dans le volume** (30 jours, 1 jour pour « introuvable »), erreurs jamais gardées ; affiches servies par Mosaune.
- **Image Docker** : certificats racine ajoutés pour les appels HTTPS.
- Détails : [docs/tmdb.md](docs/tmdb.md).

## 0.3.1 — correctifs du jalon 3

- **Transfert des films (#7).** Le délai de 30 secondes du serveur coupait un film encore en cours d’envoi. `extension.ServeMedia` ne fait plus courir ce délai qu’entre deux envois : un transfert lent mais actif continue, un client qui ne lit plus est abandonné après 30 secondes, et un envoi s’arrête dès que le navigateur abandonne ou que l’extension est retirée. Les pages ordinaires gardent leur limite.
- **Formulaires avec le bandeau (#8).** Après une erreur réseau, le formulaire n’est plus renvoyé automatiquement : un avis indique que la demande a peut-être été traitée et propose « Vérifier la page » ou « Renvoyer la demande ». Une demande dépassée par un clic plus récent n’a plus de suite. Une réponse d’erreur en texte brut s’affiche dans l’avis au lieu d’ouvrir l’adresse du formulaire.
- **Essais.** Tests Go du transfert lent, du client bloqué et des annulations ; parcours navigateur avec réponse perdue après traitement et échec tardif après navigation.

## 0.3.0 — jalon 3 : lecteur vidéo (#6)

- **Lecteur vidéo** (`extensions/lecteur`), extension distincte qui fournit la capacité `lecteur-video`. Films l’utilise, Séries l’utilisera aussi.
  - Le navigateur décode ; il n’affiche jamais sa barre de lecture. Les commandes sont celles de Mosaune : lecture et pause, position et durée, barre de position, son coupé et volume, plein écran, réduction, fermeture.
  - Pendant la navigation, la vidéo continue dans un bandeau en bas avec un aperçu. L’aperçu la rouvre en grand au même instant.
  - Raccourcis clavier ; barres réglables aux flèches ; libellés pour les lecteurs d’écran.
  - Un format illisible par le navigateur affiche un message, jamais une lecture simulée.
  - Apparence réglable par le thème : jetons de couleur, dispositions par zones de grille, « parts » CSS pour chaque élément.
- **Base retenue** : nos commandes sur le moteur du navigateur, sans dépendance (18 Kio). Comparaison avec Video.js 10, Media Chrome, Vidstack et Plyr, formats lus directement ou à convertir, options prévues : [docs/lecteur.md](docs/lecteur.md).
- **Films** : bouton **Lire** sur la fiche quand un lecteur est installé. Le fichier est servi par plages (`Range`), seulement s’il figure dans l’index et seulement en lecture.
- **Noyau.**
  - Capacités entre extensions (`Provides`, `Needs`). Installer Films installe le lecteur. Le lecteur ne peut pas être retiré tant que Films en a besoin. Il part avec Films s’il avait été installé pour lui.
  - Au démarrage, une extension déjà installée reçoit le fournisseur qui lui manque : Films installée en 0.2.x obtient le lecteur.
  - `/noyau/theme.css` (thème sobre, jetons seulement) et `/noyau/mosaune.js` (navigation sur place tant que le lecteur est ouvert, liens et formulaires compris).
  - Politique de sécurité des pages : scripts, styles et médias de Mosaune seulement, rien d’intégré à la page.
  - Le dossier médias est ouvert avec `os.Root` : un lien symbolique qui en sort est refusé.
- **Essais.**
  - `scripts/mp4-essai` produit une vidéo H.264 synthétique, sans outil externe.
  - `tests/navigateur/lecteur.mjs` joue le parcours dans un vrai navigateur sans fenêtre, sans dépendance. `scripts/test-lecteur.sh` le lance sur l’image Docker, avec `/media` en lecture seule.
  - La CI le lance pour amd64, pour arm64 sous émulation, et sur l’image arm64 envoyée avant d’attribuer le numéro.

## 0.2.1 — correctifs du jalon 2

- **Boutons refusés dans le navigateur** (#5). Dans la 0.2.0, **Installer** affichait « Demande refusée » dans Brave.
  - Cause : la page demandait `Referrer-Policy: no-referrer`. Les navigateurs envoient alors `Origin: null` avec les formulaires de la page elle-même, et le contrôle de provenance refuse les origines opaques.
  - Correctif : la page demande désormais `same-origin`. Les formulaires internes envoient leur vraie origine, et les autres sites ne reçoivent toujours aucun référent.
  - Les demandes venant d’une origine étrangère ou opaque restent refusées.
  - Vérification : Installer, Réindexer et Retirer ont été essayés dans un vrai navigateur. Avec l’ancien en-tête, Installer y reproduit bien le refus.
  - `scripts/test-films.sh` poste maintenant comme un navigateur. Il vérifie l’en-tête, le refus des origines `null` et étrangères, et Réindexer.
- **Retrait d’une extension pendant une requête** (#4). Avant, une réindexation de Films encore en cours pouvait écrire son ancien index dans le dossier d’une nouvelle installation, après un retrait suivi d’une réinstallation. d’une extension pendant une requête** (#4). Avant, une réindexation de Films encore en cours pouvait écrire son ancien index dans le dossier d’une nouvelle installation, après un retrait suivi d’une réinstallation.
  - Le noyau compte les requêtes en cours de chaque extension.
  - Au retrait comme à l’arrêt, il annule ces requêtes et les attend, puis il ferme l’extension et efface ses données. Il ne garde pas le verrou pendant l’attente, donc les autres extensions continuent de répondre.
  - Pendant ce temps, réinstaller ou retirer à nouveau la même extension est refusé avec un message clair.
  - Films arrête une réindexation annulée sans rien enregistrer.
  - Le contrat d’extension décrit désormais cette règle.
  - Un test déterministe suspend une réindexation, puis retire et réinstalle l’extension, et vérifie que seul le nouvel index subsiste. Lancé sur l’ancien noyau, ce test échoue.

## 0.2.0 — jalon 2 : extension Films

- **Contrat d’extension** (`internal/extension`, version 1) : manifeste, démarrage avec un dossier de données privé et le dossier médias en lecture seule (`fs.FS`, sans écriture possible), pages, rubriques, arrêt.
- **Noyau.**
  - Liste des extensions installées dans `extensions.json`, écrite atomiquement. Un fichier illisible n’est jamais réécrit : l’installation et le retrait sont alors refusés.
  - Installer active l’extension tout de suite. Retirer coupe ses pages tout de suite (404), puis efface son dossier de données.
  - Une extension inscrite mais absente de l’image reste dans la liste et est signalée ; la page du noyau s’ouvre toujours.
  - Formulaires refusés s’ils viennent d’un autre site (`Sec-Fetch-Site`, `Origin`), pour le noyau et pour les extensions.
  - Dossier médias (`-media`, `MOSAUNE_MEDIA_DIR`, `/media` dans l’image) : la page dit s’il est disponible et s’il est monté en lecture seule, sans rien y écrire.
  - `/api/extensions` décrit les extensions disponibles et installées.
- **Films** (`extensions/films`), dans une seule extension :
  - indexation bornée (entrées, profondeur, nombre de films) ; fichiers cachés, liens symboliques, dossiers système des NAS et bandes-annonces ignorés ;
  - titre et année tirés du nom du fichier ou de son dossier ;
  - classement par titre sans tenir compte de la casse, des accents ni de l’article initial ;
  - rubrique, liste et fiches ; index enregistré dans son dossier, affiché avec la raison si le dossier médias manque.
- **Essais.** Tests Go du noyau (avec une extension factice) et de Films. `scripts/test-films.sh` joue le parcours sur l’image réelle, avec un dossier d’essai synthétique en lecture seule : noyau vide → installation → film visible → redémarrage → retrait → redémarrage. Il vérifie aussi que le dossier médias n’a pas changé. La CI le lance pour amd64, pour arm64 sous émulation, et sur l’image arm64 envoyée avant d’attribuer le numéro.
- **Déploiement.** Le fichier compose ajoute un dossier médias d’essai monté sur `/media` en lecture seule.
- **Jalon 1** validé sur un serveur ARM64 de test (0.1.0 → 0.1.1 → 0.1.0, même volume).

## 0.1.1 — contrôles de publication fiables (Refs #2, Refs #1)

- **Outil de contrôle** `cmd/release` (CI seulement, absent de l’image), testé avec un registre simulé.
  - `require-absent` / `require-present` : seule une réponse claire du registre compte. 200 vaut « présent ». Un 404 avec `MANIFEST_UNKNOWN` ou `NAME_UNKNOWN` vaut « absent ». Toute autre réponse arrête la publication : panne, 401, 403, 404 sans code, jeton refusé, registre injoignable.
  - `previous` : version précédente d’après les étiquettes Git ; refuse une version qui ne serait pas la plus récente.
  - `check-page` : lit la version, la version de création et le démarrage précédent, chacun par son propre repère dans la page (`id`), et les compare séparément.
- **Publication.**
  - Le numéro cible est vérifié libre avant l’envoi, puis de nouveau juste avant son attribution.
  - Si une version précédente existe, elle doit être présente et téléchargeable, sinon la publication s’arrête avant d’attribuer le numéro. Seule une toute première version est essayée seule.
  - L’essai arm64 enchaîne précédente → nouvelle → précédente sur un même volume.
- **Page.** Repères `created-with`, `previous-version` et `first-start` ajoutés ; l’affichage ne change pas.
- **Pages de la 0.1.0** (sans repères) : leurs deux lignes de volume sont lues chacune à partir de sa propre paire `<dt>`/`<dd>`. Données de test capturées depuis la 0.1.0. Une première tentative de publication de la 0.1.1 s’est arrêtée sur ce point pendant l’essai arm64, avant l’attribution du numéro. Le numéro n’avait jamais été publié : l’étiquette Git `v0.1.1` a été déplacée sur le correctif, puis la publication a réussi.
- **Tests.** Une page où seule la valeur du démarrage précédent est fausse échoue, même si « version 0.1.0 » figure sur la ligne de création. Une version de création fausse échoue aussi.
- **Essai de la 0.1.0 sur un serveur ARM64** :
  - démarrage validé ;
  - un dossier de données créé par l’administrateur donnait « permission refusée » ; après correction des droits, l’instance est enregistrée.
- **Grand public.** Installer depuis l’interface d’un NAS sans terminal est noté comme exigence à venir.

## 0.1.0 — jalon 1 : noyau vide et mise à jour (Refs #1)

- **Serveur** (`cmd/mosaune`, `internal/core`).
  - Page HTML brute, sans style (la direction visuelle viendra des maquettes) : version, révision, date de construction et de démarrage, puis « Aucune extension installée ».
  - Routes `/api/version` (JSON) et `/healthz`. Toute autre route répond 404.
  - En-têtes `Cache-Control: no-store` (après une mise à jour, recharger la page montre la nouvelle version) et politique de contenu fermée.
- **Volume de données.** `instance.json` garde la version qui a créé l’instance et la version du démarrage précédent. La page montre ainsi qu’une mise à jour ou un retour arrière a conservé le même volume.
  - Le format ne fait qu’ajouter des champs ; une version plus ancienne lit le fichier d’une plus récente.
  - Un volume illisible ou non inscriptible est signalé sur la page, sans chemin de l’hôte, et n’est jamais écrasé.
- **Image.** Exécutable Go statique sans CGO, compilé pour la cible sans émulation. Image `scratch`, utilisateur 65532, port 47841, contrôle de santé intégré (`-healthcheck`).
- **CI** (`.github/workflows/ci.yml`).
  - Formatage, analyse et tests Go sous Linux et Windows.
  - Images amd64 et arm64 (sous émulation) démarrées comme en production : version servie, page, santé, arrêt propre.
  - Étiquette `vX.Y.Z` : l’image est envoyée d’abord sous `sha-<commit>`, puis essayée telle que téléchargée (arm64). Si une version précédente est publiée, l’essai fait aussi mise à jour puis retour arrière sur un même volume. Ensuite seulement, le numéro `X.Y.Z` est attribué. Un numéro existant est refusé.
- **Déploiement** : fichier Docker Compose d’essai (port 47841, volume propre, aucun média, racine en lecture seule, aucun privilège) et [guide](deploy/README.md). Mise à jour et retour arrière par changement du numéro de l’image.
