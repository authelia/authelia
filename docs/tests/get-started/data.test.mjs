// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { spawnSync } from "node:child_process";
import { parse } from "yaml";
import { assemble, combinations } from "../../assets/js/get-started/assemble.js";

const data = parse(readFileSync(new URL("../../data/getstarted.yaml", import.meta.url), "utf8"));
const configKeys = JSON.parse(readFileSync(new URL("../../data/configkeys.json", import.meta.url), "utf8"));
const envs = new Set(configKeys.map((k) => k.env).filter(Boolean));
const all = combinations(data);
const yamlFiles = data.files.filter((f) => f.lang === "yaml").map((f) => f.name);
const config = (picks) => parse(assemble(data, "configuration", picks, {}));
const compose = (picks) => parse(assemble(data, "compose", picks, {}));
const base = { deployment: "docker", proxy: "traefik", certificates: "local", storage: "sqlite", users: "file", sessions: "internal" };
const find = (overrides) => {
  const want = { ...base, ...overrides };
  const found = all.find((p) => Object.entries(want).every(([k, v]) => p[k] === v));
  assert.ok(found, `no combination ${JSON.stringify(want)}`);
  return found;
};

const stage1 = {
  deployment: ["docker"],
  proxy: ["traefik"],
  certificates: ["local"],
  storage: ["sqlite", "postgres", "mysql"],
  users: ["file", "lldap", "openldap"],
  ldapui: ["phpldapadmin", "lam"],
  sessions: ["internal", "redis"],
};

test("every combination assembles and its yaml files parse to mappings", () => {
  assert.ok(all.length > 0);
  for (const picks of all) {
    for (const file of data.files) {
      const text = assemble(data, file.name, picks, {});
      if (text === null || !yamlFiles.includes(file.name)) continue;
      const doc = parse(text);
      assert.equal(typeof doc, "object", `${file.name} for ${JSON.stringify(picks)}`);
      assert.ok(doc && !Array.isArray(doc), `${file.name} for ${JSON.stringify(picks)}`);
    }
  }
});

test("every secret file variable in compose.yml is a real configuration key", () => {
  for (const picks of all) {
    for (const name of assemble(data, "compose", picks, {}).match(/AUTHELIA_[A-Z0-9_]+_FILE/g) || []) {
      assert.ok(envs.has(name), `${name} for ${JSON.stringify(picks)}`);
    }
  }
});

test("every image is pinned and authelia is 4.40.0", () => {
  for (const picks of all) {
    for (const [name, service] of Object.entries(compose(picks).services)) {
      assert.match(service.image, /^[^:]+:[^:]+$/, `${name} untagged`);
      assert.doesNotMatch(service.image, /:latest$/, `${name} uses latest`);
    }
    assert.equal(compose(picks).services.authelia.image, "authelia/authelia:4.40.0");
  }
});

test("rerunning the commands keeps secrets and hosts lines", () => {
  for (const picks of all) {
    for (const name of ["setup", "start"]) {
      const text = assemble(data, name, picks, {}) || "";
      for (const line of text.split("\n")) {
        const target = line.match(/(?:--file|>)\s*"?(secrets\/[^\s")]+)/)?.[1];
        if (target && !/\[ -f [^\]]+\] \|\|/.test(line)) assert.ok(text.includes(`if [ ! -f ${target} ]; then`), line);
        if (/\/etc\/hosts/.test(line) && /tee/.test(line)) assert.match(line, /grep -q/, line);
      }
    }
  }
});

test("the base combination keeps sessions in storage and uses the filesystem notifier", () => {
  const c = config(find({}));
  assert.equal(c.session.storage, "internal");
  assert.ok(c.notifier.filesystem);
  assert.equal(c.access_control.default_policy, "deny");
  assert.deepEqual(c.access_control.rules, [{ domain: "*.example.com", policy: "one_factor" }]);
  assert.equal(c.session.cookies[0].authelia_url, "https://auth.example.com");
});

test("only stage 1 choices are available", () => {
  for (const axis of data.axes) {
    for (const choice of axis.choices.filter((c) => c.available)) {
      assert.ok((stage1[axis.name] || []).includes(choice.value), `${axis.name}=${choice.value}`);
    }
  }
});

export { data, all, config, compose, find, base };

test("each database choice configures its own storage and service", () => {
  for (const [storage, service] of [
    ["postgres", "postgres"],
    ["mysql", "mysql"],
  ]) {
    const picks = find({ storage });
    const c = config(picks);
    assert.ok(c.storage[storage].address, `${storage} address`);
    assert.equal(c.storage.local, undefined);
    assert.ok(compose(picks).services[service], `${service} service`);
    assert.equal(compose(picks).services.authelia.depends_on[service].condition, "service_healthy");
  }
  const sqlite = compose(find({}));
  assert.equal(sqlite.services.postgres, undefined);
  assert.equal(sqlite.services.mysql, undefined);
});

test("redis sessions use the cache and internal sessions don't", () => {
  const redis = find({ sessions: "redis" });
  assert.equal(config(redis).session.storage, "cache");
  assert.ok(config(redis).cache.redis.address);
  assert.ok(compose(redis).services.redis);
  assert.equal(compose(redis).services.authelia.depends_on.redis.condition, "service_healthy");
  const internal = find({});
  assert.equal(config(internal).cache, undefined);
  assert.equal(compose(internal).services.redis, undefined);
});

