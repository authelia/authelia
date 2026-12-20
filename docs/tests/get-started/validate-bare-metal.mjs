// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

// Checks Authelia accepts the configuration the get started guide writes for every bare-metal combination, with the
// secret files at the paths that system's service reads them from. Runs every configuration in one Authelia container.
// Usage: node tests/get-started/validate-bare-metal.mjs [--image <ref>]

import { spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { parse } from "yaml";
import { assemble, combinations } from "../../assets/js/get-started/assemble.js";

const args = process.argv.slice(2);
const image = args[0] === "--image" ? args[1] : "authelia/authelia:4.40.0";
const data = parse(readFileSync(new URL("../../data/getstarted.yaml", import.meta.url), "utf8"));

// The secret file variables each system's service is started with.
const systemd = (picks) => Object.fromEntries([...assemble(data, "systemd", picks, {}).matchAll(/^Environment=([A-Z_]+)=(.+)$/gm)].map((m) => [m[1], m[2]]));
// NixOS sets the module's secrets.* options and environmentVariables to files under the unit's credentials folder.
const NIX_SECRETS = { sessionSecretFile: "AUTHELIA_SESSION_SECRET_FILE", storageEncryptionKeyFile: "AUTHELIA_STORAGE_ENCRYPTION_KEY_FILE", jwtSecretFile: "AUTHELIA_IDENTITY_VALIDATION_RESET_PASSWORD_JWT_SECRET_FILE" };
const nixos = (picks) => {
  const text = assemble(data, "nixos", picks, {});
  const credentials = text.match(/credentials = "([^"]+)";/)[1];
  return Object.fromEntries([...text.matchAll(/^ {4}(secrets|environmentVariables)\.([A-Za-z_]+) = "([^"]+)";$/gm)].map((m) => [m[1] === "secrets" ? NIX_SECRETS[m[2]] : m[2], m[3].replace("${credentials}", credentials)]));
};
// FreeBSD's rc script sources the env file the guide writes, and runs Authelia with the template filter on.
const freebsd = (picks) => Object.fromEntries([...assemble(data, "authelia-env", picks, {}).matchAll(/^([A-Z_]+)=(.+)$/gm)].map((m) => [m[1], m[2]]));
const ENV = { debian: systemd, arch: systemd, nixos, freebsd };
const FLAGS = { freebsd: " --config.experimental.filters template" };

const dir = mkdtempSync(join(tmpdir(), "gs-validate-"));
mkdirSync(join(dir, "configs"));
const seen = new Map();
for (const picks of combinations(data).filter((p) => p.deployment === "bare-metal")) {
  const text = assemble(data, "configuration", picks, {});
  const env = ENV[picks.install](picks);
  const key = JSON.stringify([text, env]);
  if (seen.has(key)) continue;
  const name = `${String(seen.size).padStart(3, "0")}`;
  const config = parse(text);
  const files = Object.values(env);
  const dirs = [config.notifier.filesystem.filename, config.storage.local?.path].filter(Boolean).map((p) => p.replace(/\/[^/]+$/, ""));
  writeFileSync(join(dir, "configs", `${name}.yml`), text);
  writeFileSync(
    join(dir, "configs", `${name}.sh`),
    [
      ...dirs.map((d) => `mkdir -p '${d}'`),
      ...files.map((f) => `mkdir -p "$(dirname '${f}')"; [ -f '${f}' ] || printf 'insecure_secret_value_that_is_more_than_sixty_four_characters_long_for_every_secret' > '${f}'`),
      config.authentication_backend?.file ? `mkdir -p "$(dirname '${config.authentication_backend.file.path}')"; printf 'users: {}\\n' > '${config.authentication_backend.file.path}'` : "",
      `env ${Object.entries(env)
        .map(([k, v]) => `${k}='${v}'`)
        .join(" ")} authelia validate-config --config /work/configs/${name}.yml${FLAGS[picks.install] ?? ""}`,
    ].join("\n"),
  );
  seen.set(key, picks);
}
const names = Object.fromEntries([...seen.values()].map((p, i) => [String(i).padStart(3, "0"), p]));

const script = `set -eu
for f in /work/configs/*.sh; do
  if ! out="$(sh "$f" 2>&1)"; then printf 'FAIL %s\\n%s\\n' "$(basename "$f" .sh)" "$out"; fi
done
echo done`;

const r = spawnSync("docker", ["run", "--rm", "-v", `${dir}:/work`, "--entrypoint", "sh", image, "-c", script], { encoding: "utf8" });
rmSync(dir, { recursive: true, force: true });
const out = `${r.stdout || ""}${r.stderr || ""}`;
if (r.status !== 0 || !out.includes("done")) {
  console.log(out);
  process.exit(1);
}
const failures = out
  .replace(/^FAIL (\S+)/gm, (_, name) => `FAIL ${JSON.stringify(names[name])}`)
  .trim()
  .replace(/\ndone$|^done$/, "");
console.log(failures || `all ${seen.size} bare-metal configurations are valid`);
process.exit(failures ? 1 : 0);
