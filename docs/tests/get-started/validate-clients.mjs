// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

// Checks Authelia accepts the configuration the get started guide writes for every OpenID Connect 1.0 client, with
// the template filter and secret files as the guide sets them up. Runs every client in one Authelia container.
// Usage: node tests/get-started/validate-clients.mjs [--image <ref>]

import { spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { parse } from "yaml";
import { assemble, combinations } from "../../assets/js/get-started/assemble.js";

const args = process.argv.slice(2);
const image = args[0] === "--image" ? args[1] : "authelia/authelia:4.40.0";
const data = parse(readFileSync(new URL("../../data/getstarted.yaml", import.meta.url), "utf8"));
data.clients = JSON.parse(readFileSync(new URL("../../data/getstarted_clients.json", import.meta.url), "utf8"));
const base = combinations(data)[0];

const dir = mkdtempSync(join(tmpdir(), "gs-validate-"));
mkdirSync(join(dir, "configs"));
const names = data.clients.map((c, i) => {
  const name = `${String(i).padStart(3, "0")}.yml`;
  writeFileSync(join(dir, "configs", name), assemble(data, "configuration", { ...base, oidc: "on", client: c.key }, {}));
  return [name, c.key];
});
const keys = Object.fromEntries(names);

// The secrets the guide's setup makes, then each configuration validated as the guide's compose file runs Authelia.
const script = `set -eu
mkdir -p /secrets /config
authelia crypto pair rsa generate --bits 2048 --directory /secrets --file.private-key OIDC_JWKS_RS256.pem --file.public-key OIDC_JWKS_RS256.public.pem > /dev/null
authelia crypto hash generate pbkdf2 --password insecure_secret | sed -n 's/^Digest: //p' > /secrets/OIDC_CLIENT_SECRET_DIGEST
printf 'users: {}\\n' > /config/users_database.yaml
for f in /work/configs/*.yml; do
  if ! out="$(authelia validate-config --config "$f" --config.filters template 2>&1)"; then printf 'FAIL %s\\n%s\\n' "$(basename "$f")" "$out"; fi
done
echo done`;

const r = spawnSync("docker", ["run", "--rm", "-v", `${dir}:/work`, "--entrypoint", "sh", "-e", "AUTHELIA_SESSION_SECRET=insecure_session_secret_value", "-e", "AUTHELIA_STORAGE_ENCRYPTION_KEY=insecure_storage_encryption_key_value", "-e", "AUTHELIA_IDENTITY_VALIDATION_RESET_PASSWORD_JWT_SECRET=insecure_jwt_secret_value", "-e", "AUTHELIA_IDENTITY_PROVIDERS_OIDC_HMAC_SECRET=insecure_hmac_secret_value_that_is_long_enough", image, "-c", script], { encoding: "utf8" });
rmSync(dir, { recursive: true, force: true });
const out = `${r.stdout || ""}${r.stderr || ""}`;
if (r.status !== 0 || !out.includes("done")) {
  console.log(out);
  process.exit(1);
}
const failures = out
  .replace(/^FAIL (\S+)/gm, (_, name) => `FAIL ${keys[name]}`)
  .trim()
  .replace(/\ndone$|^done$/, "");
console.log(failures || `all ${names.length} clients are valid`);
process.exit(failures ? 1 : 0);
