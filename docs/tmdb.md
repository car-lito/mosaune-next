# TMDB

L’extension `tmdb` (`extensions/tmdb`) complète la fiche locale d’un film avec les données de TMDB : titre, titre original, date de sortie, durée, genres, réalisation, distribution avec photos, note, résumé, affiche et image de fond. Elle remplit les emplacements que la page de Films déclare (voir `extension.FilmDetails`). Elle fournit la capacité `fiche-film`. Films ne l’exige pas : sans elle, ou sans clé, la fiche locale et la lecture restent identiques.

This product uses the TMDB API but is not endorsed or certified by TMDB. La mention figure sur la page de réglages et sous chaque fiche, avec un lien vers TMDB.

## Clé

- Chaque propriétaire utilise **sa propre clé**, gratuite, créée dans les réglages d’un compte TMDB (rubrique API). Mosaune accepte la clé API (v3, 32 caractères hexadécimaux) ou le jeton d’accès en lecture (v4).
- Seuls les espaces autour du texte collé sont retirés ; la clé n’est pas autrement modifiée.
- La clé est vérifiée auprès de TMDB avant d’être enregistrée. Une clé refusée, ou une vérification impossible, n’est pas enregistrée.
- Elle est stockée dans le dossier de données de l’extension (`cle.json`, lisible par le seul processus), n’est jamais réaffichée ni écrite dans le journal, et disparaît quand on retire l’extension.
- Formulaires : champs attendus seulement, un champ vide ne retire pas la clé (bouton « Retirer la clé » à part), et chaque page porte un numéro de révision. Une page affichée avant un changement de clé est refusée (« La clé a changé… »).
- Il n’y a pas encore de comptes : toute personne qui atteint le port peut remplacer ou retirer la clé, comme elle peut installer une extension.

## Recherche et fiches

- La recherche utilise le titre et l’année affichés par Films : ceux du nom du dossier, ou ceux corrigés par l’utilisateur avec le bouton « Modifier » de la fiche. Le premier résultat de TMDB **de la même année** est retenu ; une autre année n’est pas prise pour le bon film. Sans année, le premier résultat est retenu.
- Langue : français (`fr-FR`).
- Les réponses sont gardées dans le volume : 30 jours pour une fiche trouvée, 1 jour pour « aucun film correspondant ». Une erreur (TMDB injoignable, clé refusée, pause demandée) est affichée et jamais gardée. Si une fiche plus ancienne existe, elle reste affichée avec la date et la raison de l’échec.
- Une recherche commencée avant un changement ou un retrait de la clé n’enregistre pas son résultat.
- Retirer la clé garde les fiches déjà enregistrées ; aucune nouvelle demande n’est faite sans clé.
- Les images (affiches, fonds, portraits) passent par Mosaune (`/x/tmdb/affiche/…`) : les pages n’acceptent aucune image d’un autre site. Elles sont gardées dans le volume ; seules des images JPEG ou PNG reconnues par leur contenu sont servies.
- Seuls `api.themoviedb.org` et `image.tmdb.org` sont appelés, en HTTPS, sans suivre de redirection, avec des réponses de taille bornée et au plus une demande toutes les 50 ms.

## Dans la page d’un film

Films ajoute `<div data-mosaune-fiche-film data-titre="…" data-annee="…" data-bibliotheque="…">` et charge `fiche.js` quand un fournisseur de `fiche-film` est installé. Le script demande le fragment de fiche à l’extension et l’insère sans exécuter de code. Il fonctionne aussi pendant la navigation sur place avec le bandeau du lecteur.

- **Note** : la note des membres de TMDB, sur 10, suivie de l’étiquette « TMDB » qui en donne la source.
- **Liens vers TMDB** : ils s’ouvrent dans un nouvel onglet (`target="_blank" rel="noopener noreferrer"`), Mosaune reste ouvert.
- **Films suggérés** : les recommandations de TMDB pour ce film, ou ses films similaires quand il n’en a pas (12 au plus, fiche au format 3). Le script demande ensuite à la bibliothèque (adresse `data-bibliotheque`, contrat dans `extension.FilmDetails`) lesquels elle possède. Films compare le titre ou le titre original, sans casse, accents ni ponctuation, et l’année quand les deux la connaissent. Les films présents passent en tête, marqués « Dans la bibliothèque », et mènent à leur fiche. Les autres sont atténués, marqués « Pas dans la bibliothèque », et mènent à TMDB. Sans réponse de la bibliothèque, aucun état n’est affiché.

## Essais

- `go test ./extensions/tmdb` : formulaire de clé (champs inconnus, vide, forme, refus par TMDB, révision périmée, retrait, clé jamais réaffichée, permissions du fichier), fiches (choix par année, contenu échappé, cache, absence d’appel sans clé, erreurs non gardées), recherche interrompue par le retrait de la clé, affiches (noms refusés, contenu non image), erreurs réseau sans clé ni adresse. Toutes les réponses viennent d’un faux TMDB local : aucune vraie clé n’est utilisée.
- `scripts/test-films.sh` : sur l’image Docker, installation et retrait de TMDB sans clé, emplacement de la fiche, certificats racine présents dans l’image.

## Pas encore fait

- Choisir directement un autre résultat TMDB pour un film mal reconnu. En attendant, corriger son titre ou son année avec « Modifier » relance la recherche.
- Choisir l’affiche ou l’image de fond parmi celles de TMDB.
- Séries (capacité séparée, à venir avec l’extension Séries).
