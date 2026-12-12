# Instance d’essai sur CasaOS 0.4.15

Cette instance sert à essayer les jalons. Elle a son propre port (**47841**) et son propre dossier de données. Depuis le jalon 2, elle lit aussi un **petit dossier d’essai**, monté en lecture seule. Elle n’a pas accès à ta médiathèque et ne touche pas à l’ancienne application Mosaune (port 47831).

## Comment arrivent les versions

1. Une version est publiée en poussant une étiquette Git `vX.Y.Z` sur ce dépôt.
2. GitHub lance les tests, construit les images amd64 et arm64 et les démarre. Il essaie aussi le parcours Films (installation, film du dossier d’essai, redémarrage, retrait, redémarrage). Il lit enfin une vidéo synthétique dans un vrai navigateur sans fenêtre : commandes, plein écran, bandeau pendant la navigation.
3. Pour arm64, il essaie aussi la mise à jour depuis la version précédente publiée, puis le retour arrière, sur un même volume. À chaque étape, il vérifie séparément la version affichée, la version de création et le démarrage précédent.
4. Seulement ensuite, l’image reçoit son numéro : `ghcr.io/car-lito/mosaune-next:X.Y.Z`.

Un numéro publié n’est jamais remplacé. Avant de publier, le registre doit répondre clairement que le numéro est libre. Si la réponse est incertaine (incident, accès refusé), la publication s’arrête. De même, si une version précédente existe mais ne peut pas être téléchargée, la publication s’arrête : seule la toute première version est essayée seule.

Le NAS ne change jamais de version seul. Tu choisis quand il se met à jour, en changeant le numéro dans CasaOS. Il n’y a pas d’étiquette « latest ».

## Préparer le dossier de données (une fois)

Le serveur tourne sans droits administrateur (utilisateur 65532). Un dossier créé depuis l’interface de CasaOS appartient à l’administrateur : la page affiche alors « permission refusée » (constaté sur le Pi le 11 décembre 2026). Pour cette instance d’essai, régler les droits dans un terminal du NAS :

```sh
sudo mkdir -p /DATA/AppData/mosaune-next/data
sudo chown 65532:65532 /DATA/AppData/mosaune-next/data
sudo chmod 700 /DATA/AppData/mosaune-next/data
```

C’est déjà fait sur l’instance du jalon 1 : son dossier de données sert tel quel.

**À prévoir pour l’installation grand public :** Mosaune devra s’installer depuis CasaOS sans passer par le terminal. La façon de préparer les droits du dossier sans affaiblir le conteneur reste à choisir et à essayer sur CasaOS 0.4.15.

## Version 0.5.0 : interface et thèmes

Remplacer le numéro par `0.5.0` dans les **Paramètres**. Même volume, même dossier d’essai. Retour arrière possible vers `0.4.0` : les extensions installées et la clé TMDB restent. Seul le choix du thème, propre au navigateur, ne sert plus.

1. **Accueil.** La barre de gauche montre Accueil, Films et, sous « Réglages », TMDB si elle est installée. Les rubriques apparaissent aussi en tuiles.
2. **Apparence** (sur l’accueil). Essayer chaque thème, puis Clair, Sombre et « Comme l’appareil ». Le choix doit rester en changeant de page et après rechargement.
3. **Films.** Grille de jaquettes : titre et année sous chaque jaquette. Avec TMDB et une clé, la fiche montre l’affiche à la place de la jaquette.
4. **Fiche et lecture.** Lancer un film, passer en bandeau, naviguer avec la barre de gauche : la vidéo continue et le bandeau ne cache rien d’important.
5. **Téléphone.** Ouvrir Mosaune sur un téléphone : la barre passe en haut et défile en largeur.

À rapporter : le thème préféré (ou ce qui plaît dans chacun), ce qui est difficile à lire, et tout bouton qui ne fait rien.

## Version 0.4.0 : TMDB

Remplacer le numéro par `0.4.0` dans les **Paramètres**. Même volume, même vidéo d’essai. Retour arrière possible vers `0.3.1` (TMDB y est alors signalée « absente de cette version », Films reste utilisable).

Il faut une clé TMDB personnelle : sur themoviedb.org, compte → Paramètres → API. Le « jeton d’accès en lecture » ou la « clé API » conviennent. Ne la colle que dans Mosaune, jamais dans une issue ou un message.

