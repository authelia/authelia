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
data.clients = JSON.parse(readFileSync(new URL("../../data/getstarted_clients.json", import.meta.url), "utf8"));
const configKeys = JSON.parse(readFileSync(new URL("../../data/configkeys.json", import.meta.url), "utf8"));
const envs = new Set(configKeys.map((k) => k.env).filter(Boolean));
// Docker combinations: bare-metal has its own tests in bare-metal.test.mjs.
const all = combinations(data).filter((p) => p.deployment === "docker");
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

const built = {
  deployment: ["docker", "bare-metal"],
  install: ["debian", "arch", "nixos", "freebsd"],
  proxy: ["traefik", "caddy", "nginx", "envoy"],
  certificates: ["local", "letsencrypt"],
  storage: ["sqlite", "postgres", "mysql"],
  users: ["file", "lldap", "openldap"],
  ldapui: ["phpldapadmin", "lam"],
  sessions: ["internal", "redis"],
  oidc: ["off", "on"],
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

test("every secret file variable in compose.yaml is a real configuration key", () => {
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
      let guarded = false;
      for (const line of text.split("\n")) {
        if (/^if \[ ! -f secrets\/[^\]]+\]; then$/.test(line)) guarded = true;
        if (line === "fi") guarded = false;
        const target = line.match(/(?:--file|>)\s*"?(secrets\/[^\s")]+)/)?.[1];
        if (target && !guarded && !/\[ -f [^\]]+\] \|\|/.test(line)) assert.ok(text.includes(`if [ ! -f ${target} ]; then`), line);
        if (/\/etc\/hosts/.test(line) && /tee/.test(line)) assert.match(line, /grep -q/, line);
        if (/certbot certonly/.test(line)) assert.match(line, /^\[ -f data\/letsencrypt\/live\/[^/ ]+\/fullchain\.pem \] \|\| /, line);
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

