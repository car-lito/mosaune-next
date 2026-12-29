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

## Accueil

Il montre les rubriques et ce qui ne va pas, avec un lien vers la page des paramètres qui l’explique.

## Contrôles

Les identifiants `version`, `created-with`, `previous-version`, `first-start`, `zone`, `media` et `media-read-only` de Général, et ceux de la liste des extensions, sont lus par les contrôles d’image. `scripts/test-image.sh` lit l’accueil des versions qui n’ont pas de paramètres. Essai de navigateur : `tests/navigateur/parametres.mjs`.