1. Sur l’accueil, **Installer** TMDB. La rubrique « TMDB (réglages) » apparaît.
2. Ouvrir la fiche du film d’essai : une partie « Fiche TMDB » dit qu’aucune clé n’est enregistrée, avec un lien vers les réglages.
3. Dans les réglages, coller la clé puis **Vérifier et enregistrer**. Attendu : « Clé vérifiée par TMDB et enregistrée », et « Clé enregistrée : oui ». La clé n’est jamais réaffichée.
4. Renommer le dossier d’essai avec le titre et l’année d’un vrai film (par exemple `Le Fabuleux Destin d'Amélie Poulain (2001)`, avec le fichier renommé pareil), **Réindexer**, ouvrir la fiche : affiche, résumé, réalisation, distribution.
5. Lancer la lecture, passer en bandeau, revenir sur la fiche : la fiche TMDB se remplit et la vidéo continue.
6. **Retirer la clé** : les fiches déjà vues restent affichées. Retirer TMDB depuis l’accueil : la fiche redevient locale.

## Version 0.3.1 : correctifs du lecteur (#7, #8)

Remplacer le numéro par `0.3.1` dans les **Paramètres**. Rien d’autre ne change : même volume, même vidéo d’essai. Retour arrière possible vers `0.3.0`.

Essais utiles, avec une **vidéo d’essai plus longue** (plusieurs minutes, H.264 et AAC, que tu as le droit d’utiliser) :

