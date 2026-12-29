# Paramètres

Une seule page réunit les réglages : `/parametres`, ouverte par l’engrenage de la barre latérale.

| Rubrique | Adresse | Appartient à |
|---|---|---|
| Général | `/parametres` | noyau : version, instance, fuseau horaire, dossier médias |
| Apparence | `/parametres/apparence` | noyau : thème, clair ou sombre (ce navigateur) |
| rubriques des extensions | celle de l’extension, par exemple `/x/tmdb/` | chaque extension |
| Extensions | `/parametres/extensions` | noyau : installer, retirer |

Une rubrique n’existe qu’avec un réglage réel.

## Ajouter une rubrique

Une extension déclare une section de type `SectionSettings` (`extension.Section`). Elle garde sa page, ses formulaires, ses révisions et ses données ; le noyau ne connaît aucun de ses réglages. La coquille reconnaît l’adresse et dessine la liste des rubriques autour de la page. La rubrique disparaît avec l’extension.

La page commence par `mosaune-entete` avec un seul `h1`, le nom de la rubrique, puis des blocs `mosaune-panneau`.

## Portée

`Section.Scope` dit à qui s’applique la rubrique :

- `ScopeServer` (par défaut) : tout le serveur ;
- `ScopeBrowser` : ce navigateur seul, ce que la liste indique.

Une valeur inconnue compte comme `ScopeServer`. D’autres portées (utilisateur, bibliothèque) viendront avec les comptes. Il n’y a pas encore de comptes : toute personne qui atteint le port peut changer les réglages.

## Retirer une extension

| | Extension nommée | Extensions qui partent avec elle |
|---|---|---|
| Pages | arrêtées aussitôt | arrêtées aussitôt |
| Secrets (clé, mot de passe) | **toujours effacés** | **toujours effacés** |
| Autres données | conservées, ou effacées si la case est cochée | toujours conservées |

Les fichiers médias ne sont jamais touchés. Une mise à jour ou un redémarrage n’efface rien.

**Données conservées.** Elles restent à leur place, `extensions/<id>` dans le volume ; réinstaller l’extension les retrouve. La liste des extensions les annonce et permet de les effacer, même si cette version de Mosaune n’a plus l’extension. Leur taille n’est pas calculée. Un dossier vide n’est pas gardé.

**Confirmation.** Le formulaire porte une empreinte des installations montrées. Le serveur la vérifie sous le même verrou que le retrait. Une extension réinstallée, une autre liste de départs ou un redémarrage la rendent périmée : rien n’est fait (409) et la page revient avec des confirmations à jour. La case d’effacement est décochée à chaque ouverture de la fenêtre ; sans JavaScript, elle reste inactive. Champs acceptés : `confirmation` et `donnees=effacer` ; tout autre champ ou valeur est refusé (400).

**Interruption.** Ce qui reste à effacer est écrit dans `extensions.json` (`pending`) en même temps que le retrait, avant tout effacement. Après une coupure ou une erreur du disque, Mosaune termine au démarrage suivant, ou avant de réinstaller l’extension ; s’il ne peut pas, il refuse l’installation et le dit. Une demande qui nomme autre chose qu’un fichier placé directement dans le dossier de l’extension est invalide : rien n’est effacé, la page le signale et propose d’effacer les données.

Tant qu’un effacement attend, `extensions.json` est au format 2 ; il revient au format 1 une fois tout terminé. Si cette dernière écriture échoue, le démarrage suivant s’en charge.

**Effacements confinés.** Tout effacement, secrets compris, passe par `internal/core/confined.go` : il ouvre un par un les dossiers du volume, `extensions` puis `<id>`, sans suivre de lien. Si l’un d’eux est un lien, ou si un autre emplacement y est monté (Linux), rien n’est effacé. Il en va de même sous Linux quand la liste des montages (`/proc/self/mountinfo`) ne peut pas être lue ou comprise. Un retrait qui devrait effacer quelque chose est alors refusé avant tout changement ; une demande en attente le reste jusqu’à ce qu’un dossier ordinaire soit remis en place.

**Secrets.** Une extension déclare ses fichiers secrets dans `Manifest.Secrets` : nom du fichier, et nom à montrer. Le noyau ne les lit jamais. Il efface aussi une copie temporaire `.<fichier>-*.tmp` laissée par une écriture interrompue. Le système de fichiers décide si deux noms qui ne diffèrent que par la casse sont le même fichier : `CLE.JSON` est effacé là où il se lit aussi `cle.json`. Les noms sont gardés dans `extensions.json`, pour une image qui n’aurait plus l’extension.

**Retour à la 0.15.3.** Elle laisse les données conservées en place et les retrouve à la réinstallation. Mais un retrait fait depuis la 0.15.3 efface **toutes** les données de l’extension, sans confirmation.

Cas exceptionnel : Mosaune a été coupé pendant un effacement, puis la 0.15.3 est démarrée. Elle ne lit pas le format 2 : **aucune extension n’est disponible** et toute installation est refusée, sans rien modifier. Redémarrer la nouvelle version termine l’effacement et rend le format 1 ; le retour à la 0.15.3 est ensuite possible.

## Accueil

Il montre les rubriques et ce qui ne va pas, avec un lien vers la page des paramètres qui l’explique.

## Contrôles

Les identifiants `version`, `created-with`, `previous-version`, `first-start`, `zone`, `media` et `media-read-only` de Général, et ceux de la liste des extensions, sont lus par les contrôles d’image. `scripts/test-image.sh` lit l’accueil des versions qui n’ont pas de paramètres. Essai de navigateur : `tests/navigateur/parametres.mjs`.
