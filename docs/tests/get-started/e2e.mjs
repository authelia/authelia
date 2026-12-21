// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

// Follows the get started guide for every Docker combination: writes the files, runs the commands twice, starts the
// stack and logs in through the proxy. Usage: node tests/get-started/e2e.mjs [--image <ref>] [--only axis=value ...]
// [--client <key>], where the client is one from data/getstarted_clients.json for the combinations with OpenID Connect.

import { execFileSync, spawnSync } from "node:child_process";
import { createHash, randomBytes } from "node:crypto";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { parse } from "yaml";
import { assemble, combinations, normalizeClient } from "../../assets/js/get-started/assemble.js";

const AUTHELIA_IMAGE = "authelia/authelia:4.40.0";
const PASSWORD = "Ch4nge-Me-Please";
// The display name and email carry quotes and shell characters, as a reader's might.
const VALUES = { "domain": "example.com", "subdomain-authelia": "auth", "username": "john", "displayname": `Seán O'Brien "$HOME" \`id\``, "email": "o'brien@example.com" };

const data = parse(readFileSync(new URL("../../data/getstarted.yaml", import.meta.url), "utf8"));
data.clients = JSON.parse(readFileSync(new URL("../../data/getstarted_clients.json", import.meta.url), "utf8"));

const args = process.argv.slice(2);
const only = [];
let image;
let client;
for (let i = 0; i < args.length; i++) {
  if (args[i] === "--image") image = args[++i];
  else if (args[i] === "--client") client = args[++i];
  else if (args[i] === "--only") only.push(args[++i].split("="));
  else throw new Error(`unknown argument ${args[i]}`);
}

const run = (cmd, argv, opts = {}) => {
  const r = spawnSync(cmd, argv, { encoding: "utf8", ...opts });
  return { ok: r.status === 0, out: `${r.stdout || ""}${r.stderr || ""}` };
};

// Runs a script file the way the guide tells readers to, so the scripts' own `set -euo pipefail` is what stops them.
const bash = (dir, script, input, env = process.env) => run("bash", [script], { cwd: dir, input, env });

const digest = (dir) => {
  const h = createHash("sha256");
  for (const name of readdirSync(dir).sort()) h.update(name).update(readFileSync(join(dir, name)));
  return h.digest("hex");
};

const fetchBody = (argv) => run("curl", ["-sk", "--max-time", "10", "--resolve", "*:443:127.0.0.1", ...argv]).out;

