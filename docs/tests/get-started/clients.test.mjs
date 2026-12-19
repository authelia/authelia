// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { extractClients } from "../../scripts/getstarted-clients.mjs";

const content = fileURLToPath(new URL("../../content", import.meta.url));
const clients = extractClients(content);
const byKey = Object.fromEntries(clients.map((c) => [c.key, c]));

test("the committed client data matches the client guides", () => {
  const committed = JSON.parse(readFileSync(new URL("../../data/getstarted_clients.json", import.meta.url), "utf8"));
  assert.deepEqual(committed, clients, "data/getstarted_clients.json is stale: run node scripts/getstarted-clients.mjs");
});

test("a guide with several complete clients offers each as an option with its own application anchor", () => {
  const nextcloud = clients.filter((c) => c.key.startsWith("nextcloud"));
  assert.deepEqual(
    nextcloud.map((c) => [c.key, c.option, c.anchor]),
    [
      ["nextcloud/openid-connect-login-app", "OpenID Connect Login App", "application"],
      ["nextcloud/openid-connect-user-backend-app", "OpenID Connect user backend App", "application-1"],
    ],
  );
  assert.equal(nextcloud[0].config.definitions.user_attributes.is_nextcloud_admin.expression, '"nextcloud-admins" in groups ? "yes" : "no"');
  assert.ok(nextcloud[0].config.oidc.claims_policies.nextcloud_userinfo);
});

test("add-on blocks and blocks that set other top-level sections are not offered", () => {
  assert.deepEqual(
    clients.filter((c) => /^(forgejo|ztnet|vaultwarden)/.test(c.key)).map((c) => [c.key, c.option]),
    [
      ["forgejo", null],
      ["vaultwarden", null],
      ["ztnet", null],
    ],
  );
  assert.equal(byKey["uptime-kuma"], undefined);
  assert.equal(byKey.aisix, undefined, "no redirect_uris: not a browser sign-in");
  assert.equal(byKey.postgresql, undefined, "no redirect_uris: not a browser sign-in");
});

test("clients whose redirect uri comes later or that authelia rejects are not offered", () => {
  for (const key of ["1password", "chatgpt", "pangolin", "passbolt", "vercel", "hashicorp-vault", "hashicorp-nomad", "omnissa-workspace-one-access", "claper"]) {
    assert.equal(byKey[key], undefined, key);
  }
  for (const c of clients) for (const uri of c.config.oidc.clients[0].redirect_uris) assert.match(uri, /^[a-z][a-z0-9+.-]*:\/\/\S+$/i, c.key);
});

test("every option within a guide has its own label", () => {
  const seen = new Map();
  for (const c of clients) {
    const slug = c.key.split("/")[0];
    const labels = seen.get(slug) ?? new Set();
    assert.ok(!labels.has(c.label), `${c.key} repeats ${c.label}`);
    seen.set(slug, labels.add(c.label));
  }
  assert.deepEqual(
    clients.filter((c) => c.key.startsWith("opencloud/")).map((c) => c.label),
    ["openCloud (opencloud)", "openCloud (opencloud-android)", "openCloud (opencloud-desktop)", "openCloud (opencloud-ios)"],
  );
});

test("a client the guide's user can't sign in to is not offered", () => {
  assert.equal(byKey.rustfs, undefined, "its policy needs a rustfs group the guide's user isn't in");
});

test("a block with several browser clients offers each client", () => {
  assert.deepEqual(
    clients.filter((c) => c.key.startsWith("argocd")).map((c) => [c.key, c.option, c.clientId]),
    [
      ["argocd/argocd", "Argo CD", "argocd"],
      ["argocd/argocd-cli", "Argo CD (CLI)", "argocd-cli"],
    ],
  );
  assert.deepEqual(
    clients.filter((c) => /^(argocd|nextcloud)\//.test(c.key) || c.key === "grafana").map((c) => c.label),
    ["Argo CD", "Argo CD (CLI)", "Grafana", "Nextcloud · OpenID Connect Login App", "Nextcloud · OpenID Connect user backend App"],
  );
  assert.equal(clients.filter((c) => c.key.startsWith("ocis/")).length, 4);
});

test("the application anchor falls back to the section after the authelia configuration", () => {
  assert.equal(byKey.kubelogin.anchor, "kubernetes-api-server-configuration");
  assert.equal(byKey.grafana.anchor, "application");
});

test("every entry has one client, no shortcodes and no example secret", () => {
  for (const c of clients) {
    const json = JSON.stringify(c);
    assert.ok(!json.includes("{{") && !json.includes("sitevar") && !json.includes("$pbkdf2"), c.key);
    assert.equal(c.config.oidc.clients.length, 1, c.key);
    assert.equal(c.config.oidc.clients[0].client_id, c.clientId, c.key);
    assert.equal(c.config.oidc.clients[0].client_secret, undefined, c.key);
    assert.match(c.url, /^\/integration\/openid-connect\/clients\/[^/]+\/$/, c.key);
  }
  assert.equal(byKey["2fauth"].clientId, "2fauth");
  assert.equal(byKey["2fauth"].config.oidc.clients[0].redirect_uris[0].startsWith("https://2fauth.@domain@/"), true);
  assert.equal(byKey.nextcloud, undefined);
  assert.equal(byKey.grafana.popular, true);
  assert.equal(typeof byKey.grafana.category, "string");
});
