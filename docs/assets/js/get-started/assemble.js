// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

// Builds the get started guide's files from the pieces in data/getstarted.yaml for a set of picks and values. Shared by
// the page, the unit tests and the end to end runner, so it must not touch the DOM.

import { DEFAULTS as SITE_DEFAULTS, normalize } from "../site-variables.js";
import { oidcConfig } from "./oidc.js";

const SITE_VALUES = ["domain", "subdomain-authelia"];

// An axis or a choice with `requires` applies only when every named axis is picked with one of the listed values; a list
// of such objects applies when any one of them does.
const allMet = (requires, picks) => Object.entries(requires).every(([name, values]) => values.includes(picks[name]));
export const requirementMet = (item, picks) => !item.requires || (Array.isArray(item.requires) ? item.requires.some((r) => allMet(r, picks)) : allMet(item.requires, picks));

const available = (axis, picks) => axis.choices.filter((c) => c.available && requirementMet(c, picks)).map((c) => c.value);

export function normalizePicks(data, picks = {}) {
  const out = {};
  for (const axis of data.axes) {
    if (!requirementMet(axis, out)) continue;
    const choices = available(axis, out);
    if (choices.length === 0) continue;
    out[axis.name] = choices.includes(picks[axis.name]) ? picks[axis.name] : choices[0];
  }
  return out;
}

export function defaults(data) {
  return normalizePicks(data, {});
}

export function matches(when, picks) {
  if (Array.isArray(when)) return when.some((w) => matches(w, picks));
  return Object.entries(when || {}).every(([name, values]) => values.includes(picks[name]));
}

export function values(data, raw = {}) {
  const site = normalize({ ...SITE_DEFAULTS, ...Object.fromEntries(SITE_VALUES.map((n) => [n, raw[n]])) });
  const domain = site.domain.toLowerCase();
  const out = {
    "domain": domain,
    "domain-dn": domain
      .split(".")
      .map((part) => `dc=${part}`)
      .join(","),
    "subdomain-authelia": site["subdomain-authelia"].toLowerCase(),
  };
  for (const value of data.values || []) {
    let s = String(raw[value.name] ?? "")
      .replace(/[\r\n]+/g, "")
      .trim();
    if (value.allow) s = s.toLowerCase().replace(new RegExp(`[^${value.allow}]`, "g"), "");
    out[value.name] = s === "" ? value.default : s;
  }
  return out;
}

// Escapes a value for where a placeholder lands: @name:yaml@ inside a single-quoted YAML string, @name:json@ inside a
// JSON string, @name:heredoc@ inside an unquoted shell heredoc, @name:nix@ inside a double-quoted Nix string. Formats
// apply left to right.
const FORMATS = {
  yaml: (v) => v.replaceAll("'", "''"),
  json: (v) => JSON.stringify(v).slice(1, -1),
  heredoc: (v) => v.replace(/[\\$`]/g, "\\$&"),
  nix: (v) => v.replace(/[\\"]/g, "\\$&").replaceAll("${", "\\${"),
};

// The picked OpenID Connect 1.0 client: its key when the client data has it, otherwise the guide's default client.
export function normalizeClient(data, key) {
  return (data.clients || []).some((c) => c.key === key) ? key : data.oidc_default;
}

function clientEntry(data, key) {
  if (!data.clients) throw new Error("the openid connect client data is not loaded");
  const k = normalizeClient(data, key);
  return data.clients.find((c) => c.key === k);
}

// Values that follow from the picks rather than the reader, such as where a file lives on the chosen system: for each
// name, the first entry whose `when` matches.
function derived(data, picks) {
  const out = {};
  for (const [name, entries] of Object.entries(data.derived || {})) {
    const entry = entries.find((e) => matches(e.when, picks));
    if (entry) out[name] = entry.value;
  }
  return out;
}

export function assemble(data, fileName, picks, raw = {}) {
  const file = data.files.find((f) => f.name === fileName);
  if (!file) throw new Error(`unknown file ${fileName}`);
  if (file.when && !matches(file.when, picks)) return null;
  // Pieces can also depend on whether the picked client is public, which isn't an axis of its own.
  const client = picks.oidc === "on" ? clientEntry(data, picks.client) : null;
  const scope = client ? { ...picks, "oidc-client": client.config.oidc.clients[0].public === true ? "public" : "confidential" } : picks;
  const pieces = file.pieces.filter((p) => matches(p.when, scope));
  if (pieces.length === 0) return null;
  const filled = { ...values(data, raw), ...derived(data, scope) };
  return pieces
    .map((p) => p.text)
    .join("")
    .replace(/@([a-z][a-z0-9-]*)((?::[a-z]+)*)@/g, (match, name, fmts) => {
      // Inserted whole: its text is never scanned for placeholders, so the client data can't name one.
      if (name === "oidc" && fmts === "" && client) return oidcConfig(client, filled);
      if (!(name in filled)) throw new Error(`unknown placeholder ${match}`);
      return fmts
        .split(":")
        .slice(1)
        .reduce((v, fmt) => {
          if (!(fmt in FORMATS)) throw new Error(`unknown format ${fmt} in ${match}`);
          return FORMATS[fmt](v);
        }, filled[name]);
    });
}

export function combinations(data) {
  let out = [{}];
  for (const axis of data.axes) {
    const next = [];
    for (const picks of out) {
      const choices = requirementMet(axis, picks) ? available(axis, picks) : [];
      if (choices.length === 0) next.push(picks);
      else for (const value of choices) next.push({ ...picks, [axis.name]: value });
    }
    out = next;
  }
  return out;
}

export function picksFromQuery(data, search) {
  const params = new URLSearchParams(search);
  const picks = normalizePicks(data, Object.fromEntries(data.axes.map((a) => [a.name, params.get(a.name)])));
  if (picks.oidc === "on" && params.get("client")) picks.client = data.clients ? normalizeClient(data, params.get("client")) : params.get("client");
  return picks;
}

export function picksToQuery(picks) {
  return new URLSearchParams(picks).toString();
}