// Discovery, then an authorization request for the picked client once logged in: it must be accepted (Authelia goes on
// to two-factor or consent on its own host), while the same request with a redirect URI the client doesn't have mustn't.
async function checkOidc(picks, jar) {
  const url = `${auth}/.well-known/openid-configuration`;
  await retry(() => (fetchBody([url]).startsWith("{") ? "json" : "not yet"), "json");
  const discovery = fetchBody([url]);
  let meta;
  try {
    meta = JSON.parse(discovery);
  } catch {
    return `discovery didn't return JSON:\n${discovery}`;
  }
  if (meta.issuer !== auth) return `discovery issuer is ${meta.issuer}, want ${auth}`;
  const jwks = JSON.parse(fetchBody([meta.jwks_uri]));
  if (!jwks.keys?.some((k) => k.kty === "RSA" && k.use === "sig")) return `the jwks has no RSA signing key:\n${JSON.stringify(jwks)}`;

  const entry = data.clients.find((c) => c.key === picks.client);
  const registered = entry.config.oidc.clients[0];
  const authorize = (redirect) => {
    const verifier = randomBytes(32).toString("base64url");
    const params = new URLSearchParams({ client_id: registered.client_id, redirect_uri: redirect, response_type: "code", scope: "openid", state: randomBytes(12).toString("hex") });
    if (registered.require_pkce) {
      params.set("code_challenge", createHash("sha256").update(verifier).digest("base64url"));
      params.set("code_challenge_method", "S256");
    }
    return curl(["-b", jar, `${auth}/api/oidc/authorization?${params}`], "%{http_code} %{redirect_url}");
  };
  const accepted = (r) => /^30[23] /.test(r) && r.split(" ")[1].startsWith(`${auth}/`) && !/[?&#]error=/.test(r);
  const good = authorize(registered.redirect_uris[0].replaceAll("@domain@", VALUES.domain));
  if (!accepted(good)) return `the authorization request for ${entry.key} returned "${good}", want a redirect within ${auth} without an error`;
  const bad = authorize("https://wrong.example.net/callback");
  if (accepted(bad)) return `the authorization request with an unregistered redirect URI was accepted: "${bad}"`;
  return null;
}

const curl = (argv, format = "%{http_code}") => run("curl", ["-sk", "--max-time", "10", "--resolve", "*:443:127.0.0.1", "--resolve", "*:80:127.0.0.1", "-o", "/dev/null", "-w", format, ...argv]).out.trim();

const retry = async (fn, want, seconds = 90) => {
  let got;
  for (let i = 0; i < seconds; i++) {
    got = fn();
    if (got === want) return got;
    await new Promise((r) => setTimeout(r, 1000));
  }
  return got;
};

const auth = `https://${VALUES["subdomain-authelia"]}.${VALUES.domain}`;
const secure = `https://secure.${VALUES.domain}/`;

const PRODUCTION_ACME = "https://acme-v02.api.letsencrypt.org/directory";
const PEBBLE = "ghcr.io/letsencrypt/pebble:2.10.3";
const PEBBLE_ACME = "https://pebble:14000/dir";

// The address containers reach the host's published ports on, which challtestsrv returns for every name so Pebble
// validates against whatever holds port 80: certbot during the first issuance, the proxy afterwards.
let hostGateway;
const gateway = () => (hostGateway ??= run("docker", ["run", "--rm", "--add-host", "gateway:host-gateway", "alpine:3", "sh", "-c", "grep -w gateway /etc/hosts"]).out.match(/^(\d+\.\d+\.\d+\.\d+)\s/m)[1]);

// Points the files at a Pebble test CA instead of Let's Encrypt, with each ACME client trusting Pebble's own root.
function letsencrypt(picks, dir) {
  for (const file of data.files) {
    const path = join(dir, file.path);
    if (!existsSync(path)) continue;
    let text = readFileSync(path, "utf8").replaceAll(PRODUCTION_ACME, PEBBLE_ACME);
    if (file.name === "caddy") text = text.replace(`acme_ca ${PEBBLE_ACME}`, `acme_ca ${PEBBLE_ACME}\n\tacme_ca_root /pebble/ca.pem`);
    writeFileSync(path, text);
  }

  mkdirSync(join(dir, "pebble"), { recursive: true });
  const container = run("docker", ["create", PEBBLE]).out.trim();
  run("docker", ["cp", `${container}:/test/certs/pebble.minica.pem`, join(dir, "pebble", "ca.pem")]);
  run("docker", ["cp", `${container}:/test/config/pebble-config.json`, join(dir, "pebble", "pebble-config.json")]);
  run("docker", ["rm", container]);
  const config = JSON.parse(readFileSync(join(dir, "pebble", "pebble-config.json"), "utf8"));
  Object.assign(config.pebble, { httpPort: 80, tlsPort: 443 });
  writeFileSync(join(dir, "pebble", "pebble-config.json"), JSON.stringify(config));

  const client = { traefik: "traefik", caddy: "caddy", nginx: "certbot", envoy: "certbot" }[picks.proxy];
  const trust = { traefik: { LEGO_CA_CERTIFICATES: "/pebble/ca.pem" }, caddy: {}, certbot: { REQUESTS_CA_BUNDLE: "/pebble/ca.pem" } }[client];
  const override = {
    services: {
      [client]: { environment: trust, depends_on: ["pebble"], volumes: ["./pebble:/pebble:ro"] },
      pebble: {
        image: PEBBLE,
        command: ["-config", "/pebble/pebble-config.json", "-dnsserver", "challtestsrv:8053"],
        environment: { PEBBLE_VA_NOSLEEP: "1", PEBBLE_WFE_NONCEREJECT: "0" },
        volumes: ["./pebble:/pebble:ro"],
        depends_on: ["challtestsrv"],
        networks: { net: {} },
      },
      challtestsrv: {
        image: "ghcr.io/letsencrypt/pebble-challtestsrv:2.10.3",
        command: ["-defaultIPv6", "", "-defaultIPv4", gateway(), "-http01", "", "-https01", "", "-tlsalpn01", "", "-doh", ""],
        networks: { net: {} },
      },
    },
  };
  writeFileSync(join(dir, "compose.override.yaml"), JSON.stringify(override, null, 2));
}

const served = (field) => run("bash", ["-c", `openssl s_client -connect 127.0.0.1:443 -servername ${new URL(auth).hostname} </dev/null 2>/dev/null | openssl x509 -noout -${field}`]).out.trim();
const issuer = () => served("issuer");

async function check(picks, dir, project) {
  for (const file of data.files) {
    const text = assemble(data, file.name, picks, VALUES);
    if (text === null) continue;
    mkdirSync(join(dir, dirname(file.path)), { recursive: true });
    writeFileSync(join(dir, file.path), text);
  }
  if (picks.certificates === "letsencrypt") letsencrypt(picks, dir);

  let r = bash(dir, "setup.sh", `${PASSWORD}\n`);
  if (!r.ok) return `setup failed:\n${r.out}`;
  const before = digest(join(dir, "secrets"));
  r = bash(dir, "setup.sh", `${PASSWORD}\n`);
  if (!r.ok) return `setup failed on the second run:\n${r.out}`;
  if (digest(join(dir, "secrets")) !== before) return "setup changed secrets on the second run";

  // The application is given the secret and Authelia the digest: they must be a pair.
  if (existsSync(join(dir, "secrets", "OIDC_CLIENT_SECRET_DIGEST"))) {
    const check = 'authelia crypto hash validate --password "$(cat /s/OIDC_CLIENT_SECRET)" -- "$(cat /s/OIDC_CLIENT_SECRET_DIGEST)"';
    r = run("docker", ["run", "--rm", "-u", `${process.getuid()}:${process.getgid()}`, "-v", `${join(dir, "secrets")}:/s:ro`, "--entrypoint", "sh", AUTHELIA_IMAGE, "-c", check]);
    if (!r.out.includes("The password matches the digest.")) return `the client secret doesn't match its digest:\n${r.out}`;
  }

  const start = assemble(data, "start", picks, VALUES)
    .split("\n")
    .filter((l) => !/\/etc\/hosts|^HOSTS=/.test(l))
    .join("\n")
    .replaceAll(PRODUCTION_ACME, PEBBLE_ACME);
  writeFileSync(join(dir, "start.sh"), start);
  r = bash(dir, "start.sh", "", { ...process.env, COMPOSE_PROJECT_NAME: project });
  if (!r.ok) return `start failed:\n${r.out}`;
  r = run("docker", ["compose", "-p", project, "up", "-d", "--wait", "--wait-timeout", "180"], { cwd: dir });
  if (!r.ok) return `docker compose up failed:\n${r.out}`;

  const want = `302 ${auth}/?rd=${encodeURIComponent(secure)}&rm=GET`;
  const redirect = await retry(() => curl([secure], "%{http_code} %{redirect_url}"), want);
  if (redirect !== want) return `unauthenticated request to ${secure} returned "${redirect}", want "${want}"`;

  const jar = join(dir, "cookies.txt");
  const body = JSON.stringify({ username: VALUES.username, password: PASSWORD, keepMeLoggedIn: false });
  const login = await retry(() => curl(["-c", jar, "-H", "Content-Type: application/json", "-d", body, `${auth}/api/firstfactor`]), "200");
  if (login !== "200") return `first factor returned ${login}, want 200`;

  const visit = curl(["-b", jar, secure]);
  if (visit !== "200") return `authenticated request to ${secure} returned ${visit}, want 200`;

  // The example site echoes the headers it gets: a client's own X-Forwarded-For must not reach it through the proxy.
  const echoed = run("curl", ["-sk", "--max-time", "10", "--resolve", "*:443:127.0.0.1", "-b", jar, "-H", "X-Forwarded-For: 203.0.113.9", secure]).out;
  if (!/^X-Forwarded-For:/im.test(echoed)) return `the example site didn't echo X-Forwarded-For:\n${echoed}`;
  if (echoed.includes("203.0.113.9")) return `the proxy passed the client's own X-Forwarded-For to the example site:\n${echoed}`;

  // Every other routed host reaches its app through the proxy once logged in.
  const apps = [...(picks.users === "lldap" ? ["lldap"] : []), ...(picks.users === "openldap" ? ["ldap"] : [])];
  for (const app of apps) {
    const url = `https://${app}.${VALUES.domain}/`;
    const code = await retry(() => (/^[23]/.test(curl(["-b", jar, url])) ? "ok" : curl(["-b", jar, url])), "ok");
    if (code !== "ok") return `authenticated request to ${url} returned ${code}`;
  }

  if (picks.oidc === "on") {
    const problem = await checkOidc(picks, jar);
    if (problem) return problem;
  }

  const plain = curl([`http://secure.${VALUES.domain}/`], "%{http_code} %{redirect_url}");
  if (!/^30[1278] https:\/\/secure\.example\.com\/$/.test(plain)) return `http request to secure returned "${plain}", want a redirect to https`;

  if (picks.certificates === "letsencrypt") {
    const got = await retry(() => (/Pebble/.test(issuer()) ? "pebble" : issuer().trim()), "pebble", 120);
    if (got !== "pebble") return `served certificate issuer is "${got}", want one from Pebble`;
  }

  // Renewal, forced since a fresh certificate isn't due: the proxy must keep serving and pick up the new certificate.
  // Without a terminal certbot first sleeps up to eight minutes, which would outlast the login's inactivity timeout.
  if (existsSync(join(dir, "renew.sh"))) {
    const serial = served("serial");
    writeFileSync(join(dir, "renew.sh"), readFileSync(join(dir, "renew.sh"), "utf8").replace("certbot renew ", "certbot renew --force-renewal --no-random-sleep-on-renew "));
    r = bash(dir, "renew.sh", "", { ...process.env, COMPOSE_PROJECT_NAME: project });
    if (!r.ok) return `renew failed:\n${r.out}`;
    const renewed = await retry(() => (served("serial") !== serial && /^serial=/.test(served("serial")) ? "renewed" : served("serial")), "renewed", 60);
    if (renewed !== "renewed") return `certificate serial is still "${renewed}" after renewal (was "${serial}")`;
    const again = await retry(() => curl(["-b", jar, secure]), "200");
    if (again !== "200") return `authenticated request to ${secure} returned ${again} after renewal, want 200`;
  }
  return null;
}

if (image) execFileSync("docker", ["tag", image, AUTHELIA_IMAGE]);

const selected = combinations(data)
  .filter((p) => only.every(([k, v]) => p[k] === v))
  .map((p) => (p.oidc === "on" ? { ...p, client: normalizeClient(data, client) } : p));
if (client && !data.clients.some((c) => c.key === client)) throw new Error(`unknown client ${client}`);
let failed = 0;
for (const [i, picks] of selected.entries()) {
  const label = Object.entries(picks)
    .map(([k, v]) => `${k}=${v}`)
    .join(" ");
  const dir = mkdtempSync(join(tmpdir(), "authelia-get-started-"));
  const project = `gs${process.pid}x${i}`;
  let error;
  try {
    error = await check(picks, dir, project);
  } catch (e) {
    error = String(e?.stack || e);
  }
  if (error) {
    failed++;
    const logs = run("docker", ["compose", "-p", project, "logs", "--tail", "50"], { cwd: dir }).out;
    console.log(`FAIL ${label}\n${error}\n${logs}`);
  } else {
    console.log(`PASS ${label}`);
  }
  run("docker", ["compose", "-p", project, "down", "-v", "--remove-orphans"], { cwd: dir });
  run("docker", ["run", "--rm", "-v", `${dir}:/work`, "alpine:3", "sh", "-c", "rm -rf /work/* /work/.[!.]*"]);
  rmSync(dir, { recursive: true, force: true });
}

console.log(`${selected.length - failed}/${selected.length} combinations passed`);
process.exit(failed === 0 && selected.length > 0 ? 0 : 1);
