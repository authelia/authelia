// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, readdirSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const docs = fileURLToPath(new URL("../..", import.meta.url));
const out = mkdtempSync(join(tmpdir(), "config-tabs-"));

try {
  const build = spawnSync("hugo", ["-d", out, "--quiet"], { cwd: docs, encoding: "utf8" });
  assert.equal(build.status, 0, build.stderr);

  const page = (path) => readFileSync(join(out, path, "index.html"), "utf8");
  const count = (html, re) => (html.match(re) ?? []).length;
  const tomlPane = /data-config-pane="?toml"?/g;

  const ldap = page("configuration/first-factor/ldap");
  assert.equal(count(ldap, tomlPane), 5, "ldap toml panes");
  const ids = [...ldap.matchAll(/data-config-pane="?\w+"?[^>]*\sid="?([\w-]+)"?|\sid="?([\w-]+)"?[^>]*data-config-pane=/g)].map((m) => m[1] ?? m[2]);
  assert.equal(ids.length, 10, "ldap pane ids");
  assert.equal(new Set(ids).size, ids.length, "ldap pane ids are unique");
  assert.match(ldap, /class="?title"?>configuration\.toml</, "toml pane title");
  const panes = ldap
    .split(/(?=<div data-config-pane=)/)
    .slice(1)
    .map((p) => p.split("</figure>")[0]);
  const toml = panes.filter((p) => /^<div data-config-pane="?toml/.test(p)).join("");
  assert.match(toml, /site-variable-domain-dn/, "documentation variables in the toml pane");

  const passwords = page("reference/guides/passwords");
  assert.match(passwords, /data-config-pane="?toml"?/, "users database gets a toml tab");
  assert.match(passwords, /class="?title"?>users-database\.toml</, "toml pane named after the users database");
  assert.match(ldap, /data-config-pane="?toml"?[^>]*data-config-block="?config-\d+"?|data-config-block="?config-\d+"?[^>]*data-config-pane="?toml"?/, "panes carry their block");

  assert.match(passwords, /class="?title"?>users-database\.yaml</, "json source gets a yaml pane named after the users database");
  assert.match(passwords, /yaml-language-server: \$schema=https:\/\/www\.authelia\.com\/schemas\/latest\/json-schema\/user-database\.json/, "the yaml pane carries the json $schema as a comment");
  assert.match(passwords, /data-toggle-config-tab="?yaml"?[^>]*class="nav-link active/, "tabs follow the formats order");
  const passwordsYAML = passwords
    .match(/<div data-config-pane="?yaml"?.*?<\/pre>/s)[0]
    .replace(/<[^>]+>/g, "")
    .replaceAll("&#39;", "'");
  assert.match(passwordsYAML, /displayname: 'John Doe'/, "generated yaml single quotes strings");
  assert.match(passwordsYAML, /groups:\n\s+- 'admins'/, "generated yaml indents sequences under their key");

  const files = page("configuration/methods/files");
  assert.match(files, /class="?title"?>configuration\.json</, "the formats example has a json tab");
  assert.equal(count(ldap, /data-config-pane="?json"?/g), 0, "json is opt-in");

  const templating = page("reference/guides/templating");
  const plain = (html) => count(html, /class="?title"?>configuration\.yaml</g) - count(html, /data-config-pane="?yaml"?/g);
  assert.ok(plain(templating) > 0, "a template example on the templating page stays a plain block");
  assert.ok(plain(page("configuration/security/access-control")) > 0, "the top-level list example stays a plain block");

  const grafana = page("integration/openid-connect/clients/grafana");
  const grafanaTOML = grafana
    .match(/<div data-config-pane="?toml"?.*?<\/pre>/s)[0]
    .replace(/<[^>]+>/g, "")
    .replaceAll("&#39;", "'");
  assert.match(grafanaTOML, /\[identity_providers\.oidc\]\n\s+# The other portions of the mandatory OpenID Connect 1\.0 configuration go here\./, "comments above a key are kept in the toml pane");
  assert.match(grafanaTOML, /client_secret = '[^'\n]+' # The digest of 'insecure_secret'\./, "comments after a value are kept in the toml pane");

  let total = 0;
  const walk = (dir) => {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      const path = join(dir, entry.name);
      if (entry.isDirectory()) walk(path);
      else if (entry.name === "index.html") {
        const html = readFileSync(path, "utf8");
        total += count(html, tomlPane);
        assert.doesNotMatch(html, /__au\d+(?:lead|tail)/, `a comment placeholder left on ${path}`);
        assert.doesNotMatch(html, /class="?title"?>configuration\.yml</, `a configuration.yml title on ${path}`);
        const pageIds = [...html.matchAll(/\sid="?(config-[\w-]+)"?/g)].map((m) => m[1]);
        assert.equal(new Set(pageIds).size, pageIds.length, `duplicate config tab ids on ${path}`);
        for (const pane of html.split(/(?=<div data-config-pane=)/).slice(1)) {
          if (/^<div data-config-pane="?toml/.test(pane)) assert.doesNotMatch(pane.split("</figure>")[0], /\{\{/, `template example converted to toml on ${path}`);
          if (/^<div data-config-pane="?toml/.test(pane)) assert.doesNotMatch(pane.split("</figure>")[0], /yaml-language-server/, `yaml editor comment in a toml pane on ${path}`);
        }
      }
    }
  };
  walk(out);
  assert.ok(total >= 515, `only ${total} toml panes across the site`);

  console.log(`ok (${total} toml panes)`);
} finally {
  rmSync(out, { recursive: true, force: true });
}
