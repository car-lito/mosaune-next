# Lecteur vidéo

Le lecteur est une extension à part, `lecteur` (`extensions/lecteur`). Elle fournit la capacité `lecteur-video`. Films en a besoin : l’installer installe aussi le lecteur, et le lecteur part avec Films s’il avait été installé pour lui. Séries utilisera la même capacité, donc le même lecteur. Une autre extension qui fournit `lecteur-video` peut le remplacer sans toucher aux familles.

## Ce que fait la première version

- Le navigateur décode la vidéo dans un élément `<video>` sans l’attribut `controls` : sa barre de lecture n’apparaît jamais. Son menu contextuel, qui proposerait « afficher les commandes », est désactivé sur la vidéo.
- Commandes Mosaune :
  - lecture et pause ;
  - position et durée ;
  - barre de position (clic, glisser, clavier) ;
  - son coupé et volume, mémorisés dans le navigateur ;
  - plein écran ;
  - réduction dans un bandeau ;
  - fermeture.
- **Bandeau** : en changeant de page dans Mosaune, la vidéo continue en bas de l’écran, avec un aperçu, le titre, la position, la lecture et la pause. Cliquer l’aperçu rouvre la vidéo en grand au même instant. C’est le même élément vidéo qui continue : rien n’est rechargé.
- **Boutons de la page** : ceux du film ouvert suivent la lecture réelle. En cours, le triangle devient deux barres et un clic met en pause ; en pause, un clic reprend. Le lecteur ne change pas de place : le bandeau reste un bandeau. Film fini, en erreur ou lecteur fermé : ils redeviennent « Lire », qui ouvre la vidéo en grand. Les boutons des autres films restent « Lire ».
- **File de lecture** : voir [plus bas](#file-de-lecture).
- **Clavier** :
  - Espace ou K : lecture et pause ;
  - ← et → : 5 secondes en arrière ou en avant ;
  - J et L : 10 secondes en arrière ou en avant ;
  - ↑ et ↓ : volume ;
  - M : couper le son ;
  - F : plein écran ;
  - Maj+N et Maj+P : vidéo suivante et précédente d’une file ;
  - Échap : bandeau.

  Les deux barres se règlent aussi aux flèches, à Début, Fin et Page.
- **Formats** : un fichier que le navigateur ne sait pas lire affiche un message clair. La lecture n’est jamais présentée comme réussie.

Le navigateur ne connaît pas tout Mosaune : la navigation sans rechargement vient du noyau (`/noyau/mosaune.js`). Tant qu’un élément marqué `data-mosaune-persistant` est présent, ce script charge les pages et envoie les formulaires sur place. Sans lecteur ouvert, liens et formulaires restent ordinaires.

- **Formulaires pendant la lecture** : une demande d’action (Réindexer, Installer…) n’est jamais renvoyée automatiquement. Si sa réponse se perd, le serveur l’a peut-être déjà traitée : un avis le dit et propose « Vérifier la page » (simple rechargement) ou « Renvoyer la demande » (un envoi par clic). Une demande dépassée par un clic plus récent est abandonnée sans suite. Une réponse d’erreur en texte brut est affichée dans le même avis.
- **Transfert du fichier** : le noyau limite chaque réponse à 30 secondes, ce qui protège les pages ordinaires. Un film peut prendre plus longtemps sur une connexion lente : le fichier est donc servi par `extension.ServeMedia`, où la limite ne court qu’entre deux envois. Le transfert continue tant qu’il avance, s’arrête après 30 secondes sans progrès, et s’arrête aussi dès que le navigateur abandonne ou que l’extension est retirée.

## File de lecture

Capacité `file-lecture` (`extension.VideoQueue`), fournie par le même lecteur. Une extension qui possède des vidéos peut en faire lire plusieurs à la suite :

- elle donne la liste avec `extension.WriteQueue` : titre, puis pour chaque vidéo son adresse, son type, son titre et son affiche. 1000 vidéos au plus, adresses de ce serveur seulement ;
- sa page pose un bouton `data-mosaune-file="<adresse de la liste>"`, seulement si un lecteur fournit la capacité. Le bouton suit ensuite l’état réel : Pause, Reprendre.

Une adresse qui répond 404 (collection supprimée depuis l’affichage de la page) donne « Cette liste n’est plus disponible ». Les [collections de Films](films.md#tout-lire) proposent leur file.

- **Une demande, au clic**. Puis plus rien n’est demandé au serveur pour la file. Ni le fichier suivant ni les affiches ne sont chargés d’avance ; celles du panneau le sont à son ouverture, au fil du défilement. `file.js` et `enchainement.js` sont chargés à la première file.
- **Liste vide, en échec ou trop lente** (15 s, scripts et feuille de style compris) : dit, et ce qui est en lecture continue. Une seule demande à la fois, la plus récente. Toute commande de lecture donnée entre-temps (lecture, pause, déplacement, autre vidéo) ou la fermeture du lecteur l’abandonne ; un passage automatique, le volume ou le panneau, non.
- **Durée de vie** : l’onglet et le lecteur. La file suit la navigation, le bandeau et le plein écran ; fermer le lecteur ou recharger la page l’efface.
- **Fin d’une vidéo** : la suivante dans 5 secondes, avec « Lire maintenant » et « Annuler ». Annuler garde la file et rien ne passe plus seul. Reprendre, se déplacer dans la vidéo ou en changer annule aussi le décompte. Atteindre la fin en pause ne le lance pas.
- **Précédent** revient au début après 5 secondes de lecture, sinon à la vidéo d’avant.
- **Lire une vidéo de la file** depuis sa page mène à sa place. En lire une autre, ou lancer une autre file, met la file de côté : « Rétablir la file » rend sa vidéo et sa position, en pause, même si elle ne se lit plus. Une seule est gardée ; elle reste proposée dans le panneau.
- **Erreurs** : le serveur dit si le fichier existe encore. Disparu : la suivante aussitôt, avec un avis. Format non lu : la suivante après le décompte. Trois échecs de suite, ou panne du serveur : la file s’arrête et garde sa place. Une vidéo lue, ou un choix à la main, remet le compte à zéro.
- **Lecture refusée par le navigateur** sans clic : la vidéo suivante est prête, en pause, et la page le dit.

## Thèmes

Le thème sobre est `/noyau/theme.css`. Il ne déclare que des jetons. Un thème peut changer :

- **les couleurs et les espacements** : jetons `--mosaune-*` et `--mosaune-video-*` ;
- **la disposition** : `--lecteur-zones-grand` et `--lecteur-colonnes-grand`, `--lecteur-zones-bandeau` et `--lecteur-colonnes-bandeau`, au format des zones de grille CSS. Les zones disponibles sont `lecture position barre duree muet volume plein-ecran reduire agrandir fermer`, plus `video titre` pour le bandeau. Avec une file, les mêmes jetons suivis de `-file` (`--lecteur-zones-grand-file`…) ont en plus les zones `precedent suivant file`. Le test dans le navigateur inverse ainsi l’ordre des commandes ;
- **chaque élément** : par `mosaune-lecteur::part(…)`, par exemple `::part(bouton lecture)`, `::part(barre)`, `::part(icone-lecture)`. Une icône peut être masquée et remplacée par un dessin du thème (`::part(bouton lecture)::before`).

La politique de sécurité des pages interdit les styles et scripts intégrés à la page : un thème est un fichier servi par Mosaune.

## Choix de la base

La première version n’embarque pas de lecteur tiers. Elle dessine ses commandes au-dessus du moteur multimédia du navigateur (`HTMLMediaElement`). Il s’agit d’un fichier de 26 Kio sans dépendance (`lecteur.js`) et de sa feuille de style (6 Kio). La première file de lecture charge 24 Kio de plus (`file.js`, `enchainement.js`, `enchainement.css`).

Bases examinées le 11 décembre 2026 :

| Base | Licence | État | Pourquoi pas maintenant |
|---|---|---|---|
| Video.js 10 (`@videojs/html`) | Apache-2.0 | Réécriture qui réunit Video.js, Plyr, Vidstack et Media Chrome. Stable depuis le 1er octobre 2026, version 10.9.0 le 11 décembre. | Neuf versions mineures en dix semaines : l’interface bouge encore. Le paquet fait 14 Mo décompressés avec sept paquets internes. À réévaluer quand son rythme se sera posé. |
| Media Chrome | MIT | 4.19.5 du 12 novembre 2026 | Son équipe travaille désormais sur Video.js 10, qui le remplace. Les versions s’espacent et le dépôt n’a pas de politique de sécurité publiée. |
| Vidstack | MIT | 1.15.7 | Fusionné dans Video.js 10. |
| Plyr | MIT | 3.8.5 | Interface imposée, difficile à redisposer entièrement. Dépend de polyfills. |

Ce choix tient les critères de #6 :

- **Licence** : le code est celui du projet, sans licence tierce à suivre.
- **Correctifs de sécurité** : il n’y a pas de dépendance à surveiller. Le décodage reste celui du navigateur, mis à jour avec lui.
- **Poids** : le paquet est léger, ce qui compte sur un petit serveur ARM.
- **Contrôle de l’interface** : toutes les commandes visibles sont celles de Mosaune.

Pour les qualités multiples et les pistes audio, le moteur prévu est **hls.js** :

- licence Apache-2.0, sans dépendance, politique de sécurité publiée ;
- version 1.7.5 du 8 décembre 2026 ;
- il ne fournit pas d’interface, seulement la lecture adaptative, sous nos commandes.

Il ne sera ajouté qu’avec un serveur qui produit réellement plusieurs flux. Remplacer la base reste possible : c’est une autre extension qui fournit `lecteur-video`.

## Formats : lecture directe ou traitement sur le serveur

« Direct » signifie que le navigateur lit le fichier tel quel, sans travail du serveur. C’est le cas du premier parcours (MP4 H.264/AAC).

| Élément | Lecture directe (navigateurs Chromium : Chrome, Brave, Chromium de Raspberry Pi OS) | Sinon |
|---|---|---|
| Conteneur MP4, M4V, WebM | oui | — |
| Conteneur MOV | souvent, si les codecs sont pris en charge | remuxage |
| Conteneur MKV | non garanti | **remuxage** en MP4 ou HLS, sans réencodage, léger |
| Conteneurs AVI, MPEG-TS, MPEG-PS | non | remuxage, ou transcodage si le codec l’exige |
| Vidéo H.264 8 bits | oui | — |
| Vidéo VP8, VP9 | oui | — |
| Vidéo AV1 | oui, en logiciel | peut être trop lourd pour un Pi (à mesurer) |
| Vidéo HEVC (H.265) | seulement avec un décodeur matériel exposé au navigateur ; à mesurer sur Raspberry Pi | **transcodage** |
| Vidéo H.264 10 bits, MPEG-2, MPEG-4 partie 2 (DivX, Xvid), VC-1 | non | **transcodage** (lourd) |
| Audio AAC, MP3, Opus, Vorbis, FLAC | oui | — |
| Audio AC-3, E-AC-3, DTS, TrueHD | non dans Chrome et Brave | **conversion audio seule**, modérée |
| Sous-titres WebVTT, SRT | oui après conversion SRT → WebVTT, triviale | — |
| Sous-titres image (PGS, VobSub) | non | incrustation = transcodage vidéo (lourd) |

Trois niveaux de traitement serveur :

1. **Remuxage** : on change de conteneur sans recalculer les images. Faible coût, possible sur un Pi.
2. **Conversion audio seule** : coût modéré.
3. **Transcodage vidéo** : coûteux. Le Raspberry Pi 5 n’a pas d’encodeur H.264 matériel. Le Pi 4 en a un, limité. Rien ne sera promis sans mesure sur le matériel, et aucun succès ne sera affiché à la place d’une conversion absente.

## Options prévues

Chaque option ne s’affiche que si elle a un effet réel sur le média et l’appareil (critère de #6).

- **Image dans l’image** : l’API Document Picture-in-Picture (navigateurs Chromium de bureau) place nos propres commandes dans la fenêtre flottante. L’image dans l’image classique imposerait celles du navigateur. Bouton affiché seulement si l’API existe.
- **Pistes audio** : en lecture directe, Chrome et Brave n’exposent pas le choix de piste (`audioTracks` reste expérimental). Le choix passera par le serveur : remuxage en HLS avec une variante audio par piste, lue par hls.js. Bouton affiché s’il y a au moins deux pistes réellement sélectionnables.
- **Qualités** : seulement si le serveur produit plusieurs qualités (transcodage), donc pas sans mesure sur Raspberry Pi. Bouton affiché si au moins deux qualités existent.
- **Chapitres** : lus dans les métadonnées MP4 ou MKV par le serveur, servis en piste WebVTT de chapitres. Repères sur la barre et menu dès qu’un fichier en contient.
- **Autres codecs** : les traitements du tableau ci-dessus, du moins coûteux au plus coûteux.

## Essais

- `node tests/navigateur/lecture.mjs [navigateur]` : boutons de la page et état réel, avec deux films synthétiques : fiche du film en cours, autre fiche, retour arrière, bandeau, fin, erreur, fermeture.
- `node tests/navigateur/file.mjs [navigateur] [partie]` : la file, donnée par une famille fictive (`serveur-file`).
- `node tests/navigateur/tout-lire.mjs [navigateur]` : « Tout lire » des collections de Films, modifiées ou supprimées entre l’affichage et le clic.
- `go test ./...` : routes du lecteur, du fichier servi par plages (`Range`) et des capacités entre extensions. `internal/extension/media_test.go` vérifie, avec une limite réduite à 300 ms, qu’un transfert lent mais actif n’est pas coupé (fichier entier et plage), que le même transfert sans `ServeMedia` l’est, qu’un client qui ne lit plus est abandonné et qu’une annulation, côté client ou côté serveur, arrête l’envoi.
- `node tests/navigateur/lecteur.mjs <adresse> [navigateur]` : parcours complet dans un vrai navigateur sans fenêtre, piloté par son protocole de débogage, sans dépendance :
  - Films installe le lecteur ;
  - lecture, pause et reprise ;
  - clic sur la barre et flèches ;
  - volume et son coupé ;
  - plein écran ;
  - bandeau pendant la navigation, retour par l’aperçu au même instant ;
  - clavier et retour arrière ;
  - disposition changée par un jeton ;
  - formulaire envoyé avec le bandeau : réponse perdue après traitement (avis, aucun second envoi, Vérifier puis Renvoyer), échec tardif après une autre navigation (rien ne reprend).

  La vidéo d’essai est synthétique (`go run ./scripts/mp4-essai`). Le navigateur sans fenêtre refuse le plein écran qu’accorde une fenêtre ordinaire ; le test l’autorise par le protocole, puis clique vraiment le bouton.
- `scripts/test-lecteur.sh` : le même parcours sur l’image Docker, avec `/media` en lecture seule. La CI le lance pour amd64 et arm64.
