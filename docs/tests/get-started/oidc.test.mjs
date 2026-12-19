// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { parse } from "yaml";
import { assemble, normalizeClient, picksFromQuery, picksToQuery } from "../../assets/js/get-started/assemble.js";

const data = parse(readFileSync(new URL("../../data/getstarted.yaml", import.meta.url), "utf8"));
data.clients = JSON.parse(readFileSync(new URL("../../data/getstarted_clients.json", import.meta.url), "utf8"));
const base = { deployment: "docker", proxy: "traefik", certificates: "local", storage: "sqlite", users: "file", sessions: "internal" };
const on = (client) => ({ ...base, oidc: "on", client });
const untemplate = (text) => text.replace(/\{\{.*?\}\}/g, "'TEMPLATE'");
const withDomain = (value) => JSON.parse(JSON.stringify(value).replaceAll("@domain@", "example.com"));
const SECRET = `client_secret: {{ secret "/secrets/OIDC_CLIENT_SECRET_DIGEST" | msquote }}`;

test("every client produces a configuration with the provider, its extra sections and that one client", () => {
  for (const entry of data.clients) {
    const text = assemble(data, "configuration", on(entry.key), {});
    const config = parse(untemplate(text));
    const { clients, ...extra } = entry.config.oidc;
    const { jwks, clients: written, ...writtenExtra } = config.identity_providers.oidc;
    assert.deepEqual(jwks, [{ key: "TEMPLATE" }], entry.key);
    assert.deepEqual(writtenExtra, withDomain(extra), entry.key);
    assert.deepEqual(config.definitions, entry.config.definitions ? withDomain(entry.config.definitions) : undefined, entry.key);
    assert.equal(written.length, 1, entry.key);
    const { client_secret: secret, ...rest } = written[0];
    assert.deepEqual(rest, withDomain(clients[0]), entry.key);
    if (clients[0].public === true) assert.equal(secret, undefined, entry.key);
    else assert.ok(text.includes(SECRET), entry.key);
  }
});

test("the client id is the reader's value when given, keeps its case and drops template characters", () => {
  const id = (raw) => parse(untemplate(assemble(data, "configuration", on("grafana"), raw))).identity_providers.oidc.clients[0].client_id;
  assert.equal(id({}), "grafana");
  assert.equal(id({ "oidc-client-id": "My-App" }), "My-App");
  assert.equal(id({ "oidc-client-id": "a{{ .Env }}b" }), "a.Envb");
});

test("compose reads the hmac secret and enables the template filter only with openid connect", () => {
  const env = (picks) => parse(assemble(data, "compose", picks, {})).services.authelia.environment;
  assert.equal(env(on("grafana")).X_AUTHELIA_CONFIG_FILTERS, "template");
  assert.equal(env(on("grafana")).AUTHELIA_IDENTITY_PROVIDERS_OIDC_HMAC_SECRET_FILE, "/secrets/OIDC_HMAC_SECRET");
  assert.equal(env({ ...base, oidc: "off" }).X_AUTHELIA_CONFIG_FILTERS, undefined);
  assert.equal(env({ ...base, oidc: "off" }).AUTHELIA_IDENTITY_PROVIDERS_OIDC_HMAC_SECRET_FILE, undefined);
  assert.equal(parse(assemble(data, "configuration", { ...base, oidc: "off" }, {})).identity_providers, undefined);
});

test("setup creates the hmac secret, the signing key and, for confidential clients, the client secret and its digest", () => {
  const confidential = assemble(data, "setup", on("grafana"), {});
  assert.match(confidential, /^secret OIDC_HMAC_SECRET$/m);
  assert.match(confidential, /^\[ -f secrets\/OIDC_JWKS_RS256\.pem \] \|\| authelia crypto pair rsa generate --bits 2048 --directory secrets \\\n\s+--file\.private-key OIDC_JWKS_RS256\.pem --file\.public-key OIDC_JWKS_RS256\.public\.pem$/m);
  assert.match(confidential, /if \[ ! -f secrets\/OIDC_CLIENT_SECRET_DIGEST \]; then\n[\s\S]*pbkdf2 --random --random\.length 72 --random\.charset rfc3986[\s\S]*> secrets\/OIDC_CLIENT_SECRET\n[\s\S]*> secrets\/OIDC_CLIENT_SECRET_DIGEST\n[\s\S]*fi\n/);
  const pub = assemble(data, "setup", on("argocd/argocd-cli"), {});
  assert.match(pub, /OIDC_JWKS_RS256/);
  assert.doesNotMatch(pub, /OIDC_CLIENT_SECRET/);
  assert.doesNotMatch(assemble(data, "setup", { ...base, oidc: "off" }, {}), /OIDC/);
});

test("the picked client is normalized and shared through the query string", () => {
  assert.equal(normalizeClient(data, "nextcloud/openid-connect-login-app"), "nextcloud/openid-connect-login-app");
  assert.equal(normalizeClient(data, "nope"), "grafana");
  assert.equal(normalizeClient(data, undefined), "grafana");
  const query = picksToQuery(on("immich"));
  assert.match(query, /(^|&)client=immich(&|$)/);
  assert.equal(picksFromQuery(data, `?${query}`).client, "immich");
  assert.equal(picksFromQuery(data, "?oidc=off&client=immich").client, undefined);
});

test("a value that could reach a template expression is refused", () => {
  for (const value of data.values) {
    const filled = assemble(data, "configuration", on("grafana"), { [value.name]: "x{{ y }}z" });
    assert.ok(!/\{\{ y \}\}/.test(filled), value.name);
  }
});
