# Instance d’essai

Cette instance sert à essayer les jalons. Elle a son propre port (**47841**) et son propre dossier de données. Depuis le jalon 2, elle lit aussi un **petit dossier d’essai**, monté en lecture seule. Elle n’a pas accès à une vraie médiathèque.

Elle se lance avec [`compose/docker-compose.yml`](compose/docker-compose.yml), soit par `docker compose up -d`, soit en collant ce fichier dans l’outil qui gère les conteneurs (interface d’un NAS, Portainer…). Les dossiers de l’hôte se règlent avec `MOSAUNE_DATA` et `MOSAUNE_MEDIA`.

## Comment arrivent les versions

1. Une version est publiée en poussant une étiquette Git `vX.Y.Z` sur ce dépôt.
2. GitHub lance les tests, construit les images amd64 et arm64 et les démarre. Il essaie aussi le parcours Films (installation, film du dossier d’essai, redémarrage, retrait, redémarrage). Il lit enfin une vidéo synthétique dans un vrai navigateur sans fenêtre : commandes, plein écran, bandeau pendant la navigation.
3. Pour arm64, il essaie aussi la mise à jour depuis la version précédente publiée, puis le retour arrière, sur un même volume. À chaque étape, il vérifie séparément la version affichée, la version de création et le démarrage précédent.
4. Seulement ensuite, l’image reçoit son numéro : `ghcr.io/car-lito/mosaune-next:X.Y.Z`.

Un numéro publié n’est jamais remplacé. Avant de publier, le registre doit répondre clairement que le numéro est libre. Si la réponse est incertaine (incident, accès refusé), la publication s’arrête. De même, si une version précédente existe mais ne peut pas être téléchargée, la publication s’arrête : seule la toute première version est essayée seule.

Une instance ne change jamais de version seule. On choisit quand elle se met à jour en changeant le numéro de l’image dans sa configuration, puis en relançant le conteneur. Il n’y a pas d’étiquette « latest ».

## Préparer le dossier de données (une fois)

Le serveur tourne sans droits administrateur (utilisateur 65532). Un dossier créé par l’administrateur (ou par l’interface d’un NAS) lui appartient : la page affiche alors « permission refusée ». Régler les droits une fois, dans un terminal du serveur :

```sh
sudo mkdir -p <dossier-de-données>
sudo chown 65532:65532 <dossier-de-données>
sudo chmod 700 <dossier-de-données>
```

**À prévoir pour l’installation grand public :** Mosaune devra s’installer depuis l’interface d’un NAS sans passer par le terminal. La façon de préparer les droits du dossier sans affaiblir le conteneur reste à choisir et à essayer.

## Fuseau horaire

La variable d’environnement `TZ` donne le fuseau du serveur : heures affichées, changement de jour de Découvrir, saisons, et pays des sorties proposé par TMDB (« Automatique »). Utiliser un nom comme `Europe/Brussels`, `Europe/Paris`, `Europe/Zurich` ou `America/Montreal` ; l’heure d’été est suivie. L’image contient la liste des fuseaux : rien à monter ni à installer.

- **Docker Compose** : `TZ=Europe/Brussels docker compose up -d`, une ligne `TZ=Europe/Brussels` dans un fichier `.env` à côté du fichier Compose, ou la valeur écrite directement :

  ```yaml
  environment:
    TZ: Europe/Brussels
  ```

- **CasaOS** : dans les réglages de l’application, rubrique des variables d’environnement, donner à `TZ` la valeur `Europe/Brussels`, puis enregistrer. Le conteneur redémarre.

Le fuseau utilisé est affiché dans Paramètres, Général (sur l’accueil avant la 0.16.0). Sans `TZ`, c’est UTC. Un nom inconnu est signalé sur l’accueil et UTC est utilisé. Sans pays à déduire (UTC), TMDB propose la France. Un pays choisi dans les réglages de TMDB passe toujours avant. Les données enregistrées restent datées en UTC : changer `TZ` ne les modifie pas.

## Changer de version

1. Dans la configuration du conteneur, remplacer le numéro après `mosaune-next:` (le *tag*).
2. Enregistrer ou relancer (`docker compose up -d`). L’image est téléchargée et le conteneur repart avec le même dossier de données.
3. Recharger la page. « Instance créée le … avec la version … » ne change pas ; « Démarrage précédent » donne la version d’avant.

