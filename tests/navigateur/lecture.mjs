// Boutons Lire d’une page et état réel du lecteur, dans un vrai navigateur :
// fiche du film en cours, autre fiche, retour arrière, bandeau, fin, erreur,
// fermeture. Le vrai programme, avec deux films synthétiques.
//
//   node tests/navigateur/lecture.mjs [navigateur]
//
// À lancer depuis la racine du dépôt, avec Go.

import { spawn, spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { attendre, ouvrir } from "./cdp.mjs";

const dossier = mkdtempSync(join(tmpdir(), "mosaune-lecture-"));
const [media, donnees] = [join(dossier, "media"), join(dossier, "donnees")];
const binaire = join(dossier, process.platform === "win32" ? "mosaune.exe" : "mosaune");
const go = (...args) => spawnSync("go", args, { stdio: "inherit", env: { ...process.env, CGO_ENABLED: "0" } }).status === 0 || process.exit(1);
go("build", "-o", binaire, "./cmd/mosaune");
const LONG = "Film long (2020)", AUTRE = "Autre film (2021)", ILLISIBLE = "Film illisible (2022)";
for (const nom of [LONG, AUTRE, ILLISIBLE]) mkdirSync(join(media, nom), { recursive: true });
go("run", "./scripts/mp4-essai", join(media, LONG, `${LONG}.mp4`), "60");
go("run", "./scripts/mp4-essai", join(media, AUTRE, `${AUTRE}.mp4`), "20");
writeFileSync(join(media, ILLISIBLE, `${ILLISIBLE}.mp4`), "pas une vidéo");
mkdirSync(donnees);
writeFileSync(join(donnees, "extensions.json"), JSON.stringify({ format: 1, installed: ["lecteur", "films"].map((id) => ({ id, installed: new Date().toISOString() })) }));
const port = await new Promise((r) => {
  const s = createServer().listen(0, "127.0.0.1", () => {
    const p = s.address().port;
    s.close(() => r(p));
  });
});
const base = `http://127.0.0.1:${port}`;
const serveur = spawn(binaire, ["-addr", `127.0.0.1:${port}`, "-data", donnees, "-media", media], { stdio: "ignore" });

let fermer = async () => {};
try {
  let films = [];
  for (let i = 0; i < 200 && films.length < 3; i++) {
    await attendre(50);
    try {
      films = JSON.parse(readFileSync(join(donnees, "extensions", "films", "index.json"))).films;
    } catch {}
  }
  const fiche = (nom) => `/x/films/fiche/${films.find((f) => `${f.title} (${f.year})` === nom).id}`;
  const ouvert = await ouvrir("Lecture", process.argv[2]);
  fermer = ouvert.fermer;
  const { page } = ouvert;
  await page.envoyer("Emulation.setDeviceMetricsOverride", { width: 1280, height: 800, deviceScaleFactor: 1, mobile: false });
  await page.envoyer("Runtime.enable");
  const erreurs = [];
  page.ws.addEventListener("message", (ev) => {
    const m = JSON.parse(ev.data);
    if (m.method === "Runtime.exceptionThrown") erreurs.push(m.params.exceptionDetails.exception?.description || m.params.exceptionDetails.text);
  });
  const capture = async (nom) => {
    if (!process.env.CAPTURES) return;
    await attendre(400);
    writeFileSync(join(process.env.CAPTURES, `${nom}.png`), Buffer.from((await page.envoyer("Page.captureScreenshot")).data, "base64"));
  };

  const L = `document.querySelector("mosaune-lecteur")`;
  const V = `${L}.video`;
  const commande = (c) => `${L}.shadowRoot.querySelector('[data-commande="${c}"]')`;
  // Dans l’arbre du lecteur : vu de la page, il couvre ses propres boutons.
  const presser = (c) => page.cliquer(commande(c), { cache: true });
  const LIRE = `document.querySelector("main:not([inert]) #lire")`, AFFICHE = `document.querySelector(".mosaune-fiche-affiche")`;
  const mode = (m, quoi) => page.jusqua(`${L}?.getAttribute("mode") === "${m}"`, quoi);
  // Ce que la page montre, et ce que le lecteur fait.
  const ETAT = `JSON.stringify((() => { const l = ${LIRE}, a = ${AFFICHE}; return [l.dataset.mosauneLecture || "", l.getAttribute("aria-label"), l.title, getComputedStyle(l, "::before").maskImage.match(/([a-z]+)\\.svg/)?.[1], a.getAttribute("aria-label"), getComputedStyle(a.querySelector(".mosaune-rond-lecture"), "::before").maskImage.match(/([a-z]+)\\.svg/)?.[1]]; })())`;
  const LU = (titre) => ["", "Lire", "Lire", "lecture", `Lire ${titre}`, "lecture"];
  const EN_COURS = (nom) => ["en-cours", "Pause", "Pause", "pause", `Mettre en pause ${nom}`, "pause"];
  const EN_PAUSE = (nom) => ["en-pause", "Reprendre", "Reprendre", "lecture", `Reprendre ${nom}`, "lecture"];
  const montre = (voulu, quoi) => page.jusqua(`${ETAT} === ${JSON.stringify(JSON.stringify(voulu))}`, quoi, 10000, ETAT);
  const place = (chemin) => page.jusqua(`location.pathname === "${chemin}" && !!${LIRE} && !document.querySelector("main[data-mosaune-preparation], main[data-mosaune-arrive]")`, `page ${chemin}`);
  const aller = async (chemin) => {
    // Par un lien de Mosaune : la page change sur place.
    await page.eval(`(() => { const a = document.createElement("a"); a.href = "${chemin}"; document.querySelector("main").append(a); a.click(); return true; })()`);
    await place(chemin);
  };

  await page.aller(base + fiche(LONG));
  await page.jusqua(`!!customElements.get("mosaune-lecteur")`, "lecteur prêt");
  await page.eval(`(window.__doc = 1, true)`);
  await montre(LU("Film long"), "avant la lecture : Lire");
  await page.cliquer(LIRE);
  await mode("grand", "Lire ouvre en grand");
  await page.jusqua(`${V}.currentTime > 0.3`, "la vidéo avance");
  await presser("reduire");
  await mode("bandeau", "bandeau");
  await montre(EN_COURS(LONG), "fiche du film en cours : Pause");
  await capture("pause");

  // Depuis la fiche : pause, puis reprise au même instant, toujours en bandeau.
  await page.cliquer(LIRE);
  await page.jusqua(`${V}.paused`, "Pause met en pause");
  await montre(EN_PAUSE(LONG), "fiche : Reprendre");
  await capture("reprendre");
  const instant = await page.eval(`${V}.currentTime`);
  await page.cliquer(AFFICHE);
  await page.jusqua(`!${V}.paused`, "l’affiche reprend la lecture");
  const apres = await page.eval(`({ t: ${V}.currentTime, mode: ${L}.getAttribute("mode") })`);
  page.verifier(apres.t >= instant && apres.t < instant + 2 && apres.mode === "bandeau", "reprise au même instant, le bandeau reste", { instant, ...apres });
  await montre(EN_COURS(LONG), "fiche : Pause de nouveau");

  // Depuis le bandeau et le clavier du lecteur.
  await presser("lecture");
  await montre(EN_PAUSE(LONG), "pause du bandeau : la fiche suit");
  await presser("lecture");
  await montre(EN_COURS(LONG), "lecture du bandeau : la fiche suit");
  await page.eval(`(${V}.pause(), true)`);
  await montre(EN_PAUSE(LONG), "pause venue d’ailleurs : la fiche suit");
  await page.cliquer(LIRE);
  await montre(EN_COURS(LONG), "reprise");

  // Une autre fiche, puis le retour arrière.
  await aller(fiche(AUTRE));
  await montre(LU("Autre film"), "autre fiche : Lire");
  page.verifier(await page.eval(`window.__doc === 1 && !${V}.paused`), "le premier film continue");
  await page.eval(`(history.back(), true)`);
  await place(fiche(LONG));
  await montre(EN_COURS(LONG), "retour arrière : Pause");
  await aller(fiche(AUTRE));
  await presser("lecture");
  await page.jusqua(`${V}.paused`, "pause pendant une autre fiche");
  await montre(LU("Autre film"), "autre fiche, pause : toujours Lire");
  await page.eval(`(history.back(), true)`);
  await place(fiche(LONG));
  await montre(EN_PAUSE(LONG), "retour arrière : Reprendre");

  // Lire un autre film le remplace.
  await aller(fiche(AUTRE));
  await page.cliquer(LIRE);
  await mode("grand", "autre film : en grand");
  await page.jusqua(`${V}.currentTime > 0.3 && ${V}.src.endsWith(${LIRE}.dataset.src.split("/").pop())`, "l’autre film avance");
  await presser("reduire");
  await montre(EN_COURS(AUTRE), "sa fiche : Pause");

  // Fin de lecture, puis nouvelle lecture depuis le début.
  await page.eval(`(${V}.currentTime = 19.5, true)`);
  await page.jusqua(`${V}.ended`, "fin de la vidéo");
  await montre(LU("Autre film"), "fin : Lire");
  page.verifier((await page.eval(`${commande("lecture")}.getAttribute("aria-label")`)) === "Lecture", "fin : le bandeau propose Lecture");
  await page.cliquer(LIRE);
  await mode("grand", "relire : en grand");
  await page.jusqua(`!${V}.paused && !${V}.ended && ${V}.currentTime < 5`, "relu depuis le début");

  // Fermer.
  await presser("fermer");
  await page.jusqua(`!${L}`, "lecteur fermé");
  await montre(LU("Autre film"), "fermé : Lire");

  // Un fichier illisible n’est jamais montré en lecture, et se retente.
  await aller(fiche(ILLISIBLE));
  await page.cliquer(LIRE);
  await page.jusqua(`${L}?.hasAttribute("erreur")`, "illisible : erreur dite");
  await presser("reduire");
  await montre(LU("Film illisible"), "illisible : Lire");
  await page.cliquer(LIRE);
  await mode("grand", "illisible : le message revient en grand");
  await page.jusqua(`${L}.hasAttribute("erreur") && !${L}.message.hidden`, "illisible : redemandé, même message");
  await presser("fermer");
  page.verifier(erreurs.length === 0, "aucune erreur de script", erreurs);
  console.log("Lecture : réussi.");
} finally {
  await fermer();
  await new Promise((r) => (serveur.exitCode !== null ? r() : (serveur.once("exit", r), serveur.kill())));
  rmSync(dossier, { recursive: true, force: true });
}