test("only the choices built so far are available", () => {
  for (const axis of data.axes) {
    for (const choice of axis.choices.filter((c) => c.available)) {
      assert.ok((built[axis.name] || []).includes(choice.value), `${axis.name}=${choice.value}`);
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
  assert.doesNotMatch(assemble(data, "setup", picks, {}), /users_database\.ya?ml/);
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

const routed = (picks) => ["auth.example.com", "secure.example.com", ...(picks.users === "lldap" ? ["lldap.example.com"] : []), ...(picks.users === "openldap" ? ["ldap.example.com"] : [])];
const hostsLine = (picks) =>
  (assemble(data, "start", picks, {}).match(/^HOSTS=.*$/gm) || [])
    .join(" ")
    .replace(/HOSTS=|["']|\$HOSTS|127\.0\.0\.1/g, " ")
    .split(/\s+/)
    .filter(Boolean);
const proxyFiles = { traefik: ["compose"], caddy: ["caddy"], nginx: ["nginx-site", "nginx-ssl", "nginx-proxy", "nginx-authelia-location", "nginx-authelia-authrequest"], envoy: ["envoy"] };
const proxyConfig = (picks) => proxyFiles[picks.proxy].map((name) => assemble(data, name, picks, {}) || "").join("\n");

test("every routed hostname is served by the proxy and in the hosts line", () => {
  for (const picks of all) {
    const config = proxyConfig(picks);
    for (const host of routed(picks)) {
      assert.ok(config.includes(host), `${host} in ${picks.proxy} config for ${JSON.stringify(picks)}`);
      if (picks.certificates === "local") assert.ok(hostsLine(picks).includes(host), `${host} in hosts line for ${JSON.stringify(picks)}`);
    }
  }
});

test("only the picked proxy appears in the output", () => {
  assert.ok(
    all.some((p) => p.proxy !== "traefik"),
    "more than one proxy is available",
  );
  for (const picks of all) {
    const services = Object.keys(compose(picks).services);
    for (const proxy of ["traefik", "caddy", "nginx", "envoy"]) assert.equal(services.includes(proxy), picks.proxy === proxy, `${proxy} for ${JSON.stringify(picks)}`);
    assert.ok(services.includes("secure"));
    const text = data.files.map((f) => assemble(data, f.name, picks, {}) || "").join("\n");
    if (picks.proxy !== "traefik") assert.doesNotMatch(text, /traefik\.(enable|http)/);
  }
});

const caddySites = (picks) => {
  const sites = {};
  for (const m of assemble(data, "caddy", picks, {}).matchAll(/^(\S[^{\n]*?)\s*\{\n([\s\S]*?)^\}/gm)) sites[m[1].trim()] = m[2];
  return sites;
};

test("caddy serves every routed host and sends all but the portal through authelia", () => {
  assert.ok(
    all.some((p) => p.proxy === "caddy"),
    "caddy is available",
  );
  for (const picks of all.filter((p) => p.proxy === "caddy")) {
    const sites = caddySites(picks);
    for (const host of routed(picks)) {
      const site = sites[host];
      assert.ok(site !== undefined, `site ${host} for ${JSON.stringify(picks)}`);
      if (host === "auth.example.com") assert.doesNotMatch(site, /forward_auth/);
      else {
        assert.match(site, /forward_auth authelia:9091 \{/);
        assert.match(site, /uri \/api\/authz\/forward-auth/);
        assert.match(site, /copy_headers Remote-User Remote-Groups Remote-Name Remote-Email/);
      }
      if (picks.certificates === "local") assert.match(site, /tls \/certs\/public\.crt \/certs\/private\.pem/);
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
  const file = parse(heredoc(assemble(data, "setup", find({ users: "file" }), odd), "authelia/users_database.yaml"));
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

const nginxServers = (picks) => {
  const site = assemble(data, "nginx-site", picks, {});
  return [...site.matchAll(/^server \{\n([\s\S]*?)^\}/gm)].map((m) => m[1]);
};

test("nginx serves every routed host over tls and asks authelia for all but the portal", () => {
  assert.ok(
    all.some((p) => p.proxy === "nginx"),
    "nginx is available",
  );
  for (const picks of all.filter((p) => p.proxy === "nginx")) {
    const servers = nginxServers(picks);
    for (const host of routed(picks)) {
      const server = servers.find((s) => new RegExp(`server_name ${host.replaceAll(".", "\\.")};`).test(s));
      assert.ok(server, `server for ${host} in ${JSON.stringify(picks)}`);
      assert.match(server, /listen 443 ssl;/);
      assert.match(server, /include \/etc\/nginx\/snippets\/ssl\.conf;/);
      if (host === "auth.example.com") assert.doesNotMatch(server, /authelia-(location|authrequest)\.conf/);
      else {
        assert.match(server, /include \/etc\/nginx\/snippets\/authelia-location\.conf;/);
        assert.match(server, /include \/etc\/nginx\/snippets\/authelia-authrequest\.conf;/);
      }
    }
    const plain = servers.find((s) => /listen 80 default_server;/.test(s));
    assert.ok(plain, "a port 80 server");
    if (picks.certificates === "letsencrypt") assert.match(plain, /location \/\.well-known\/acme-challenge\/ \{/);
    assert.match(plain, /return 301 https:\/\/\$host\$request_uri;/);
    assert.match(assemble(data, "nginx-authelia-location", picks, {}), /set \$upstream_authelia http:\/\/authelia:9091\/api\/authz\/auth-request;/);
    if (picks.certificates === "local") assert.match(assemble(data, "nginx-ssl", picks, {}), /ssl_certificate \/certs\/public\.crt;\nssl_certificate_key \/certs\/private\.pem;/);
  }
});

test("envoy serves every routed host and asks authelia for all but the portal", () => {
  assert.ok(
    all.some((p) => p.proxy === "envoy"),
    "envoy is available",
  );
  for (const picks of all.filter((p) => p.proxy === "envoy")) {
    const envoy = parse(assemble(data, "envoy", picks, {}));
    const listeners = envoy.static_resources.listeners;
    const https = listeners.find((l) => l.address.socket_address.port_value === 8443);
    const hcm = https.filter_chains[0].filters[0].typed_config;
    const vhosts = hcm.route_config.virtual_hosts;
    for (const host of routed(picks)) {
      const vhost = vhosts.find((v) => v.domains.includes(host));
      assert.ok(vhost, `virtual host for ${host} in ${JSON.stringify(picks)}`);
      const disabled = vhost.typed_per_filter_config?.["envoy.filters.http.ext_authz"]?.disabled === true;
      assert.equal(disabled, host === "auth.example.com", `authz for ${host}`);
    }
    const authz = hcm.http_filters.find((f) => f.name === "envoy.filters.http.ext_authz").typed_config.http_service;
    assert.equal(authz.server_uri.uri, "authelia:9091");
    assert.equal(authz.path_prefix, "/api/authz/ext-authz/");
    // Envoy 1.40 refuses allowed_headers given both at the top level and in the deprecated authorization_request.
    assert.equal(authz.authorization_request.allowed_headers, undefined);
    if (picks.certificates === "local") {
      const tls = https.filter_chains[0].transport_socket.typed_config.common_tls_context.tls_certificates[0];
      assert.equal(tls.certificate_chain.filename, "/certs/public.crt");
      assert.equal(tls.private_key.filename, "/certs/private.pem");
    }
    const http = listeners.find((l) => l.address.socket_address.port_value === 8080);
    const routes = http.filter_chains[0].filters[0].typed_config.route_config.virtual_hosts[0].routes;
    if (picks.certificates === "letsencrypt") {
      assert.equal(routes[0].match.prefix, "/.well-known/acme-challenge/");
      assert.equal(routes[0].route.cluster, "certbot");
    }
    assert.equal(routes.at(-1).redirect.https_redirect, true);
    const service = compose(picks).services.envoy;
    assert.deepEqual(service.ports, ["80:8080", "443:8443"]);
    assert.equal(service.user, "${PUID}:${PGID}");
  }
});

test("envoy is offered on docker only", () => {
  const envoy = data.axes.find((a) => a.name === "proxy").choices.find((c) => c.value === "envoy");
  assert.deepEqual(envoy.requires, { deployment: ["docker"] });
});

const LE = "https://acme-v02.api.letsencrypt.org/directory";

test("let's encrypt drops the local certificate and hosts lines and asks the production directory", () => {
  const le = all.filter((p) => p.certificates === "letsencrypt");
  assert.ok(le.some((p) => p.proxy === "traefik") && le.some((p) => p.proxy === "caddy"), "let's encrypt for traefik and caddy");
  for (const picks of le) {
    assert.doesNotMatch(assemble(data, "setup", picks, {}), /certs/);
    assert.doesNotMatch(assemble(data, "start", picks, {}), /HOSTS|\/etc\/hosts/);
    const service = compose(picks).services[picks.proxy];
    assert.deepEqual(service.ports, picks.proxy === "envoy" ? ["80:8080", "443:8443"] : ["80:80", "443:443"]);
    assert.ok(!(service.volumes || []).some((v) => v.startsWith("./certs")), `no local certificate mount for ${picks.proxy}`);
    assert.ok(`${proxyConfig(picks)}\n${assemble(data, "start", picks, {})}`.includes(LE), `production directory for ${picks.proxy}`);
  }
  for (const picks of all.filter((p) => p.certificates === "local")) {
    assert.ok(compose(picks).services[picks.proxy].volumes.includes("./certs:/certs:ro"), `local certificate mount for ${picks.proxy}`);
  }
});

test("traefik requests certificates for every router through the http challenge", () => {
  for (const picks of all.filter((p) => p.proxy === "traefik" && p.certificates === "letsencrypt")) {
    const traefik = compose(picks).services.traefik;
    for (const flag of [`--certificatesresolvers.letsencrypt.acme.caserver=${LE}`, "--certificatesresolvers.letsencrypt.acme.storage=/data/acme.json", "--certificatesresolvers.letsencrypt.acme.httpchallenge.entrypoint=http", "--entrypoints.https.http.tls.certresolver=letsencrypt"]) assert.ok(traefik.command.includes(flag), flag);
    assert.ok(traefik.volumes.includes("./data/traefik:/data"));
    assert.equal(assemble(data, "traefik", picks, {}), null);
  }
});

test("caddy requests certificates from the production directory", () => {
  for (const picks of all.filter((p) => p.proxy === "caddy" && p.certificates === "letsencrypt")) {
    const caddyfile = assemble(data, "caddy", picks, {});
    assert.ok(caddyfile.startsWith(`{\n\tacme_ca ${LE}\n}\n`), caddyfile.slice(0, 80));
    assert.doesNotMatch(caddyfile, /tls \/certs/);
  }
});

test("traefik sets tls once on the https entrypoint so routers take its certificate resolver", () => {
  for (const picks of all.filter((p) => p.proxy === "traefik")) {
    const services = compose(picks).services;
    for (const [name, service] of Object.entries(services)) for (const label of Object.keys(service.labels || {})) assert.doesNotMatch(label, /^traefik\.http\.routers\.[^.]+\.tls/, `${name} ${label}`);
    if (picks.certificates === "local") assert.ok(services.traefik.command.includes("--entrypoints.https.http.tls=true"));
  }
});

const certbotProxies = ["nginx", "envoy"];

test("nginx and envoy get their first certificate from certbot before the stack starts", () => {
  const le = all.filter((p) => p.certificates === "letsencrypt" && certbotProxies.includes(p.proxy));
  assert.ok(le.some((p) => p.proxy === "nginx") && le.some((p) => p.proxy === "envoy"), "let's encrypt for nginx and envoy");
  for (const picks of le) {
    const start = assemble(data, "start", picks, {});
    const lines = start.replace(/ \\\n\s*/g, " ").split("\n");
    const issue = lines.findIndex((l) => /certbot certonly/.test(l));
    assert.ok(issue >= 0 && issue < lines.indexOf("docker compose up -d"), `issuance before up for ${JSON.stringify(picks)}`);
    const line = lines[issue];
    assert.match(line, /docker compose run --rm -p 80:80 certbot certonly --standalone --non-interactive --agree-tos --register-unsafely-without-email /);
    assert.ok(line.includes(`--server ${LE}`));
    assert.ok(line.includes("--cert-name 'example.com'"));
    assert.deepEqual(
      [...line.matchAll(/ -d '([^']+)'/g)].map((m) => m[1]),
      routed(picks),
    );
    assert.match(assemble(data, "setup", picks, {}), /^mkdir -p data\/letsencrypt$/m);

    const services = compose(picks).services;
    assert.deepEqual(services.certbot.profiles, ["certbot"]);
    assert.ok(services.certbot.volumes.includes("./data/letsencrypt:/etc/letsencrypt"));
    assert.equal(services.certbot.user, "${PUID}:${PGID}");
    assert.ok(services[picks.proxy].volumes.includes("./data/letsencrypt:/etc/letsencrypt:ro"));

    const chain = "/etc/letsencrypt/live/example.com/fullchain.pem";
    const key = "/etc/letsencrypt/live/example.com/privkey.pem";
    if (picks.proxy === "nginx") assert.match(assemble(data, "nginx-ssl", picks, {}), new RegExp(`ssl_certificate ${chain};\nssl_certificate_key ${key};`));
    else {
      const https = parse(assemble(data, "envoy", picks, {})).static_resources.listeners.find((l) => l.address.socket_address.port_value === 8443);
      const tls = https.filter_chains[0].transport_socket.typed_config.common_tls_context.tls_certificates[0];
      assert.deepEqual([tls.certificate_chain.filename, tls.private_key.filename], [chain, key]);
    }

    const renew = assemble(data, "renew", picks, {});
    assert.match(renew, /^docker compose run --rm --use-aliases certbot renew --standalone --http-01-port 8080$/m);
    assert.match(renew, picks.proxy === "nginx" ? /^docker compose exec nginx nginx -s reload$/m : /^docker compose restart envoy$/m);
  }
  for (const picks of all.filter((p) => p.certificates !== "letsencrypt" || !certbotProxies.includes(p.proxy))) {
    assert.equal(assemble(data, "renew", picks, {}), null, JSON.stringify(picks));
    assert.equal(compose(picks).services.certbot, undefined);
  }
});

test("envoy looks certbot up again quickly so a renewal's new container gets the challenge", () => {
  for (const picks of all.filter((p) => p.proxy === "envoy" && p.certificates === "letsencrypt")) {
    const cluster = parse(assemble(data, "envoy", picks, {})).static_resources.clusters.find((c) => c.name === "certbot");
    assert.equal(cluster.dns_refresh_rate, "1s");
    assert.equal(cluster.dns_failure_refresh_rate.base_interval, "1s");
  }
});

test("self-signed nginx and envoy have no certbot challenge route", () => {
  for (const picks of all.filter((p) => ["nginx", "envoy"].includes(p.proxy) && p.certificates === "local")) {
    const text = proxyConfig(picks);
    assert.doesNotMatch(text, /certbot|acme-challenge|Let's Encrypt/, JSON.stringify(picks));
    assert.match(text, picks.proxy === "nginx" ? /return 301 https:\/\/\$host\$request_uri;/ : /https_redirect: true/);
  }
});

test("envoy matches the envoy guide: the real client address, the trusted scheme and a 503 when authelia fails", () => {
  for (const picks of all.filter((p) => p.proxy === "envoy")) {
    const https = parse(assemble(data, "envoy", picks, {})).static_resources.listeners.find((l) => l.address.socket_address.port_value === 8443);
    const hcm = https.filter_chains[0].filters[0].typed_config;
    assert.equal(hcm.use_remote_address, true);
    assert.equal(hcm.early_header_mutation_extensions, undefined);
    assert.deepEqual(hcm.route_config.request_headers_to_add, [{ header: { key: "X-Forwarded-For", value: "%DOWNSTREAM_REMOTE_ADDRESS_WITHOUT_PORT%" }, append_action: "OVERWRITE_IF_EXISTS_OR_ADD" }]);
    const authz = hcm.http_filters.find((f) => f.name === "envoy.filters.http.ext_authz").typed_config;
    assert.deepEqual(authz.http_service.authorization_request.headers_to_add, [
      { key: "X-Forwarded-Proto", value: "%REQ(X-FORWARDED-PROTO)%" },
      { key: "X-Forwarded-For", value: "%DOWNSTREAM_REMOTE_ADDRESS_WITHOUT_PORT%" },
    ]);
    assert.equal(authz.http_service.server_uri.timeout, "2s");
    assert.deepEqual(authz.status_on_error, { code: "ServiceUnavailable" });
    assert.ok(!authz.allowed_headers.patterns.some((p) => p.exact === "location"));
    const upstream = authz.http_service.authorization_response.allowed_upstream_headers.patterns;
    for (const name of ["location", "authorization", "proxy-authorization"])
      assert.ok(
        upstream.some((p) => p.exact === name),
        name,
      );
  }
});

test("the page places every file the guide can write", () => {
  const page = readFileSync(new URL("../../content/integration/prologue/get-started.md", import.meta.url), "utf8");
  const placed = new Set([...page.matchAll(/\{\{< gs-file name="([^"]+)" >\}\}/g)].map((m) => m[1]));
  for (const file of data.files) assert.ok(placed.has(file.name), file.name);
});

test("the guide's files use the .yaml extension and docker points authelia at its renamed configuration", () => {
  for (const file of data.files) assert.doesNotMatch(file.path, /\.yml$/, file.path);
  const picks = combinations(data).find((p) => p.deployment === "docker");
  assert.equal(parse(assemble(data, "compose", picks, {})).services.authelia.environment.X_AUTHELIA_CONFIG, "/config/configuration.yaml");
});
