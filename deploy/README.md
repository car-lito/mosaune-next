# Instance d’essai sur CasaOS 0.4.15 (jalon 1)

Cette instance sert seulement à vérifier les mises à jour. Elle a son propre port (**47841**) et son propre dossier de données. Elle n’a **aucun accès aux médias**. Elle ne touche pas à l’ancienne application Mosaune (port 47831).

## Comment arrivent les versions

1. Une version est publiée en poussant une étiquette Git `vX.Y.Z` sur ce dépôt.
2. GitHub lance les tests, construit les images amd64 et arm64 et les démarre.
3. Pour arm64, il essaie aussi la mise à jour depuis la version précédente publiée, puis le retour arrière, sur un même volume. À chaque étape, il vérifie séparément la version affichée, la version de création et le démarrage précédent.
4. Seulement ensuite, l’image reçoit son numéro : `ghcr.io/car-lito/mosaune-next:X.Y.Z`.

Un numéro publié n’est jamais remplacé. Avant de publier, le registre doit répondre clairement que le numéro est libre. Si la réponse est incertaine (incident, accès refusé), la publication s’arrête. De même, si une version précédente existe mais ne peut pas être téléchargée, la publication s’arrête : seule la toute première version est essayée seule. Le numéro affiché par la page désigne donc toujours la même image, essayée avec la précédente.

Le NAS ne change jamais de version seul. Tu choisis quand il se met à jour, en changeant le numéro dans CasaOS. Il n’y a pas d’étiquette « latest ».

## Préparer le dossier de données (une fois)

Le serveur tourne sans droits administrateur (utilisateur 65532). Un dossier créé depuis l’interface de CasaOS appartient à l’administrateur : la page affiche alors « permission refusée » (constaté sur le Pi le 11 décembre 2026). Pour cette instance d’essai, régler les droits dans un terminal du NAS :

```sh
sudo mkdir -p /DATA/AppData/mosaune-next/data
sudo chown 65532:65532 /DATA/AppData/mosaune-next/data
sudo chmod 700 /DATA/AppData/mosaune-next/data
```

**À prévoir pour l’installation grand public :** Mosaune devra s’installer depuis CasaOS sans passer par le terminal. La façon de préparer les droits du dossier sans affaiblir le conteneur reste à choisir et à essayer sur CasaOS 0.4.15. Elle ne fait pas partie du jalon 1.

Sans cette préparation, la page s’ouvre quand même, mais elle affiche « Problème : … permission refusée » au lieu des informations de l’instance.

## Installer la version A

1. Dans CasaOS : App Store → **Custom Install** (installation personnalisée) → **Import**.
2. Coller le contenu de [`casaos/docker-compose.yml`](casaos/docker-compose.yml). Il installe la version `0.1.0`.
3. Installer, puis ouvrir `http://<adresse-du-nas>:47841/`.

La page doit afficher :
- `Version : 0.1.0` ;
- « Instance créée le … avec la version 0.1.0 » ;
- « Démarrage précédent : aucun : premier démarrage de cette instance ».

## Passer à la version B

1. CasaOS → application Mosaune (essai) → **Paramètres**.
2. Dans le champ de l’image Docker, remplacer le numéro (le *tag*) `0.1.0` par le nouveau, par exemple `0.1.1`.
3. Enregistrer. CasaOS télécharge l’image et relance le conteneur avec le même dossier de données.
4. Recharger la page. Elle doit afficher :
   - `Version : 0.1.1` ;
   - toujours « créée … avec la version 0.1.0 » ;
   - « Démarrage précédent : version 0.1.0 ».

## Revenir à la version A

Même manipulation, avec le numéro `0.1.0`. La page doit afficher :
- `Version : 0.1.0` ;
- « créée … avec la version 0.1.0 » ;
- « Démarrage précédent : version 0.1.1 ».

« Démarrage précédent » prouve que le même volume a été conservé à chaque étape. Le fichier `instance.json` reste lisible par toutes les versions 0.1.x. Plus tard, quand Mosaune aura une vraie base de données, le retour arrière devra être vérifié séparément pour chaque changement de format.

## Ce qu’il faut rapporter

Pour chaque étape (A, B, A) :
- le numéro saisi dans CasaOS ;
- la version affichée ;
- la ligne « Démarrage précédent » ;
- tout message d’erreur de CasaOS.

Une capture de la page suffit.

## Si l’image ne se télécharge pas

L’image est publiée sur GitHub Container Registry. À la première publication, un nouveau paquet y est **privé** par défaut. Son propriétaire doit le rendre public une fois :
- GitHub → profil → **Packages** → `mosaune-next` → **Package settings** → **Change visibility** → **Public**.

Sinon, CasaOS ne peut pas le télécharger sans identifiants.
