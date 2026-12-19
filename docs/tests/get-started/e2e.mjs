// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

// Follows the get started guide for every Docker combination: writes the files, runs the commands twice, starts the
// stack and logs in through the proxy. Usage: node tests/get-started/e2e.mjs [--image <ref>] [--only axis=value ...]

import { execFileSync, spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { parse } from "yaml";
import { assemble, combinations } from "../../assets/js/get-started/assemble.js";

const AUTHELIA_IMAGE = "authelia/authelia:4.40.0";
const PASSWORD = "Ch4nge-Me-Please";
// The display name and email carry quotes and shell characters, as a reader's might.
const VALUES = { "domain": "example.com", "subdomain-authelia": "auth", "username": "john", "displayname": `Seán O'Brien "$HOME" \`id\``, "email": "o'brien@example.com" };

const data = parse(readFileSync(new URL("../../data/getstarted.yaml", import.meta.url), "utf8"));

const args = process.argv.slice(2);
const only = [];
let image;
for (let i = 0; i < args.length; i++) {
  if (args[i] === "--image") image = args[++i];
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

const curl = (argv, format = "%{http_code}") => run("curl", ["-sk", "--max-time", "10", "--resolve", "*:443:127.0.0.1", "-o", "/dev/null", "-w", format, ...argv]).out.trim();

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

async function check(picks, dir, project) {
  for (const file of data.files) {
    const text = assemble(data, file.name, picks, VALUES);
    if (text === null) continue;
    mkdirSync(join(dir, dirname(file.path)), { recursive: true });
    writeFileSync(join(dir, file.path), text);
  }

  let r = bash(dir, "setup.sh", `${PASSWORD}\n`);
  if (!r.ok) return `setup failed:\n${r.out}`;
  const before = digest(join(dir, "secrets"));
  r = bash(dir, "setup.sh", `${PASSWORD}\n`);
  if (!r.ok) return `setup failed on the second run:\n${r.out}`;
  if (digest(join(dir, "secrets")) !== before) return "setup changed secrets on the second run";

  const start = assemble(data, "start", picks, VALUES)
    .split("\n")
    .filter((l) => !/\/etc\/hosts|^HOSTS=/.test(l))
    .join("\n");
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
  return null;
}

if (image) execFileSync("docker", ["tag", image, AUTHELIA_IMAGE]);

const selected = combinations(data).filter((p) => only.every(([k, v]) => p[k] === v));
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
