# Instance d’essai sur CasaOS 0.4.15

Cette instance sert à essayer les jalons. Elle a son propre port (**47841**) et son propre dossier de données. Au jalon 2, elle lit aussi un **petit dossier d’essai**, monté en lecture seule. Elle n’a pas accès à ta médiathèque et ne touche pas à l’ancienne application Mosaune (port 47831).

## Comment arrivent les versions

1. Une version est publiée en poussant une étiquette Git `vX.Y.Z` sur ce dépôt.
2. GitHub lance les tests, construit les images amd64 et arm64 et les démarre. Il essaie aussi le parcours Films : installation, film du dossier d’essai, redémarrage, retrait, redémarrage.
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

## Jalon 2 : extension Films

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
