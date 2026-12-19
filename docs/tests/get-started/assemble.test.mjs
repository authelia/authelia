// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { test } from "node:test";
import assert from "node:assert/strict";
import { assemble, combinations, defaults, matches, normalizePicks, picksFromQuery, picksToQuery, values } from "../../assets/js/get-started/assemble.js";

const data = {
  axes: [
    {
      name: "proxy",
      choices: [
        { value: "traefik", available: true },
        { value: "caddy", available: true },
        { value: "envoy", available: false },
      ],
    },
    {
      name: "users",
      choices: [
        { value: "file", available: true },
        { value: "openldap", available: true },
      ],
    },
    {
      name: "ldapui",
      requires: { users: ["openldap"] },
      choices: [
        { value: "phpldapadmin", available: true },
        { value: "lam", available: true },
      ],
    },
  ],
  values: [
    { name: "username", default: "john", allow: "a-z0-9._-" },
    { name: "displayname", default: "John Doe" },
  ],
  files: [
    {
      name: "compose",
      pieces: [
        { when: {}, text: "services:\n" },
        { when: { proxy: ["caddy"] }, text: "  caddy: {}\n" },
        { when: { proxy: ["traefik"] }, text: "  traefik:\n    rule: 'Host(`auth.@domain@`)'\n    secret: '{{ secret \"/x\" }}'\n    env: '${VAR}'\n" },
        { when: { ldapui: ["lam"] }, text: "  lam: {}\n" },
      ],
    },
    { name: "ldif", pieces: [{ when: { users: ["openldap"] }, text: "dn: uid=@username@\n" }] },
    { name: "broken", pieces: [{ when: {}, text: "@nope@\n" }] },
    { name: "formats", pieces: [{ when: {}, text: "y='@displayname:yaml@' j=\"@displayname:json@\" h=@displayname:heredoc@ yh='@displayname:yaml:heredoc@'\n" }] },
    { name: "badformat", pieces: [{ when: {}, text: "@displayname:nope@\n" }] },
  ],
};

test("defaults picks the first available choice and omits unmet requirements", () => {
  assert.deepEqual(defaults(data), { proxy: "traefik", users: "file" });
});

test("normalizePicks replaces an unavailable pick with the default", () => {
  assert.deepEqual(normalizePicks(data, { proxy: "envoy" }), { proxy: "traefik", users: "file" });
});

test("normalizePicks drops a pick whose requirement is unmet", () => {
  assert.deepEqual(normalizePicks(data, { users: "file", ldapui: "lam" }), { proxy: "traefik", users: "file" });
});

test("normalizePicks keeps a dependent pick and defaults it when missing", () => {
  assert.deepEqual(normalizePicks(data, { users: "openldap", ldapui: "lam" }), { proxy: "traefik", users: "openldap", ldapui: "lam" });
  assert.deepEqual(normalizePicks(data, { users: "openldap" }), { proxy: "traefik", users: "openldap", ldapui: "phpldapadmin" });
});

test("matches treats an empty condition as always and every axis as required", () => {
  assert.equal(matches({}, { proxy: "traefik" }), true);
  assert.equal(matches({ proxy: ["traefik", "caddy"] }, { proxy: "caddy" }), true);
  assert.equal(matches({ proxy: ["caddy"], users: ["file"] }, { proxy: "caddy", users: "openldap" }), false);
  assert.equal(matches({ ldapui: ["lam"] }, { users: "file" }), false);
});

test("assemble keeps order, skips other choices and fills placeholders", () => {
  const out = assemble(data, "compose", { proxy: "traefik", users: "file" }, { domain: "example.org" });
  assert.equal(out, "services:\n  traefik:\n    rule: 'Host(`auth.example.org`)'\n    secret: '{{ secret \"/x\" }}'\n    env: '${VAR}'\n");
});

test("assemble returns null when no piece matches", () => {
  assert.equal(assemble(data, "ldif", { proxy: "traefik", users: "file" }, {}), null);
});