**Retour de la 0.16.0 à la 0.15.3.** Les données conservées d’une extension retirée restent en place. Mais ne pas retirer d’extension depuis la 0.15.3 : elle efface alors toutes ses données, sans confirmation. Si aucune extension n’apparaît sur la 0.15.3 et que la liste est dite illisible, un effacement avait été interrompu : relancer la 0.16.0 une fois, puis revenir. Voir [Retirer une extension](../docs/parametres.md#retirer-une-extension).

Le fichier `instance.json` reste lisible par toutes les versions. Plus tard, quand Mosaune aura une vraie base de données, le retour arrière devra être vérifié séparément pour chaque changement de format.

## Version 0.16.1 : saisie des collections manuelles

Passer à `0.16.1`. Même volume, aucun format ne change. Retour arrière possible vers `0.16.0`.

1. **Version.** Paramètres, Général : `0.16.1`, et « Démarrage précédent » `0.16.0`. Vos collections sont là.
2. **Saisie gardée.** Films › Collections, ouvrir une de vos collections, « Modifier ». Changer le titre pour le tri et la description **sans enregistrer**. La barre du bas indique « Textes pas encore enregistrés ».
3. « Ajouter des films », en cocher un, chercher un autre titre, en cocher un second, puis « Terminé ». Les deux films sont ajoutés et les textes saisis sont toujours là.
4. Changer l’affiche, le fond, puis l’ordre des films ; ouvrir l’accueil et revenir. Les textes sont toujours là.
5. « Annuler » remet les textes enregistrés, « Rétablir » rend la saisie. « Enregistrer », puis recharger la page : tout est enregistré.
6. **Deux pages.** Ouvrir la même collection dans deux onglets du navigateur. Changer le titre dans le premier et enregistrer ; le changer autrement dans le second et enregistrer : les deux titres sont montrés, rien n’est écrasé.
7. **Aperçu.** « Affiche », choisir une photo de l’appareil : elle s’affiche avant l’envoi.
8. **Téléphone.** Sur une collection longue, « Enregistrer » reste en vue, et la barre ne cache pas la fin de la page. Lancer un film en bandeau : la barre se place au-dessus.

Fermer l’onglet du navigateur perd ce qui n’est pas enregistré.

À rapporter : un texte perdu, une barre qui cache quelque chose, un état affiché qui ne correspond pas à ce qui est enregistré.

## Version 0.16.0 : personnes, paramètres, collections et catégories

Passer à `0.16.0`. Même volume. Retour arrière possible vers `0.15.3` : elle ignore les nouveaux fichiers, qui resservent ensuite avec la 0.16.0. **Ne pas y retirer d’extension** : voir [Changer de version](#changer-de-version).

1. **Version.** L’engrenage de la barre latérale ouvre Paramètres. « Général » affiche `0.16.0`, le fuseau horaire et « Démarrage précédent » `0.15.3`. Films et TMDB sont toujours installés, la clé TMDB est gardée.

**Fiches des personnes**

2. Ouvrir un acteur connu depuis une fiche. « Dans la bibliothèque » montre vos films ; « Filmographie » donne tous ses films connus de TMDB, chacun une fois.
3. Changer l’ordre et les filtres (participation, « Dans ma bibliothèque »), charger la suite, ouvrir un film, puis revenir : réglages et position sont retrouvés.
4. « Modifier » : donner un « Nom pour le tri », par exemple « Diesel, Vin ». Il servira au point 16.

**Paramètres**

5. Parcourir Général, Apparence, Films, TMDB et Extensions. L’accueil ne montre plus que les rubriques et les problèmes éventuels.
6. Sur « Extensions », cliquer sur « Retirer… » sous TMDB, lire la confirmation, puis « Annuler » : rien ne change. *Facultatif :* le retirer vraiment, sans cocher la case, puis le réinstaller. Personnalisations et images choisies reviennent ; la clé est toujours effacée et doit être saisie de nouveau.

**Collections automatiques**

7. Films › Collections. Au premier démarrage, elles se complètent peu à peu : une demande à TMDB par saga. « Vos sagas » contient celles dont vous avez au moins deux films.
8. Ouvrir une saga : films présents, absents et à venir, dans l’ordre de sortie. Vérifier sur une saga bien connue que le total est juste.
9. Masquer une collection : elle disparaît de l’onglet. La réafficher depuis Paramètres › Films.

**Collections manuelles**

10. « Nouvelle collection » : titre, description, puis ajouter quelques films.
11. Changer l’ordre à la souris, au doigt, puis avec ↑ et ↓. « Par date de sortie » puis « Mon ordre » : votre ordre revient.
12. Choisir l’affiche d’un film, puis envoyer une photo JPEG ou PNG (10 Mio au plus).
13. Depuis la page d’un film, l’ajouter à cette collection. Redémarrer le conteneur : tout est encore là.
14. Avec un film du dossier d’essai seulement : renommer son dossier, puis réindexer. Il reste dans la collection. S’il est « Introuvable », « Retrouver ce film » permet de le désigner.

**Catégories**

15. Films › Catégories : genres, décennies, années et pays. Regarder les affiches. Un choix ouvre sa page, avec son titre, sa grille et le nombre de films annoncé ; la Bibliothèque filtrée de même en donne autant.
16. Dans une catégorie, ouvrir un film loin dans la liste, puis revenir : la page est à la même hauteur. Avec plus de 8 pays, « Tous les pays » : chercher un nom sans ses accents.
17. Sur téléphone : l’onglet en cours est visible, les pages ne débordent pas.

**Performances**

18. Dans un terminal du serveur, une fois l’indexation finie, chaque ligne donne une page et son temps en secondes. Lancer deux fois et garder le second résultat :

    ```sh
    for p in "" bibliotheque collections categories "categories?genre=Drame"; do curl -s -o /dev/null -w "%{time_total} s  /x/films/$p\n" "http://127.0.0.1:47841/x/films/$p"; done
    ```

19. Mémoire et processeur, après cinq minutes sans activité, puis après avoir parcouru les pages :

    ```sh
    docker stats --no-stream mosaune-next
    ```

20. Lancer un film, le réduire en bandeau et parcourir Collections et Catégories : la vidéo continue sans coupure.

Il n’y a pas encore de mesure de référence sur un petit serveur ARM64 : ces chiffres serviront de point de départ. Noter aussi le nombre de films.

À rapporter : un nombre de films faux, un film absent d’une saga alors qu’il est présent, un portrait ou une affiche qui n’est pas le bon, un ordre perdu, une page lente, les chiffres des points 18 et 19.

## Version 0.15.3 : navigation continue et fuseau horaire

Passer à `0.15.3`. Même volume, aucun format ne change. Ajouter la variable `TZ` (voir [Fuseau horaire](#fuseau-horaire)). Retour arrière possible vers `0.15.2`.

1. **Version.** L’accueil affiche `0.15.3` et le fuseau choisi ; « Démarrage précédent » donne `0.15.2`. Films et TMDB sont toujours installés et en marche.
2. **Navigation.** Passer d’Accueil à Films, à une fiche, puis revenir : la barre latérale ne clignote pas, la page suivante apparaît d’un coup.
3. **Écran de chargement.** Ouvrir une fiche jamais ouverte : une boucle au centre, puis la fiche complète. Une fiche déjà connue s’ouvre sans elle.
4. **Clics rapprochés.** Ouvrir une fiche et cliquer aussitôt sur Accueil : la fiche ne s’affiche pas. « Précédent » ramène à la page d’avant.
5. **Bibliothèque.** Descendre loin, changer de disposition : les films restent, au même endroit. Changer le tri et le sens, puis revenir en arrière : chaque étape retrouve ses réglages.
6. **Lecture.** Lancer un film, le réduire en bandeau, naviguer : la vidéo continue. Couper le réseau un instant et changer de page : la vidéo et la page restent, un avis propose de réessayer.
7. **Pays des sorties.** Dans les réglages de TMDB, « Automatique » donne le pays du fuseau.

À rapporter : un clignotement, une page à moitié chargée, une position perdue, une lecture coupée, une heure fausse.

## Version 0.15.2 : Découvrir enrichi

Passer à `0.15.2`. Même volume. Les fiches TMDB déjà enregistrées restent affichées, puis sont redemandées une fois, en arrière-plan. Retour arrière possible vers `0.15.1` : elle redemande ces fiches à TMDB ; en attendant, les genres peuvent manquer. Films reconnus, titres, images et noms choisis ne changent pas.

1. **Version.** L’accueil affiche `0.15.2` ; « Démarrage précédent » donne `0.15.1`. Films et TMDB sont toujours installés et en marche.
2. **Mots-clés.** Dans les réglages de TMDB, cliquer sur « Vérifier les mots-clés » : un seul appel, avec la clé enregistrée. Noter le message affiché. S’ils manquent, seule la rangée de Noël ne pourra pas apparaître.
3. **Pays des sorties.** Dans les mêmes réglages : France par défaut.
4. **Découvrir.** Attendre quelques minutes, puis recharger : « Au cinéma », « Prochainement » (dates de sortie affichées) et « Populaires en ce moment » apparaissent si elles ont assez de films. Les films du serveur passent d’abord, sauf dans « Prochainement » ; les autres sont atténués et leur page n’a pas de bouton Lire.
5. **Rangées.** Dix au plus, sans longues répétitions. Recharger la page dans la journée ne les mélange pas ; le lendemain, certaines changent.
6. **Vitesse.** Ouvrir Découvrir plusieurs fois, dont une juste après le démarrage : la page s’ouvre sans attendre TMDB.
7. **Lecture et retour.** Ouvrir un film depuis une rangée de cinéma, revenir : même place, y compris pendant une lecture en bandeau.

À rapporter : un film présent sur le serveur annoncé comme absent, un lien vers un mauvais film, une date de sortie fausse, une rangée hors sujet, une page lente à s’ouvrir.

## Version 0.15.1 : menus déroulants et modes d’affichage

Passer à `0.15.1`. Même volume, aucun format ne change. Retour arrière possible vers `0.15.0` : si la liste était choisie, elle montre des affiches moyennes.

1. **Version.** L’accueil affiche `0.15.1` ; « Démarrage précédent » donne `0.15.0`. Films et TMDB sont toujours installés et en marche.
2. **Découvrir.** Il n’y a plus de lien « Tout voir » ; les flèches font toujours avancer les rangées.
3. **Menus.** Dans la Bibliothèque, ouvrir le tri et un filtre : la liste a les couleurs du thème. Essayer à la souris, puis au clavier (flèches, première lettre, Entrée, Échap). Un clic ailleurs la ferme.
4. **Affichage.** Essayer les quatre boutons : petites, moyennes et grandes affiches, liste. Le choix est gardé en revenant plus tard. Un film ouvert depuis la liste ramène à la même place.
5. **Téléphone.** Les menus s’utilisent au doigt et restent dans l’écran ; en liste, les détails passent sous le titre.
6. **Lecture.** Changer de tri ou d’affichage pendant une lecture en bandeau : la vidéo continue.

À rapporter : une liste coupée ou mal placée, un autre choix que celui désigné, un texte illisible dans un thème, une page lente à s’ouvrir.

## Version 0.15.0 : Découvrir et Bibliothèque

Passer à `0.15.0`. Même volume. Retour arrière possible vers `0.14.0` : elle ignore les deux nouveaux fichiers (`ajouts.json`, `resume-films.json`), qui restent sur le volume et resservent avec la 0.15.0. Titres modifiés, noms et portraits choisis ne changent pas.

1. **Version.** L’accueil affiche `0.15.0` ; « Démarrage précédent » donne `0.14.0`. Films et TMDB sont toujours installés et en marche.
2. **Découvrir.** Films s’ouvre sur des rangées d’affiches. La première s’appelle « Fichiers les plus récents » : la date d’ajout des films déjà présents est inconnue. Les autres rangées dépendent de la bibliothèque ; aucune n’est vide. Juste après la mise à jour, notes, genres et acteurs peuvent mettre une minute à arriver : recharger la page.
3. **Bibliothèque.** Le nombre de films est le bon. Essayer un tri, un filtre, puis un second : le nombre de résultats suit. « Réinitialiser les filtres » remet tout. Tri et taille des affiches sont gardés en revenant plus tard.
4. **Retour.** Défiler une rangée et la page, ouvrir un film, revenir avec « ← Films », puis avec le bouton Précédent : tout est à la même place. Recommencer pendant une lecture en bandeau : la vidéo continue.
5. **Ajout.** Ajouter un film, puis Réindexer (en bas de la Bibliothèque) : trié par date d’ajout, il est en tête. À partir de quatre ajouts, la première rangée devient « Ajoutés récemment ».
6. **Téléphone.** Découvrir et Bibliothèque tiennent dans la largeur ; les filtres s’utilisent au doigt.
7. **Rapidité.** Noter si l’ouverture de Découvrir ou d’un filtre paraît lente : les temps n’ont pas encore été mesurés sur ce matériel.

À rapporter : un film manquant ou en double, une position perdue au retour, une rangée sans rapport avec son titre, une page lente à s’ouvrir.

## Version 0.14.0 : rangées, lecture et personnalisation des personnes

Passer à `0.14.0`. Même volume. Retour arrière possible vers `0.13.0` : les pages des personnes y sont redemandées à TMDB, et les noms et portraits choisis pour des personnes n’y sont plus appliqués. Ils restent sur le volume et reviennent avec la 0.14.0.

1. **Version.** L’accueil affiche `0.14.0` ; « Démarrage précédent » donne `0.13.0`. Films et TMDB sont toujours installés et en marche.
2. **Rangées.** Sur ordinateur, dans la distribution d’un film : une flèche apparaît au survol, seulement vers où il reste du contenu. La molette fait avancer la rangée, même par petits pas et au-dessus d’une flèche ; au bout, la page défile.
3. **Lecture.** Le rond de lecture apparaît au survol de l’affiche et disparaît quand la souris la quitte. Sur téléphone, il n’est jamais affiché, et toucher l’affiche lance la lecture.
4. **Fiche d’une personne.** La biographie est à côté du portrait ; « Voir plus » n’apparaît que si elle dépasse. Celle de Vin Diesel ne commence plus par « Web recherché ».
5. **Modifier une personne.** Avec le bouton du portrait, changer seulement le nom pour le tri : le nom affiché ne change pas. Choisir ensuite un autre nom et un autre portrait : ils apparaissent sur sa page, dans la distribution et dans la recherche.
6. **Redémarrage.** Redémarrer le conteneur : ces choix sont toujours là. « Revenir aux informations de TMDB » les retire.

À rapporter : une rangée qui n’avance pas, un rond de lecture qui reste affiché, un choix perdu après redémarrage, un nom différent d’une page à l’autre.

## Version 0.13.0 : fiches des personnes et filtre Acteurs

Passer à `0.13.0`. Même volume. Retour arrière possible vers `0.12.0` : les fiches TMDB enregistrées par la 0.13.0 (format 5) y sont simplement redemandées à TMDB, et les pages des personnes enregistrées sont ignorées. Aucune donnée choisie par l’utilisateur ne change.

1. **Version.** L’accueil affiche `0.13.0` ; « Démarrage précédent » donne `0.12.0`. Films et TMDB sont toujours installés et en marche.
2. **Depuis un film.** Ouvrir la fiche d’un film (par exemple Fast X) et cliquer sur un acteur de la distribution : sa page s’ouvre avec le film et son rôle sous « Dans la bibliothèque » ; la biographie TMDB arrive ensuite en bas. Une fiche vue avant la mise à jour peut d’abord n’avoir aucun lien sur les noms : elle est renouvelée en arrière-plan en quelques minutes.
3. **Depuis la recherche.** Taper le nom de cet acteur dans la recherche (case « Acteurs » cochée) : il apparaît en tête, avec la coche de la bibliothèque, avant les autres résultats TMDB. Il ouvre la même adresse (`/x/films/personne/<numéro>`) et la même page qu’à l’étape 2.
4. **Titre long.** Sur téléphone, la fiche d’un film au titre long montre le titre entier, et Lire et Modifier restent sous l’affiche.

À rapporter : un nom de la distribution toujours sans lien après 10 minutes, deux adresses différentes pour la même personne, un acteur absent de la recherche.

## Version 0.12.0 : chargement des fiches Films

Passer à `0.12.0`. Même volume. Retour arrière possible vers `0.11.0` sans rien perdre : aucun format de données ne change.

1. **Version.** L’accueil affiche `0.12.0` ; « Démarrage précédent » donne `0.11.0`. Films et TMDB sont toujours installés et en marche.
2. **Fiche déjà vue.** Rouvrir la fiche d’un film déjà consultée : elle s’affiche aussitôt, sans petit trait d’attente, et Lire ne bouge pas.
3. **Fiche jamais vue.** Ouvrir un film jamais consulté : si TMDB tarde, un petit trait discret pulse sous le titre ; Lire et le retour à Films fonctionnent pendant l’attente. La fiche et l’affiche arrivent ensemble, sans déplacer Lire ni Modifier.
4. **Logo.** Sur un film avec un logo choisi, le logo prend la place du titre sans pousser les boutons.
5. **Croix de recherche.** Taper un mot dans la recherche : la croix pour effacer est aux couleurs du thème, en clair comme en sombre.

À rapporter : un trait d’attente qui reste affiché, un bouton qui saute, une fiche plus lente qu’en 0.11.0.

## Version 0.11.0 : liste de recherche unifiée, homonymes TMDB

Passer à `0.11.0`. Même volume. Retour arrière possible vers `0.10.0` sans rien perdre : aucun format de données ne change.

1. **Version.** L’accueil affiche `0.11.0` ; « Démarrage précédent » donne `0.10.0`. Films et TMDB sont toujours installés et en marche.
2. **Sources cochées.** Depuis la page Films, ouvrir le filtre de recherche : TMDB est coché (remplace le point 4 de la 0.10.0). Depuis l’accueil, toutes les sources restent cochées.
3. **Une seule liste.** Taper le titre d’un film de la bibliothèque : il apparaît en premier, avec une petite coche près du titre, sans sections « Bibliothèque » ni « Sur TMDB ». Les autres résultats rappellent « TMDB » sous le titre.
4. **Un film, une ligne.** Chercher un film associé à TMDB dont le titre local diffère (par exemple « Fast X ») : une seule ligne, avec le titre et l’affiche de la bibliothèque, qui ouvre sa fiche.
5. **Défilement.** Avec beaucoup de résultats : pas de barre visible ; la molette, le doigt et les flèches du clavier font défiler.
6. **Fiche d’un film hors bibliothèque.** Ouvrir un résultat TMDB sans coche : la page dit « Pas dans la bibliothèque. », ou signale sans lien un film de même titre pas encore associé.

À rapporter : un film en double dans la liste, une coche sur un film absent, un écran blanc, une recherche plus lente qu’en 0.10.0.

## Version 0.10.0 : correctifs de revue, crédits TMDB

Passer à `0.10.0`. Même volume. Retour arrière possible vers `0.9.0` sans rien perdre : aucun format de données ne change.

1. **Version.** L’accueil affiche `0.10.0` ; « Démarrage précédent » donne `0.9.0`. Films et TMDB sont toujours installés et en marche.
2. **Crédits.** Réglages TMDB : la section « Crédits » montre le logo TMDB, lisible en clair et en sombre ; il mène à themoviedb.org dans un nouvel onglet.
3. **Titre choisi.** Sur un film modifié dans « Modifier » (titre ou année), recharger la fiche : le titre et l’année choisis restent ; le titre TMDB apparaît dessous, « Sur TMDB : … », s’il diffère.
4. **Recherche dans Films.** Depuis la page Films, ouvrir le filtre de recherche : TMDB n’est pas coché. Le cocher : les résultats « Sur TMDB » reviennent.
5. **Années.** Choisir une année : les films de cette année apparaissent, même s’ils n’étaient pas parmi les premiers résultats.
6. **Frappe rapide.** Taper vite un titre, effacer, en taper un autre : seuls les résultats du dernier texte restent ; pendant l’attente, les anciens sont grisés et ne s’ouvrent pas.
7. **Fiche.** Sur grand écran puis sur téléphone, l’image de fond de la fiche passe sous l’arrondi de la barre, sans bande vide.
8. **Correspondance et images.** Dans « Modifier », choisir une affiche puis une correspondance : la bulle « Choix enregistré. » apparaît et le choix reste après rechargement.

À rapporter : un écran blanc, un message d’erreur inattendu, une recherche plus lente qu’en 0.9.0.

## Version 0.9.0 : recherche en direct, notifications

Passer à `0.9.0`. Même volume. Retour arrière possible vers `0.8.0` sans rien perdre.

1. **Fiche.** Distribution et films suggérés sont sous l’affiche, sur toute la largeur. Survoler la première affiche suggérée : son cadre n’est rogné ni en haut ni à gauche.
2. **Recherche.** « Rechercher » en haut de la barre, ou la touche `/`, ou Ctrl+K : un panneau s’ouvre. Taper quelques lettres : les résultats arrivent seuls, avec les affiches. Flèches bas/haut puis Entrée ouvrent un résultat ; Échap ferme.
3. **Barre réduite.** La loupe en haut ouvre le même panneau.
4. **Filtre.** Le bouton à droite du champ : cocher ou décocher Films, TMDB, choisir des années ; les résultats suivent tout de suite. Depuis la page Films, seul « Films » est coché : TMDB n’est interrogé que si on le coche.
5. **Sur TMDB.** Avec une clé, un titre que vous n’avez pas apparaît « Sur TMDB » et ouvre sa page Mosaune ; un titre que vous avez y est marqué « Dans la bibliothèque ».
6. **Liste des films.** Les affiches apparaissent pour les films déjà associés à TMDB (les autres gardent leur jaquette de couleur, le temps de la recherche en arrière-plan).
7. **Notifications.** Choisir une affiche dans « Modifier » : une petite bulle « Choix enregistré. » apparaît en haut puis disparaît ; elle reste tant que la souris est dessus ; un clic copie le texte ; recharger la page ne la remontre pas.

À rapporter : une recherche lente, un résultat mal classé, une bulle mal placée sur téléphone.

## Version 0.8.0 : recherche, films hors bibliothèque, fenêtre « Modifier » complète

Passer à `0.8.0`. Même volume. Retour arrière possible vers `0.7.0` : les correspondances et choix d’images (`films.json` de TMDB) y sont ignorés, et les fiches TMDB, gardées autrement, sont redemandées à TMDB par la 0.7.0.

Au premier démarrage avec une clé, TMDB cherche peu à peu la fiche de chaque film (quelques minutes pour une grande bibliothèque) : les suggestions deviennent justes au fur et à mesure.

1. **Recherche.** Un champ en haut de la barre latérale. Depuis Films, il annonce « Rechercher dans Films » et ne cherche que les films. Taper le début d’un mot suffit (« fast » trouve Fast X).
2. **Filtres.** Sur la page de résultats, la pastille « Films » se retire d’un clic ; « + Filtre » ouvre une fenêtre : type, années (de, à), tri. Barre réduite : une loupe mène à la recherche. Téléphone : le champ est sous la barre du haut.
3. **Suggestions justes.** Fast X (et tout film de la bibliothèque) doit apparaître « Dans la bibliothèque » dans les suggestions, même si son dossier porte un autre titre que TMDB.
4. **Films hors bibliothèque.** Cliquer une suggestion absente ouvre une page Mosaune pour ce film (affiche, résumé, distribution, ses propres suggestions), marquée « Pas dans la bibliothèque ». « Voir sur TMDB » ouvre toujours un nouvel onglet.
5. **Rangées.** Plus de barre de défilement : des flèches au survol, ou le doigt sur écran tactile.
6. **Modifier, onglets.** Général, Étiquettes (lecture seule), Affiche, Fond d’écran, Logo, Correspondance, Info. Choisir une affiche, un fond ou un logo puis « Enregistrer » : la fiche change. « Celle de TMDB » ou « Aucun » revient à l’état d’origine.
7. **Correspondance.** Sur un film mal reconnu : onglet Correspondance, chercher le bon titre, « Choisir ». La fiche change et ne sera plus remplacée automatiquement ; « Revenir à la recherche automatique » annule.

À rapporter : un film présent marqué absent (ou l’inverse), une image proposée qui ne s’affiche pas, et ce qui manque encore dans la recherche.

## Version 0.7.0 : modifier un film, suggestions, barre réductible

Passer à `0.7.0`. Même volume. Retour arrière possible vers `0.6.0` : les modifications de films sont ignorées par la 0.6.0, et réapparaissent si on revient à la 0.7.0.

1. **Boutons de lecture.** Le triangle est bien au centre du rond, sur la fiche comme au survol de l’affiche.
2. **Note.** À côté de l’étoile, une petite étiquette « TMDB » donne la source.
3. **Liens TMDB.** « Voir sur TMDB » et les liens de la mention s’ouvrent dans un nouvel onglet.
4. **Films suggérés.** Avec TMDB et une clé, une rangée d’affiches sous la distribution. Une fiche déjà vue se recharge une fois pour l’obtenir. Les films que vous avez passent en tête, marqués « Dans la bibliothèque », et ouvrent leur fiche Mosaune. Les autres sont atténués, marqués « Pas dans la bibliothèque », et ouvrent TMDB dans un nouvel onglet.
5. **Modifier.** Le bouton crayon ouvre une fenêtre : titre, titre pour le tri, année. Enregistrer : la fiche et la liste suivent, et la fiche TMDB est recherchée avec ces valeurs. C'est utile pour un film mal reconnu. Échap ou un clic à côté ferme la fenêtre. « Revenir aux informations du dossier » annule tout.
6. **Conflit.** Ouvrir la même fiche dans deux onglets, enregistrer dans le premier, puis dans le second : le second est refusé avec un message, rien n’est écrasé.
7. **Barre latérale.** Le bouton en haut à droite de la barre la réduit aux icônes (bulle d’aide au survol). Le choix reste après un rechargement. Sur téléphone, la barre reste en haut, sans ce bouton.

À rapporter : ce qui manque dans la fenêtre « Modifier », et les suggestions mal classées (présentes mais marquées absentes, ou l’inverse).

## Version 0.6.0 : fiche film

Passer à `0.6.0`. Même volume, même dossier d’essai. Retour arrière possible vers `0.5.0` : les fiches TMDB déjà enregistrées restent lisibles.

1. **Fiche.** Ouvrir un film : titre, puis « Réalisé par … », puis une ligne « année · durée · genres · ★ note ». Plus de tableau d’informations ni de taille de fichier en tête (elle reste dans « Fichier »).
2. **Lecture.** Le bouton rond (icône seule) lance le film. Survoler l’affiche : un rond de lecture apparaît, un clic lance aussi le film. Sur téléphone, le rond reste visible sur l’affiche.
3. **Distribution.** Avec TMDB et une clé : une rangée de portraits ronds avec nom et rôle, qui défile en largeur. Sans photo, les initiales s’affichent. Une fiche déjà vue avant la 0.6.0 se recharge une fois pour obtenir les photos.
4. **Fond.** Une image du film, estompée, derrière le haut de la fiche.
5. **Thèmes.** Les arrondis sont plus marqués ; vérifier que rien n’est coupé ou illisible dans chaque thème, en clair et en sombre.

À rapporter : ce qui manque encore sur la fiche, ce qui gêne, et tout bouton qui ne fait rien.

## Version 0.5.0 : interface et thèmes

Passer à `0.5.0`. Même volume, même dossier d’essai. Retour arrière possible vers `0.4.0` : les extensions installées et la clé TMDB restent. Seul le choix du thème, propre au navigateur, ne sert plus.

1. **Accueil.** La barre de gauche montre Accueil, Films et, sous « Réglages », TMDB si elle est installée. Les rubriques apparaissent aussi en tuiles.
2. **Apparence** (sur l’accueil). Essayer chaque thème, puis Clair, Sombre et « Comme l’appareil ». Le choix doit rester en changeant de page et après rechargement.
3. **Films.** Grille de jaquettes : titre et année sous chaque jaquette. Avec TMDB et une clé, la fiche montre l’affiche à la place de la jaquette.
4. **Fiche et lecture.** Lancer un film, passer en bandeau, naviguer avec la barre de gauche : la vidéo continue et le bandeau ne cache rien d’important.
5. **Téléphone.** Ouvrir Mosaune sur un téléphone : la barre passe en haut et défile en largeur.

À rapporter : le thème préféré (ou ce qui plaît dans chacun), ce qui est difficile à lire, et tout bouton qui ne fait rien.

## Version 0.4.0 : TMDB

Passer à `0.4.0`. Même volume, même vidéo d’essai. Retour arrière possible vers `0.3.1` (TMDB y est alors signalée « absente de cette version », Films reste utilisable).

Il faut une clé TMDB personnelle : sur themoviedb.org, compte → Paramètres → API. Le « jeton d’accès en lecture » ou la « clé API » conviennent. Ne la coller que dans Mosaune, jamais dans une issue ou un message.

1. Sur l’accueil, **Installer** TMDB. La rubrique « TMDB (réglages) » apparaît.
2. Ouvrir la fiche du film d’essai : une partie « Fiche TMDB » dit qu’aucune clé n’est enregistrée, avec un lien vers les réglages.
3. Dans les réglages, coller la clé puis **Vérifier et enregistrer**. Attendu : « Clé vérifiée par TMDB et enregistrée », et « Clé enregistrée : oui ». La clé n’est jamais réaffichée.
4. Renommer le dossier d’essai avec le titre et l’année d’un vrai film (par exemple `Le Fabuleux Destin d'Amélie Poulain (2001)`, avec le fichier renommé pareil), **Réindexer**, ouvrir la fiche : affiche, résumé, réalisation, distribution.
5. Lancer la lecture, passer en bandeau, revenir sur la fiche : la fiche TMDB se remplit et la vidéo continue.
6. **Retirer la clé** : les fiches déjà vues restent affichées. Retirer TMDB depuis l’accueil : la fiche redevient locale.

## Version 0.3.1 : correctifs du lecteur (#7, #8)

Passer à `0.3.1`. Rien d’autre ne change : même volume, même vidéo d’essai. Retour arrière possible vers `0.3.0`.

Essais utiles, avec une **vidéo d’essai plus longue** (plusieurs minutes, H.264 et AAC, libre d’utilisation) :

1. **Lecture longue (#7)** : lire la vidéo au moins 5 minutes d’affilée, avec quelques sauts dans la barre. Elle ne doit ni s’arrêter ni revenir en arrière.
2. **Pause longue (#7)** : mettre en pause 2 minutes, puis reprendre. La lecture repart au même endroit (un court chargement est normal).
3. **Formulaire sans réseau (#8, facultatif, sur tablette ou téléphone)** : ouvrir le bandeau (Réduire), aller sur Films, couper le Wi-Fi, cliquer **Réindexer**. Un avis doit dire que la demande a peut-être été traitée, avec « Vérifier la page » et « Renvoyer la demande ». Rien ne doit partir tout seul. Rétablir le Wi-Fi, cliquer **Vérifier la page** : la liste revient et la vidéo continue.

## Jalon 3 : lecteur vidéo

### Préparer la vidéo d’essai

Mettre dans le dossier médias d’essai une **vraie courte vidéo MP4 (H.264 et son AAC)** libre d’utilisation, pas un film d’une médiathèque personnelle :

```
<dossier-médias>/Film d'essai (2026)/Film d'essai (2026).mp4
```

Un fichier qui n’est pas une vraie vidéo n’est pas lu. Le lecteur l’indique par un message, sans faire semblant de lire.

### Passer à la version 0.3.0

Passer à `0.3.0`. Le volume `/media` du jalon 2 reste en place.

- Si Films était déjà installée, la 0.3.0 installe le lecteur vidéo au démarrage.
- Sinon, cliquer **Installer** sur Films : le lecteur vidéo s’installe avec. Sa ligne indique « Utilisée par Films : installée avec, elle partira en même temps ».

Vérifier aussi sur la page d’accueil : « Monté en lecture seule : **oui** ».

### Parcours à essayer (navigateur Chromium, sur PC ou tablette)

1. **Lire.** Films → le film → **Lire**. La vidéo s’ouvre en grand avec les commandes Mosaune : aucune barre du navigateur.
2. **Pause et reprise** avec le bouton, puis avec la touche Espace.
3. **Avancer** : cliquer au milieu de la barre, puis utiliser les flèches ← →. La position et la durée s’affichent à gauche et à droite de la barre.
4. **Volume** : la barre à côté du haut-parleur ; le haut-parleur coupe et rétablit le son.
5. **Plein écran** : le bouton à droite (ou F). En sortir avec le même bouton ou Échap : la vidéo continue au même endroit.
6. **Bandeau** : bouton **Réduire** (le trait). La vidéo continue en bas, avec un petit aperçu. Naviguer : **Films**, **Accueil**, la flèche retour du navigateur. La vidéo ne s’arrête pas.
7. **Aperçu** : cliquer l’aperçu dans le bandeau. La vidéo revient en grand au même instant.
8. **Fermer** : la croix. Le lecteur disparaît.

À rapporter : le navigateur et l’appareil, la ligne « Monté en lecture seule », le résultat de chaque étape (avec une capture en cas de souci) et, si la vidéo saccade ou ne démarre pas, la taille et l’origine du fichier (sans le joindre).

Retour arrière : remettre `0.2.1` reste possible. Cette version signale le lecteur comme « absent de cette version » ; Films y reste utilisable comme au jalon 2.

## Jalon 2 : extension Films (validé)

Le dossier médias d’essai est monté sur `/media`, en lecture seule. Mosaune ne fait que le **lire** : les fichiers doivent seulement être lisibles par tous (c’est le cas par défaut). Le titre et l’année viennent du nom du fichier ou de son dossier.

Depuis la 0.1.1, la 0.2.x a besoin de ce second montage. Le fichier compose le contient déjà ; dans une interface de NAS, ajouter un volume hôte → `/media` en **lecture seule**. La page indique le résultat : « Dossier médias : disponible » et « Monté en lecture seule : **oui** ». « non » signifie un montage en écriture (Mosaune n’y écrit pas, mais ce n’est pas la configuration voulue) ; « absent » signifie que le volume manque.

Parcours :

1. **Noyau vide.** La page affiche la version, « Aucune extension installée » et, sous Extensions, **Films : non installée** avec un bouton **Installer**.
2. **Installer Films.** La page revient avec un lien **Films** et « Films : installée ».
3. **Voir le film.** Films → « 1 film(s) ». **Réindexer** : même film. La fiche montre l’année et le chemin du fichier.
4. **Retirer Films.** Le lien Films disparaît ; `…/x/films/` répond « 404 page not found ».
5. **Redémarrer** le conteneur : la page du noyau s’ouvre, sans rubrique.

Retirer Films efface son index (dans le dossier de données) ; depuis la 0.16.0, seulement si on le demande. Les médias ne sont jamais touchés. Retour arrière vers `0.1.1` possible : elle ignore la liste des extensions et l’index de Films, et garde l’instance.

## Jalon 1 : mise à jour et retour arrière (validé)

Validé sur un serveur ARM64 de test avec 0.1.0 → 0.1.1 → 0.1.0, selon la méthode de « Changer de version ».

## Si l’image ne se télécharge pas

L’image est publiée sur GitHub Container Registry, en accès public. En cas de refus d’accès, le signaler : le paquet `mosaune-next` doit rester **public** (GitHub → **Packages** → `mosaune-next` → **Package settings**).
