# Interface et thèmes

L’interface est une coquille commune (barre latérale, contenu) dont toute l’apparence vient d’un thème. Un thème est un fichier CSS qui redéfinit des **jetons** (variables CSS), et rien d’autre. On peut ainsi remplacer couleurs, arrondis, polices, ombres, icônes et logo sans toucher aux pages.

## Où sont les fichiers

| Fichier | Rôle |
|---|---|
| `internal/core/web/theme.css` | Mise en page commune et valeurs de repli des jetons. Aucune couleur fixée. |
| `internal/core/web/themes/<id>.css` | Un thème. Première ligne : `/* Thème : <nom affiché> */`. |
| `internal/core/web/icones/*.svg` | Icônes par défaut, reprises de [MingCute](https://github.com/Richard9394/MingCute) (licence Apache 2.0, texte dans `icones/LICENCE-MingCute.txt`). |
| `internal/core/web/apparence.js` | Choix du thème, du mode clair ou sombre et de la barre réduite, propres au navigateur. |
| `internal/extension/shell.go` | Coquille HTML partagée par le noyau et les extensions. |

Les thèmes sont chargés dans la couche CSS `mosaune-themes`, après les valeurs de repli (`mosaune-repli`). Le thème par défaut (`terre`) utilise le sélecteur `:root`. Les autres utilisent `:root[data-mosaune-theme="<id>"]`. Un nom de thème inconnu laisse donc s’appliquer le thème par défaut.

## Ajouter un thème

1. Copier un fichier de `themes/` sous un nouvel identifiant (minuscules, chiffres, tirets).
2. Changer la première ligne (`/* Thème : … */`) et le sélecteur `:root[data-mosaune-theme="<id>"]`.
3. Ajouter la ligne `@import url("themes/<id>.css") layer(mosaune-themes);` en tête de `theme.css`.
4. Facultatif : la règle `[data-mosaune-theme-apercu="<id>"] { background: … }` dessine la pastille du choix dans les paramètres.

Le test `TestThemesOnlySetTokens` refuse un thème qui n’est pas importé, qui n’a pas de nom ou qui déclare autre chose que des jetons.

Chaque couleur peut être donnée pour les deux modes avec `light-dark(clair, sombre)`. Le mode suit l’appareil, sauf choix « Clair » ou « Sombre » dans les paramètres (`data-mosaune-mode` sur `<html>`).

## Jetons

| Famille | Jetons |
|---|---|
| Polices | `--mosaune-police`, `--mosaune-police-titres`, `--mosaune-titres-graisse`, `--mosaune-titres-casse` |
| Couleurs | `--mosaune-fond`, `--mosaune-surface`, `--mosaune-surface-2`, `--mosaune-texte`, `--mosaune-texte-doux`, `--mosaune-bordure`, `--mosaune-accent`, `--mosaune-sur-accent`, `--mosaune-second`, `--mosaune-lien`, `--mosaune-focus`, `--mosaune-alerte`, `--mosaune-plaque-marque` (plaque sombre sous un logo de tiers dans les crédits) |
| Barre latérale | `--mosaune-barre-fond`, `--mosaune-barre-texte`, `--mosaune-barre-survol`, `--mosaune-barre-actif`, `--mosaune-barre-actif-texte`, `--mosaune-barre-largeur`, `--mosaune-barre-largeur-reduite`, `--mosaune-barre-rayon` |
| Fenêtres | `--mosaune-voile` (derrière une fenêtre ouverte) |
| Formes | `--mosaune-rayon`, `--mosaune-rayon-bouton`, `--mosaune-rayon-carte`, `--mosaune-rayon-affiche`, `--mosaune-espace`, `--mosaune-marge`, `--mosaune-ombre`, `--mosaune-affiche-largeur`, `--mosaune-portrait-taille` ; facultatifs : `--mosaune-rayon-lecture`, `--mosaune-rayon-portrait` (rond par défaut), `--mosaune-fond-opacite` (image de fond d’une fiche) |
| Jaquettes sans affiche | `--mosaune-jaquette-0` à `--mosaune-jaquette-5`, `--mosaune-jaquette-texte` |
| Icônes | `--mosaune-icone-rubrique` (générique), `-accueil`, `-films`, `-series`, `-musique`, `-reglages`, `-lecture`, `-pause`, `-note`, `-lien`, `-retour`, `-modifier`, `-fermer`, `-present`, `-barre-reduire`, `-barre-ouvrir`, `-recherche`, `-filtre`, `-ajouter`, `-gauche`, `-droite`, `-bas`, `-coche`, `-grille-petite`, `-grille-moyenne`, `-grille-grande`, `-liste` |
| Logo | `--mosaune-logo` : fond CSS (par exemple `url(…) center / cover`) qui remplace la marque dessinée |
| Lecteur vidéo | `--mosaune-video-*`, `--lecteur-*` : voir [lecteur.md](lecteur.md) |

Une icône est une image utilisée comme masque : elle prend la couleur du texte. Un thème peut fournir ses propres SVG, servis par Mosaune (`img-src 'self'`).

## Classes pour les pages

Les extensions composent leurs pages avec la coquille (`extension.Page`, `extension.NewShell`) et ces classes. Elles ne fixent aucune couleur.

- Coquille : `mosaune-barre`, `mosaune-barre-bascule`, `mosaune-contenu`, `mosaune-entete`, `mosaune-fil` (lien de retour). Le bouton en haut de la barre la réduit aux icônes (`data-mosaune-barre="reduite"` sur `<html>`, choix gardé par le navigateur) ; sur petit écran, la barre reste en haut et le bouton est caché.
- Paramètres : `mosaune-parametres` (`-titre`, `-menu`, `-page`), posées par la coquille autour de toute page de réglages, celles des extensions comprises ([parametres.md](parametres.md)) ; `mosaune-barre-parametres` dans la barre.
- Recherche : `mosaune-recherche-bouton` (dans la barre), panneau `mosaune-recherche` (`popover`) avec `mosaune-recherche-forme`, `mosaune-recherche-champ`, `mosaune-recherche-filtre` ; menu `mosaune-menu` (`mosaune-menu-titre`, `mosaune-menu-groupe`, `mosaune-menu-choix`, `mosaune-menu-annees`) ; résultats `mosaune-recherche-resultats` (barre de défilement masquée), une seule liste `mosaune-resultats-liste`, `mosaune-resultat` (`aria-selected` pour celui choisi au clavier, `data-present` pour un élément de la bibliothèque), `mosaune-resultat-vignette`, `-texte`, `-titre`, `-nom`, `-details`, `mosaune-resultats-tout` ; coche `mosaune-present` près du titre d’un élément de la bibliothèque (icône `present`, aussi dans les cartes de la page `/recherche`). Voir [recherche.md](recherche.md).
- Notifications : `mosaune-notifications` (pile), `mosaune-notification` (`data-type="info|erreur"`), `-texte`, `-contenu`, `-copie`, `-fermer`, `-duree` (barre du temps restant).
- Fenêtres : `mosaune-fenetre` sur un élément `popover` (ouvert par un bouton `popovertarget`, sans script), `mosaune-fenetre-tete`, `mosaune-fermer`, `mosaune-formulaire`, `mosaune-fenetre-pied`, `mosaune-champs-ligne` (champs côte à côte). Grande fenêtre : `mosaune-fenetre-large`.
- Onglets : `mosaune-onglets` contenant des `mosaune-onglet` (attribut `data-nom-onglet` : le nom de l’onglet ; titre `mosaune-onglet-titre`). `/noyau/interface.js` en fait des onglets, liste à gauche ; sans script, les panneaux se suivent. Un panneau ajouté plus tard (par une autre extension) devient un onglet de plus. Dans une fenêtre, `mosaune-fenetre-pied` y reste visible en bas.
- Choix d’images : `mosaune-images` (`mosaune-images-larges` pour les fonds et logos), `mosaune-image-choix` (étiquette d’un bouton radio), `mosaune-image-defaut` ; étiquettes : `mosaune-etiquettes` ; correspondances : `mosaune-candidat`, `mosaune-candidat-affiche`.
- Blocs : `mosaune-bloc`, `mosaune-panneau`, `mosaune-colonnes`, `mosaune-alerte`, `mosaune-discret`.
- Commandes : `mosaune-bouton`, `mosaune-bouton-principal`, `mosaune-choix`.
- Menu déroulant : ajouter `data-mosaune-deroulant` à un `<select>` à choix unique, avec son `<label>`. `/noyau/deroulant.js` le remplace à l’écran par un bouton `mosaune-deroulant` et une liste `mosaune-deroulant-liste` (`-option`, `-texte`, `-nombre`, `-groupe`, `-titre`). Le `<select>` garde la valeur, émet `input` et `change`, et sert seul sans script. `<optgroup>` donne un titre de groupe ; `data-nombre="12"` sur une option dont le texte finit par « (12) » place ce nombre à droite. La liste s’ouvre vers le haut ou le bas selon la place. Clavier : flèches, Début, Fin, Page, premières lettres, Entrée, Espace, Échap.
- Choix d’un mode : `mosaune-modes`, des liens à icône dans un cadre ; `aria-current="true"` sur celui en cours. `data-mosaune-infobulle="<texte>"` montre un nom court au survol et au clavier ; le nom accessible reste à écrire dans la commande (`mosaune-invisible`).
- Réglages : `mosaune-reglage` (texte et commande côte à côte), `mosaune-interrupteur` (bouton `role="switch"`, son état dans `aria-checked`).
- Listes : `mosaune-liste`, `mosaune-ligne-affiche` (ligne avec une petite jaquette), `mosaune-infos` (liste de définitions), `mosaune-tuiles` / `mosaune-tuile`, `mosaune-categories` / `mosaune-categorie` (`-texte`, `-nom`, `-nombre`, `-affiches` : une à trois jaquettes, la première entière).
- Bibliothèque : `mosaune-grille`, `mosaune-carte`, `mosaune-carte-titre`, `mosaune-carte-annee`, `mosaune-carte-sous` (titre et année sur une ligne), `mosaune-carte-personnage` (personnage joué, en italique entre guillemets), `mosaune-carte-fonctions` (fonctions — Réalisation, Production… — en petites étiquettes), `mosaune-jaquette` (`data-teinte="0"` à `"5"`), `mosaune-fiche` (avec `mosaune-fiche-fond`, `mosaune-fiche-cote` — colonne de l’affiche avec les commandes `mosaune-actions` dessous, que le texte de la fiche ne déplace pas —, `mosaune-fiche-affiche`, `mosaune-fiche-corps`, `mosaune-fiche-sous-titre` — avec `data-mosaune-reserve`, sa ligne reste même vide —, `mosaune-fiche-meta`), `mosaune-rond-lecture` (bouton rond nommé par `aria-label`), `mosaune-rond-action` (bouton rond secondaire), `mosaune-affiche-lecture` (rond de lecture sur l’affiche, au survol de la souris et au clavier seulement), `mosaune-affiche-modifier` (bouton Modifier dans le coin d’un portrait : au survol, au clavier, toujours au doigt), `mosaune-biographie` (fiche d’une personne : à droite du portrait, dans sa hauteur), `mosaune-note` et `mosaune-note-source`, `mosaune-fiche-avis`, `mosaune-resume`, `mosaune-actions`, `mosaune-details`, `mosaune-source`.
- Rangées : `mosaune-section`, `mosaune-rangee` (liste défilante sans barre de défilement : `/noyau/interface.js` l’entoure d’un `mosaune-rangee-cadre` avec deux flèches `mosaune-rangee-fleche`, montrées au survol de la souris et quand le clavier est dans la rangée, seulement vers où il reste du contenu ; la molette verticale, flèches comprises, fait défiler la rangée survolée puis rend la main à la page au bout ; les cartes s’aimantent au doigt seulement, pas à la souris), `mosaune-personne`, `mosaune-portrait`, `mosaune-personne-nom`, `mosaune-personne-role`, `mosaune-personne-lien` (une personne qui a sa page : toute l’entrée est le lien) ; `mosaune-rangee-affiches` (rangée de jaquettes), `mosaune-suggestion` (`data-present` ou `data-absent`), `mosaune-suggestion-etat` ; `mosaune-fiche-suite` (rangées sous la fiche, pleine largeur), `mosaune-fiche-logo` (logo à la place du titre), `mosaune-bibliotheque` (film hors bibliothèque : dit s’il y est).
- Liste chronologique : `mosaune-chronologie`, un élément par année (`mosaune-chronologie-annee`, puis la liste de ses lignes `mosaune-chronologie-ligne` : `-titre`, avec la coche `mosaune-present`, et `-role`) ; `mosaune-chronologie-tete`, `-compte`, `-commandes` et `-filtres` au-dessus.
- Pages d’une rubrique : `mosaune-pages`, écrit par `{{template "pages" .Tabs}}` (`extension.Tab`). Un lien `data-mosaune-retour` ramène à la dernière page visitée de la rubrique. Sur un écran étroit, l’onglet en cours est amené en vue.
- Listes longues : `mosaune-grille` accepte `data-taille="petite|normale|grande|liste"` (en liste : `mosaune-carte-duree`, `mosaune-carte-genres`, `mosaune-carte-note`) ; `mosaune-suite` avec `data-mosaune-suite="<id de la liste>"` contient un lien vers la même page prolongée, que `interface.js` suit en défilant ; `mosaune-pied-liste`. Si le classement peut changer entre-temps, la liste porte `data-mosaune-classement` et `data-mosaune-avant`. Un élément `data-mosaune-suivi` (avec un `id`), comme le nombre de résultats ou la liste d’un filtre, reçoit son nouveau contenu à chaque chargement.
- Filtres : `mosaune-filtres` (`-ligne`, `-choix`, `-champs`), `mosaune-puces` et `mosaune-puce` (filtres actifs). Un formulaire `data-mosaune-auto` est envoyé dès qu’un choix change. Un lien `data-mosaune-regle="nom=valeur"` avec `data-mosaune-forme="<id>"` pose ces valeurs dans le formulaire et l’envoie : des clics rapprochés se cumulent. Une valeur sans champ reste jusqu’à la page suivante, ou jusqu’à ce que change le champ nommé par `data-mosaune-tant-que`. `data-mosaune-disposition="<id>"` et `data-taille` changent aussitôt la disposition d’une liste ; le serveur reçoit `jusqua`, le nombre d’éléments à garder.
- Attente : `mosaune-attente`, un petit trait qui pulse (couleurs `--mosaune-texte-doux` et `--mosaune-accent`, sans animation si l’utilisateur préfère réduire les mouvements). Une extension l’insère avec `{{template "attente" "Chargement de …"}}` dans un gabarit `extension.Page` : le texte est lu par les lecteurs d’écran (`role="status"`), pas affiché. L’extension qui possède la page décide où et quand le placer ; il occupe une ligne de son parent, ce qui réserve la place du contenu attendu. Il n’apparaît qu’après `--mosaune-attente-delai` (0,4 s par défaut, réglable par un thème) : une réponse rapide ne le montre jamais. Ce qui remplit la place retire les éléments `[data-mosaune-attente]`, quel que soit le résultat.
- Modifier un élément : `mosaune-edition` (`mosaune-edition-image`, puis un formulaire), `mosaune-section-tete` (titre et commandes sur une ligne), `mosaune-texte-libre` (texte de l’utilisateur, retours à la ligne gardés), `mosaune-autre-texte` (valeur enregistrée entre-temps, sous le champ en conflit), `mosaune-liste-courte` (liste qui défile dans une fenêtre), `mosaune-liste-choix` (lignes à cocher), `mosaune-pied-fixe` (commandes toujours en vue).
- Liste à ranger : `mosaune-ordre` (`-nom`, `-commandes`, `-vide`), `mosaune-poignee`, `data-mosaune-glisse` sur la ligne en mouvement, `data-perdu` sur un élément introuvable. `data-mosaune-ordonner="<id du formulaire>"` charge `/noyau/ordonner.js` : souris, doigt, clavier et annonces. Ses attributs et ses réponses sont décrits en tête de ce fichier ; sans script, les boutons envoient le formulaire.
- Enregistrer : `mosaune-barre-saisie`, barre flottante en bas de l’écran, au-dessus du lecteur en bandeau ; elle dit ce qui attend. Image choisie, pas encore envoyée : `mosaune-apercu` (`mosaune-apercu-large` pour un fond), avec `data-mosaune-apercu` sur le champ ; dessinée dans la page par `/noyau/apercu.js`, sans rien envoyer. `mosaune-comparer` (`mosaune-comparer-large`) met l’image en place à côté de celle choisie ; avec `data-mosaune-choix-image` sur le formulaire, le choix est un fichier **ou** une image de `mosaune-images` ; il garde son aperçu et sa révision jusqu’à son enregistrement ou son abandon (`data-mosaune-revision`, `data-mosaune-conflit`, `data-mosaune-si-conflit`, `data-mosaune-abandonner`, `data-mosaune-remplacer`, décrits en tête du fichier). Après un refus, le bouton d’envoi porte `aria-disabled` un court instant : la confirmation demande un nouveau geste. `mosaune-image-legende` : nom posé sur une image.
- Image de remplacement : `data-mosaune-repli="<adresse>"` sur une image, montrée si la première ne vient pas ; `mosaune-si-repli`, après `mosaune-comparer`, ne se voit qu’alors.
- Contenu à la demande : `data-mosaune-contenu="<adresse>"`, chargé quand il devient visible, avec « Réessayer » après un échec ; l’élément reçoit ensuite l’événement `mosaune:contenu`. Mettre un lien dans `<noscript>`.
- Accessibilité : `mosaune-invisible` (texte lu mais non affiché).
- Icônes : attribut `data-icone="<nom>"` sur un lien ou un bouton.

Une rubrique déclare son icône et son groupe dans `extension.Section` : `Icon` (nom d’icône du thème), `Kind` (`SectionSettings` pour un réglage, listé dans les [paramètres](parametres.md)) et `Lists` (type d’élément de l’index qu’elle montre : la recherche lancée depuis ses pages s’y limite).

## Navigation et écran de chargement

`mosaune.js` charge les pages sur place. L’extension n’a rien à faire : sans script, les mêmes pages s’ouvrent entières.

- **Ce qui reste** : la barre latérale, le panneau de recherche, les notifications et tout élément `data-mosaune-persistant` (le lecteur). Le contenu actuel reste affiché jusqu’à ce que le suivant soit reçu et ses images visibles chargées (0,4 s au plus).
- **Même vue** : deux pages de même `Shell.View` sont une seule page avec d’autres réglages. Elles sont accordées (`accorder.js`) : seules les différences sont appliquées. Un élément `data-mosaune-commun="<nom>"` est gardé entre deux pages différentes. Un script qui ajoute un élément le marque `data-mosaune-genere` ; `data-mosaune-garder` protège un élément qu’un script remplit.
- **Page à préparer** : `Shell.Waits`, et `data-mosaune-preparer` sur chaque élément qui attend une source. Le script de l’extension retire cet attribut quand tout est en place, en cas d’échec aussi. D’ici là le noyau montre son écran de chargement ; il ne paraît pas si la page est prête en 0,18 s. Rien n’est montré à moitié. À 10 s le noyau montre la page telle quelle. N’attendre que les images principales, jamais celles qui sont hors de l’écran.
- **Deux pages à la fois** : pendant la préparation, l’ancienne page et la nouvelle coexistent. Un script cherche donc toujours dans le `<main>` de son élément (`el.closest("main")`), jamais dans tout le document. Un titre trouvé pendant la préparation va dans `data-mosaune-titre` de ce `<main>` s’il porte `data-mosaune-arrive`.
- **Visite abandonnée** : un clic plus récent retire la page en préparation. Adresse, titre, barre latérale et historique ne changent qu’avec la page montrée ; une page jamais montrée n’y laisse rien. Un écran de chargement déjà visible reste jusqu’à la page suivante. « Suivant » ouvre la page abandonnée. Une page prête attend la fin d’un appui en cours (0,6 s au plus) : le clic n’est pas perdu.
- **Réglages gardés ailleurs** (cookie) : si l’adresse d’une page ne dit pas tout ce qu’elle montre, un de ses éléments porte `data-mosaune-adresse`, l’adresse complète. Un retour redemande celle-là ; une nouvelle visite suit les derniers choix.
- **Réglages gardés par un script** : un élément avec un `id`, présent dans la page du serveur, porte `data-mosaune-garde`, un texte court. Après l’avoir changé, le script émet `mosaune:garde`. Le noyau le garde dans l’historique avec la position, et le remet en place avant `mosaune:page` lors d’un retour ou d’un rechargement ; une nouvelle visite commence sans lui.
- **Panne réseau** : pendant une lecture, la page et le lecteur restent, avec un avis (`mosaune-avis-discret`) pour réessayer ; sinon le navigateur ouvre la page entière. Une erreur 5xx sans la marque de Mosaune (`data-mosaune-version`), donc d’un serveur placé devant lui, compte comme une panne ; ses propres pages d’erreur sont montrées. Une demande d’action n’est jamais renvoyée sans un clic. Des réglages annoncés dont la page ne vient pas sont annulés.
- **Réglages** : `--mosaune-chargement-taille` (2,75 rem), `--mosaune-chargement-trait` (3 px), `--mosaune-chargement-delai` (0,15 s) ; couleurs `--mosaune-accent` et `--mosaune-texte-doux`. Si l’utilisateur préfère réduire les mouvements : ni rotation, ni fondu.
- **Événements** sur `document` : `mosaune:page`, contenu en place, pas encore montré ; `mosaune:depart`, un contenu vient d’être retiré ; `mosaune:reprise`, la page montrée reste, sans suite ; `mosaune:panne`, un avis de panne est affiché ; `mosaune:adresse`, à émettre après `history.replaceState`.

## Saisie en cours

`form[data-mosaune-brouillon="<clé>"]` charge `/noyau/brouillon.js` : un texte saisi et pas enregistré revient avec la page, dans le même onglet du navigateur. Rien ne part au serveur. Un champ est suivi s’il a un champ caché `<nom>-vu`, la valeur enregistrée que l’utilisateur a sous les yeux ; **le serveur doit refuser** si la valeur enregistrée n’est plus celle-là. Le champ caché facultatif `<nom>-repris` vaut `1` dans ce cas : la saisie est alors un choix, à montrer face à l’autre valeur, même si elle est revenue à celle du départ. La saisie est en mémoire, avec une copie dans le stockage de session ; si le navigateur la refuse, `data-mosaune-fragile` le dit et quitter la page demande confirmation. `data-mosaune-enregistre` sur le formulaire, après un enregistrement réussi, fait oublier la saisie. Les autres attributs sont décrits en tête du fichier.

`a[data-mosaune-valider="<id d’un bouton>"]` envoie le formulaire de ce bouton si une case y est cochée, au lieu de quitter la page en l’oubliant.

## Polices

Pour l’instant, les thèmes utilisent des polices déjà présentes sur les appareils (Palatino ou Iowan, Bahnschrift, Rockwell, Calibri…). Rien n’est téléchargé et l’image ne grossit pas. Embarquer des polices libres (licence OFL) se fera quand une direction sera choisie. La politique de sécurité devra alors autoriser `font-src 'self'`.

## Choix des palettes

Les quatre thèmes de départ évitent volontairement :

- les teintes associées aux interfaces générées par IA : dégradés violet-bleu, indigo, police Inter ;
- les couleurs des plateformes connues : rouge et noir, jaune sur noir, bleu nuit, bleu clair, vert vif, violet.

Ils servent à comparer des directions sur la vraie interface. Les thèmes non retenus pourront être retirés.

## Survol, doigt et texte repliable

- **Pointeur réel** : `/noyau/interface.js` pose sur `<html>` `data-mosaune-pointeur="souris"` ou `"tactile"`, selon le dernier pointeur utilisé. Une commande montrée au survol s’écrit `:root:not([data-mosaune-pointeur="tactile"]) … :hover`, avec `:focus-visible` pour le clavier. Ne pas s’appuyer sur `@media (hover: none)` pour cacher ou montrer en permanence : sur un PC hybride (écran tactile et souris), le navigateur se dit sans survol même avec la souris.
- **Texte repliable** : `mosaune-repliable` limite un texte à sa place (par défaut `--mosaune-repliable-lignes` lignes, 8). S’il dépasse, et seulement alors, `interface.js` ajoute dessous un bouton discret `mosaune-repliable-bouton` « Voir plus » / « Voir moins » (`aria-expanded`) ; le texte coupé porte `data-deborde` (fondu vers le bas), le texte ouvert `data-deplie`.
