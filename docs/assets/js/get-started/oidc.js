// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

// Writes the Authelia side of an OpenID Connect 1.0 client, extracted from its client guide, as configuration YAML. The
// signing key and the client secret digest are read from files through the template filter, so no secret is ever written
// into the page.

const MAX = 120;

class Raw {
  constructor(text) {
    this.text = text;
  }
}

const pad = (n) => " ".repeat(n);
const quote = (s) => `'${s.replaceAll("'", "''")}'`;
const key = (k) => (/^[A-Za-z_][A-Za-z0-9_]*$/.test(k) ? k : quote(k));

function scalar(v) {
  if (v instanceof Raw) return v.text;
  if (v === null) return "~";
  if (Array.isArray(v)) return "[]";
  if (typeof v === "object") return "{}";
  return typeof v === "string" ? quote(v) : String(v);
}

const nested = (v) => v !== null && typeof v === "object" && !(v instanceof Raw) && Object.keys(v).length > 0;

export function toYaml(value, indent = 0) {
  const out = [];
  const items = Array.isArray(value) ? value.map((v) => ["-", v]) : Object.entries(value).map(([k, v]) => [`${key(k)}:`, v]);
  for (const [head, v] of items) {
    if (nested(v) && head === "-" && !Array.isArray(v)) {
      const [first, ...rest] = toYaml(v, indent + 2)
        .split("\n")
        .slice(0, -1);
      out.push(`${pad(indent)}- ${first.trimStart()}`, ...rest);
    } else if (nested(v)) {
      out.push(`${pad(indent)}${head}`, toYaml(v, indent + 2).slice(0, -1));
    } else {
      const line = `${pad(indent)}${head} ${scalar(v)}`;
      const wrap = line.length > MAX && head !== "-" && !(v instanceof Raw);
      out.push(wrap ? `${pad(indent)}${head}\n${pad(indent + 2)}${scalar(v)}` : line);
    }
  }
  return `${out.join("\n")}\n`;
}

const SECRET = new Raw('{{ secret "/secrets/OIDC_CLIENT_SECRET_DIGEST" | msquote }}');
const JWKS = [{ key: new Raw('{{ secret "/secrets/OIDC_JWKS_RS256.pem" | mindent 10 "|" | msquote }}') }];

export function oidcConfig(entry, values) {
  const withDomain = (v) => JSON.parse(JSON.stringify(v).replaceAll("@domain@", values.domain));
  const { clients, ...extra } = withDomain(entry.config.oidc);
  const id = String(values["oidc-client-id"] ?? "").replace(/[^A-Za-z0-9._~-]/g, "") || entry.clientId;
  const client = {};
  for (const [k, v] of Object.entries(clients[0])) {
    client[k] = k === "client_id" ? id : v;
    if (k === (clients[0].client_name ? "client_name" : "client_id") && clients[0].public !== true) client.client_secret = SECRET;
  }
  const definitions = entry.config.definitions ? toYaml({ definitions: withDomain(entry.config.definitions) }) + "\n" : "";
  const provider = toYaml({ identity_providers: { oidc: { jwks: JWKS, ...extra } } });
  const guide = `    ## See: https://www.authelia.com${entry.url}\n`;
  return `${definitions}${provider}${guide}${toYaml({ clients: [client] }, 4)}`;
}
