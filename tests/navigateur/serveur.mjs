// Serveur d’essai des pages Films : le vrai noyau, une source fictive et des
// films synthétiques (serveur-fiche). À lancer depuis la racine, avec Go.

import { spawn, spawnSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

export function preparer() {
  const dossier = mkdtempSync(join(tmpdir(), "mosaune-films-"));
  const binaire = join(dossier, process.platform === "win32" ? "serveur.exe" : "serveur");
  const construit = spawnSync("go", ["build", "-o", binaire, "./tests/navigateur/serveur-fiche"], { stdio: "inherit", env: { ...process.env, CGO_ENABLED: "0" } });
  if (construit.status !== 0) process.exit(1);
  const lances = [];
  return {
    demarrer(...args) {
      const proc = spawn(binaire, args, { stdio: ["pipe", "pipe", "inherit"] });
      lances.push(proc);
      return new Promise((resoudre, rejeter) => {
        let texte = "";
        const minuterie = setTimeout(() => rejeter(new Error(`le serveur d’essai ne démarre pas : ${texte}`)), 60000);
        proc.stdout.on("data", (d) => {
          const m = (texte += d).match(/PRET (http:\/\/\S+)/);
          if (m) resoudre((clearTimeout(minuterie), m[1]));
        });
        proc.on("exit", (c) => rejeter(new Error(`le serveur d’essai s’est arrêté (${c})`)));
      });
    },
    async arreter() {
      await Promise.all(lances.map((proc) => new Promise((r) => (proc.exitCode !== null ? r() : (proc.once("exit", r), proc.stdin.end("\n"))))));
      rmSync(dossier, { recursive: true, force: true });
    },
  };
}
