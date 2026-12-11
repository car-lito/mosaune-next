# Historique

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
- **Pages de la 0.1.0** (sans repères) : leurs deux lignes de volume sont lues chacune à partir de sa propre paire `<dt>`/`<dd>`. Données de test capturées depuis la 0.1.0. Une première tentative de publication de la 0.1.1 (commit 2b1fdc4) s’est arrêtée sur ce point pendant l’essai arm64, avant l’attribution du numéro. Le numéro n’avait jamais été publié : l’étiquette Git `v0.1.1` a été déplacée sur le correctif (fd5f134), puis la publication a réussi.
- **Tests.** Une page où seule la valeur du démarrage précédent est fausse échoue, même si « version 0.1.0 » figure sur la ligne de création. Une version de création fausse échoue aussi.
- **Essai sur le Pi de la 0.1.0** (rapporté par le propriétaire) :
  - démarrage validé sous CasaOS 0.4.15 ;
  - le dossier créé par CasaOS donnait « permission refusée » ; après correction des droits, l’instance est enregistrée ;
  - création de référence : 11 décembre 2026, 12:18:07 UTC.
- **Grand public.** Installer depuis CasaOS sans terminal est noté comme exigence à venir.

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
  - Images amd64 et arm64 (sous émulation) démarrées comme sur le NAS : version servie, page, santé, arrêt propre.
  - Étiquette `vX.Y.Z` : l’image est envoyée d’abord sous `sha-<commit>`, puis essayée telle que téléchargée (arm64). Si une version précédente est publiée, l’essai fait aussi mise à jour puis retour arrière sur un même volume. Ensuite seulement, le numéro `X.Y.Z` est attribué. Un numéro existant est refusé.
- **CasaOS 0.4.15** : `deploy/casaos/docker-compose.yml` (port 47841, volume propre, aucun média, racine en lecture seule, aucun privilège) et [guide](deploy/README.md). Mise à jour et retour arrière par changement du numéro dans CasaOS.