test("lldap replaces the file backend and binds as a dedicated user", () => {
  const picks = find({ users: "lldap" });
  const c = config(picks);
  assert.equal(c.authentication_backend.ldap.implementation, "lldap");
  assert.equal(c.authentication_backend.ldap.base_dn, "dc=example,dc=com");
  assert.equal(c.authentication_backend.ldap.user, "uid=authelia,ou=people,dc=example,dc=com");
  assert.equal(c.authentication_backend.file, undefined);
  assert.equal("ldapui" in picks, false);
  assert.doesNotMatch(assemble(data, "setup", picks, {}), /users_database\.yml/);
  for (const name of ["lldap-user", "lldap-authelia"]) JSON.parse(assemble(data, name, picks, {}));
  assert.equal(assemble(data, "lldap-user", find({}), {}), null);
});

test("file paths have no placeholders", () => {
  for (const file of data.files) assert.doesNotMatch(file.path, /@/, file.path);
});

test("openldap uses rfc2307bis with exactly the chosen web ui", () => {
  for (const [ldapui, service] of [
    ["phpldapadmin", "phpldapadmin"],
    ["lam", "lam"],
  ]) {
    const picks = find({ users: "openldap", ldapui });
    const c = config(picks);
    assert.equal(c.authentication_backend.ldap.implementation, "rfc2307bis");
    assert.equal(c.authentication_backend.file, undefined);
    const services = compose(picks).services;
    const uis = ["phpldapadmin", "lam"].filter((s) => services[s]);
    assert.deepEqual(uis, [service]);
    const schemas = services.openldap.environment.OPENLDAP_BOOTSTRAP_SCHEMAS.split(" ");
    assert.ok(schemas.includes("rfc2307bis.ldif"));
    assert.ok(!schemas.includes("nis.ldif"));
  }
  assert.equal(find({ users: "openldap" }).ldapui, "phpldapadmin");
});

test("every routed hostname is added to the hosts file for local certificates", () => {
  for (const picks of all.filter((p) => p.certificates === "local")) {
    const hosts = (assemble(data, "start", picks, {}).match(/^HOSTS=.*$/gm) || []).join(" ");
    for (const [, host] of assemble(data, "compose", picks, {}).matchAll(/Host\(`([^`]+)`\)/g)) {
      assert.match(hosts, new RegExp(`\\b${host.replaceAll(".", "\\.")}\\b`), `${host} for ${JSON.stringify(picks)}`);
    }
  }
});

const odd = { username: "Seán.O'Brien", displayname: `Seán O'Brien "$HOME" \\ \`id\``, email: `o'brien+"x"@example.com` };
const heredoc = (script, path) => {
  const m = script.match(new RegExp(`cat > ${path.replaceAll(".", "\\.")} <<EOF\\n([\\s\\S]*?)\\n\\s*EOF\\n`));
  assert.ok(m, `heredoc for ${path}`);
  const r = spawnSync("bash", ["-c", `DIGEST='$argon2id$d' HASH='{ARGON2}h'\ncat <<EOF\n${m[1]}\nEOF`], { encoding: "utf8" });
  assert.equal(r.status, 0, r.stderr);
  return r.stdout;
};

test("reader values with quotes and shell characters reach every users file unchanged", () => {
  const file = parse(heredoc(assemble(data, "setup", find({ users: "file" }), odd), "authelia/users_database.yml"));
  assert.deepEqual(Object.keys(file.users), ["sen.obrien"]);
  const user = Object.values(file.users)[0];
  assert.equal(user.displayname, odd.displayname);
  assert.equal(user.email, odd.email);
  assert.equal(user.password, "$argon2id$d");

  const ldif = heredoc(assemble(data, "setup", find({ users: "openldap" }), odd), "openldap/ldif/50-users.ldif");
  assert.match(ldif, /^uid: sen\.obrien$/m);
  assert.ok(ldif.split("\n").includes(`displayName: ${odd.displayname}`));
  assert.ok(ldif.split("\n").includes(`mail: ${odd.email}`));
  assert.ok(ldif.split("\n").includes("userPassword: {ARGON2}h"));

  const json = JSON.parse(assemble(data, "lldap-user", find({ users: "lldap" }), odd));
  assert.equal(json.displayName, odd.displayname);
  assert.equal(json.email, odd.email);
});

test("setup and start are bash scripts that stop at the first failure", () => {
  for (const name of ["setup", "start"]) {
    const file = data.files.find((f) => f.name === name);
    assert.equal(file.path, `${name}.sh`);
    assert.ok(assemble(data, name, base, {}).startsWith("#!/usr/bin/env bash\nset -euo pipefail\n"), name);
  }
});

test("setup asks for the password through one helper that refuses an empty one", () => {
  for (const users of ["file", "lldap", "openldap"]) {
    const setup = assemble(data, "setup", find({ users }), {});
    const fn = setup.match(/^password\(\) \{\n[\s\S]*?\n\}\n/m);
    assert.ok(fn, `password helper for ${users}`);
    assert.equal(setup.match(/\bread\b/g).length, 1, `only the helper reads for ${users}`);
    const run = (input) => spawnSync("bash", ["-euo", "pipefail", "-c", `${fn[0]}P="$(password john)"; printf '%s' "$P"`], { input, encoding: "utf8" });
    assert.notEqual(run("\n").status, 0);
    assert.notEqual(run("").status, 0);
    assert.equal(run("s3cret\n").stdout, "s3cret");
  }
});

test("authelia runs as the reader's user so its folder stays theirs", () => {
  for (const picks of all) {
    const env = compose(picks).services.authelia.environment;
    assert.equal(env.PUID, "${PUID}");
    assert.equal(env.PGID, "${PGID}");
    assert.match(assemble(data, "setup", picks, {}), /\[ -f \.env \] \|\| printf 'PUID=%s\\nPGID=%s\\n' "\$\(id -u\)" "\$\(id -g\)" > \.env/);
  }
});