test("assemble fills guide values with their defaults", () => {
  assert.equal(assemble(data, "ldif", { users: "openldap" }, {}), "dn: uid=john\n");
  assert.equal(assemble(data, "ldif", { users: "openldap" }, { username: "  " }), "dn: uid=john\n");
  assert.equal(assemble(data, "ldif", { users: "openldap" }, { username: " jane\n" }), "dn: uid=jane\n");
});

test("assemble throws on an unknown placeholder", () => {
  assert.throws(() => assemble(data, "broken", {}, {}), /unknown placeholder @nope@/);
});

test("assemble cleans the domain like the documentation variables", () => {
  const clean = assemble(data, "compose", { proxy: "traefik" }, { domain: "example.com" });
  assert.equal(assemble(data, "compose", { proxy: "traefik" }, { domain: " Example.COM. " }), clean);
  assert.equal(assemble(data, "compose", { proxy: "traefik" }, { domain: "https://example.com/" }), clean);
});

test("combinations lists every valid available combination", () => {
  assert.deepEqual(combinations(data), [
    { proxy: "traefik", users: "file" },
    { proxy: "traefik", users: "openldap", ldapui: "phpldapadmin" },
    { proxy: "traefik", users: "openldap", ldapui: "lam" },
    { proxy: "caddy", users: "file" },
    { proxy: "caddy", users: "openldap", ldapui: "phpldapadmin" },
    { proxy: "caddy", users: "openldap", ldapui: "lam" },
  ]);
});

test("picks come from and go to a query string", () => {
  assert.deepEqual(picksFromQuery(data, "?proxy=envoy&users=openldap"), { proxy: "traefik", users: "openldap", ldapui: "phpldapadmin" });
  const picks = { proxy: "caddy", users: "openldap", ldapui: "lam" };
  assert.deepEqual(picksFromQuery(data, `?${picksToQuery(picks)}`), picks);
});

test("matches treats a list of conditions as any of them", () => {
  const when = [{ proxy: ["caddy"] }, { users: ["openldap"] }];
  assert.equal(matches(when, { proxy: "caddy", users: "file" }), true);
  assert.equal(matches(when, { proxy: "traefik", users: "openldap" }), true);
  assert.equal(matches(when, { proxy: "traefik", users: "file" }), false);
});

test("values derive the domain's distinguished name", () => {
  assert.equal(values(data, { domain: "Example.co.uk" })["domain-dn"], "dc=example,dc=co,dc=uk");
});

test("formats escape a value for the place it lands", () => {
  const raw = { displayname: `Seán O'Brien "$x" \\ \`y\`` };
  assert.equal(assemble(data, "formats", {}, raw), `y='Seán O''Brien "$x" \\ \`y\`' j="Seán O'Brien \\"$x\\" \\\\ \`y\`" h=Seán O'Brien "\\$x" \\\\ \\\`y\\\` yh='Seán O''Brien "\\$x" \\\\ \\\`y\\\`'\n`);
  assert.throws(() => assemble(data, "badformat", {}, {}), /unknown format nope/);
});

test("values keep only the allowed characters and fall back when none are left", () => {
  assert.equal(values(data, { username: "Bob Smith!" }).username, "bobsmith");
  assert.equal(values(data, { username: "'$`" }).username, "john");
});

test("a choice with its own requirement is refused where the requirement isn't met", () => {
  const d = {
    axes: [
      {
        name: "deployment",
        choices: [
          { value: "docker", available: true },
          { value: "bare-metal", available: true },
        ],
      },
      {
        name: "proxy",
        choices: [
          { value: "traefik", available: true },
          { value: "envoy", available: true, requires: { deployment: ["docker"] } },
        ],
      },
    ],
    files: [],
  };
  assert.equal(normalizePicks(d, { deployment: "bare-metal", proxy: "envoy" }).proxy, "traefik");
  assert.equal(normalizePicks(d, { deployment: "docker", proxy: "envoy" }).proxy, "envoy");
  assert.deepEqual(combinations(d), [
    { deployment: "docker", proxy: "traefik" },
    { deployment: "docker", proxy: "envoy" },
    { deployment: "bare-metal", proxy: "traefik" },
  ]);
});
