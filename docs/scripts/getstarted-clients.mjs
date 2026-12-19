// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

// Extracts the Authelia client configuration from every OpenID Connect 1.0 client guide for the get started guide.
// Run directly to regenerate data/getstarted_clients.json.

import { readdirSync, readFileSync, writeFileSync, existsSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { parse } from "yaml";

// Guides whose Authelia configuration Authelia 4.40 rejects as written; offer them again once their guide is fixed.
const EXCLUDED = {
  "claper": "HS256 request objects need a plaintext client secret, not the digest the guide writes",
  "hashicorp-nomad": "an http localhost redirect URI on a web client",
  "hashicorp-vault": "an http localhost redirect URI on a web client",
  "omnissa-workspace-one-access": "a private-use redirect URI scheme on a web client",
  "rustfs": "its authorization policy only lets in a rustfs group the guide's user isn't in",
};

// A redirect URI the reader can use as it is, not one filled in later from the application.
const absolute = (uri) => /^[a-z][a-z0-9+.-]*:\/\/\S+$/i.test(uri);

const sitevar = /\{\{<\s*sitevar\s+name="([^"]+)"\s+nojs="([^"]*)"\s*>\}\}/g;

// Hugo's github heading IDs: lower case, punctuation dropped, spaces to hyphens, duplicates numbered.
function headingId(text, seen) {
  const plain = text
    .replace(/\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/[`*]/g, "")
    .trim()
    .toLowerCase();
  const base = plain.replace(/[^\p{L}\p{N}\s_-]/gu, "").replace(/\s/g, "-");
  const n = seen.get(base) ?? 0;
  seen.set(base, n + 1);
  return n === 0 ? base : `${base}-${n}`;
}

function scan(markdown) {
  const items = [];
  const seen = new Map();
  const lines = markdown.split("\n");
  for (let i = 0; i < lines.length; i++) {
    const fence = lines[i].match(/^```(\S*)/);
    if (fence) {
      const start = i;
      while (++i < lines.length && !lines[i].startsWith("```"));
      if (/^ya?ml/.test(fence[1])) items.push({ type: "yaml", text: lines.slice(start + 1, i).join("\n") });
      continue;
    }
    const heading = lines[i].match(/^(#{2,6})\s+(.*?)\s*$/);
    if (heading) items.push({ type: "heading", level: heading[1].length, text: heading[2], id: headingId(heading[2], seen) });
  }
  return items;
}

function frontMatter(markdown) {
  const m = markdown.match(/^---\n([\s\S]*?)\n---\n/);
  return { meta: m ? parse(m[1]) : {}, body: m ? markdown.slice(m[0].length) : markdown };
}

function guideEntries(slug, markdown) {
  const { meta, body } = frontMatter(markdown);
  const items = scan(body);
  const blocks = [];
  let section = null;
  let holder = null;
  items.forEach((item, index) => {
    if (item.type === "heading") {
      if (item.level === 2) section = item;
      holder = item;
      return;
    }
    if (!/^identity_providers:/m.test(item.text)) return;
    const doc = parse(item.text.replace(sitevar, (_, name, nojs) => (name === "domain" ? "@domain@" : nojs)));
    const extra = Object.keys(doc).filter((k) => k !== "identity_providers" && k !== "definitions");
    const { clients = [], ...rest } = doc.identity_providers?.oidc ?? {};
    const browser = clients.filter((c) => c.redirect_uris?.length > 0 && c.redirect_uris.every(absolute));
    if (extra.length > 0 || browser.length === 0) return;
    const next = items.slice(index + 1).find((h) => h.type === "heading" && h.level <= (holder?.level ?? 6));
    blocks.push({ section, doc, rest, browser, anchor: next?.id ?? "" });
  });
  const entries = blocks.flatMap(({ section, doc, rest, browser, anchor }) =>
    browser.map((client) => {
      const { client_secret: _secret, ...kept } = client;
      let key = slug;
      let option = null;
      if (blocks.length > 1) [key, option] = [`${slug}/${section.id}`, section.text];
      else if (browser.length > 1) {
        const name = kept.client_name ?? kept.client_id;
        const repeated = browser.filter((c) => (c.client_name ?? c.client_id) === name).length > 1;
        [key, option] = [`${slug}/${kept.client_id}`, repeated ? `${name} (${kept.client_id})` : name];
      }
      return {
        key,
        title: meta.title,
        option,
        label:
          option === null ? meta.title
          : option.startsWith(meta.title) ? option
          : `${meta.title} · ${option}`,
        url: `/integration/openid-connect/clients/${slug}/`,
        anchor,
        clientId: kept.client_id,
        popular: meta.client?.popular === true,
        category: meta.client?.category ?? "",
        config: { ...(doc.definitions ? { definitions: doc.definitions } : {}), oidc: { ...rest, clients: [kept] } },
      };
    }),
  );
  return entries;
}

export function extractClients(contentDir) {
  const dir = join(contentDir, "integration/openid-connect/clients");
  return readdirSync(dir)
    .filter((slug) => existsSync(join(dir, slug, "index.md")) && !(slug in EXCLUDED))
    .sort()
    .flatMap((slug) => guideEntries(slug, readFileSync(join(dir, slug, "index.md"), "utf8")));
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const root = fileURLToPath(new URL("..", import.meta.url));
  writeFileSync(join(root, "data/getstarted_clients.json"), JSON.stringify(extractClients(join(root, "content")), null, 2) + "\n");
}