1. **Lecture longue (#7)** : lire la vidéo au moins 5 minutes d’affilée, avec quelques sauts dans la barre. Elle ne doit ni s’arrêter ni revenir en arrière.
2. **Pause longue (#7)** : mettre en pause 2 minutes, puis reprendre. La lecture repart au même endroit (un court chargement est normal).
3. **Formulaire sans réseau (#8, facultatif, sur tablette ou téléphone)** : ouvrir le bandeau (Réduire), aller sur Films, couper le Wi-Fi, cliquer **Réindexer**. Un avis doit dire que la demande a peut-être été traitée, avec « Vérifier la page » et « Renvoyer la demande ». Rien ne doit partir tout seul. Rétablir le Wi-Fi, cliquer **Vérifier la page** : la liste revient et la vidéo continue.

## Jalon 3 : lecteur vidéo

### Préparer la vidéo d’essai

Remplacer le fichier du dossier d’essai par une **vraie courte vidéo MP4 (H.264 et son AAC)** que tu as le droit d’utiliser, pas un film de ta médiathèque. Garder le même nom, avec l’application **Fichiers** de CasaOS :

```
/DATA/AppData/mosaune-next/media/Film d'essai (2026)/Film d'essai (2026).mp4
```

Un fichier qui n’est pas une vraie vidéo n’est pas lu. Le lecteur l’indique par un message, sans faire semblant de lire.

### Passer à la version 0.3.0

Dans CasaOS → application Mosaune (essai) → **Paramètres**, remplacer le numéro par `0.3.0`. Le volume `/media` du jalon 2 reste en place.

- Si Films était déjà installée, la 0.3.0 installe le lecteur vidéo au démarrage.
- Sinon, cliquer **Installer** sur Films : le lecteur vidéo s’installe avec. Sa ligne indique « Utilisée par Films : installée avec, elle partira en même temps ».

Vérifier aussi sur la page d’accueil : « Monté en lecture seule : **oui** » (contrôle reporté du jalon 2).

### Parcours à essayer (dans Brave, sur PC ou tablette)

1. **Lire.** Films → le film → **Lire**. La vidéo s’ouvre en grand avec les commandes Mosaune : aucune barre du navigateur.
2. **Pause et reprise** avec le bouton, puis avec la touche Espace.
3. **Avancer** : cliquer au milieu de la barre, puis utiliser les flèches ← →. La position et la durée s’affichent à gauche et à droite de la barre.
4. **Volume** : la barre à côté du haut-parleur ; le haut-parleur coupe et rétablit le son.
5. **Plein écran** : le bouton à droite (ou F). En sortir avec le même bouton ou Échap : la vidéo continue au même endroit.
6. **Bandeau** : bouton **Réduire** (le trait). La vidéo continue en bas, avec un petit aperçu. Naviguer : **Films**, **Accueil**, la flèche retour du navigateur. La vidéo ne s’arrête pas.
7. **Aperçu** : cliquer l’aperçu dans le bandeau. La vidéo revient en grand au même instant.
8. **Fermer** : la croix. Le lecteur disparaît.

### Ce qu’il faut rapporter

- le navigateur et l’appareil utilisés ;
- la ligne « Monté en lecture seule » ;
- pour chaque étape 1 à 8 : réussie ou non, avec une capture en cas de souci ;
- si la vidéo saccade ou ne démarre pas : la taille et l’origine du fichier (sans le joindre).

### Retour arrière

Remettre `0.2.1` reste possible. Cette version signale le lecteur comme « absent de cette version » et ignore le reste ; Films y reste utilisable comme au jalon 2.

## Jalon 2 : extension Films (validé)

### Préparer le dossier d’essai

Chemin sur le NAS : `/DATA/AppData/mosaune-next/media`. Mosaune ne fait que **lire** ce dossier ; il n’a pas besoin de droits particuliers, seulement que les fichiers soient lisibles par tous (c’est le cas par défaut).

Y mettre un seul petit fichier vidéo, par exemple avec l’application **Fichiers** de CasaOS :

```
/DATA/AppData/mosaune-next/media/Film d'essai (2026)/Film d'essai (2026).mp4
```

Le titre et l’année viennent du nom du fichier (ou de son dossier). Au jalon 2, le contenu n’est pas lu. Pour le jalon 3 (lecture), prendre dès maintenant une courte vidéo MP4 (H.264/AAC) que tu as le droit d’utiliser, et pas un film de ta médiathèque.

### Passer à la version 0.2.1 avec le dossier d’essai

Utiliser la 0.2.1. Dans la 0.2.0, le bouton **Installer** affichait « Demande refusée » dans le navigateur (#5).

Depuis la 0.2.0 avec le volume `/media` déjà ajouté, il suffit de remplacer le numéro par `0.2.1` dans les Paramètres. Depuis la 0.1.1, la version a besoin d’un second montage, `/media`, en lecture seule :

1. CasaOS → application Mosaune (essai) → **Paramètres**.
2. Remplacer le numéro de l’image par `0.2.1`.
3. Ajouter un volume : hôte `/DATA/AppData/mosaune-next/media`, conteneur `/media`, en **lecture seule** si l’option est proposée.
   - Si les Paramètres permettent d’importer un fichier compose, coller plutôt [`casaos/docker-compose.yml`](casaos/docker-compose.yml) : il contient déjà ce montage en lecture seule.
4. Enregistrer, puis ouvrir `http://<adresse-du-nas>:47841/`.

La page indique elle-même le résultat du montage :
- « Dossier médias : disponible » ;
- « Monté en lecture seule : **oui** ».

Si elle affiche « non », le dossier est monté en écriture. Mosaune n’y écrit pas, mais ce n’est pas la configuration voulue : le signaler avec une capture des Paramètres. Si elle affiche « absent », le volume n’a pas été ajouté.

### Parcours à essayer

1. **Noyau vide.** La page affiche `Version : 0.2.1`, « Aucune extension installée » et, sous Extensions, **Films : non installée** avec un bouton **Installer**. Il n’y a pas de rubrique.
2. **Installer Films.** Cliquer **Installer**. La page revient avec un lien **Films** en haut et « Films : installée ».
3. **Voir le film.** Cliquer **Films** : « 1 film(s) » et « Film d’essai (2026) ». Cliquer **Réindexer** : la page revient avec le même film. Cliquer le titre : la fiche montre l’année et le chemin du fichier.
4. **Retirer Films.** Revenir à l’accueil, cliquer **Retirer**. Le lien Films disparaît. L’ancienne adresse `…/x/films/` répond « 404 page not found ».
5. **Redémarrer.** Dans CasaOS, redémarrer l’application. La page du noyau s’ouvre, toujours sans rubrique, avec « Aucune extension installée ».

Facultatif : installer Films, redémarrer l’application, et vérifier que la rubrique et le film sont toujours là.

Retirer Films efface son index (dans le dossier de données), jamais les médias.

### Ce qu’il faut rapporter

- le numéro saisi et la façon dont le volume `/media` a été ajouté (champ des Paramètres ou import compose) ;
- la ligne « Monté en lecture seule » ;
- une capture à chaque étape du parcours (1 à 5) ;
- tout message d’erreur de CasaOS ou de la page.

### Retour arrière

Remettre le numéro `0.1.1` reste possible : la 0.1.1 ignore la liste des extensions et l’index de Films, et garde l’instance. Le montage `/media` peut rester, la 0.1.1 ne le lit pas.

## Jalon 1 : mise à jour et retour arrière (validé)

Validé sur le Pi le 11 décembre 2026 avec 0.1.0 → 0.1.1 → 0.1.0. La méthode reste la même pour les versions suivantes :

1. CasaOS → application Mosaune (essai) → **Paramètres**.
2. Dans le champ de l’image Docker, remplacer le numéro (le *tag*).
3. Enregistrer. CasaOS télécharge l’image et relance le conteneur avec le même dossier de données.
4. Recharger la page. « Instance créée le … avec la version 0.1.0 » ne change pas ; « Démarrage précédent » donne la version d’avant.

Le fichier `instance.json` reste lisible par toutes les versions. Plus tard, quand Mosaune aura une vraie base de données, le retour arrière devra être vérifié séparément pour chaque changement de format.

## Si l’image ne se télécharge pas

L’image est publiée sur GitHub Container Registry, en accès public. Si CasaOS signale un refus d’accès, le signaler : le paquet `mosaune-next` doit rester **public** (GitHub → profil → **Packages** → `mosaune-next` → **Package settings**).
