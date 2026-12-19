// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { parse } from "yaml";
import { assemble, combinations } from "../../assets/js/get-started/assemble.js";

const data = parse(readFileSync(new URL("../../data/getstarted.yaml", import.meta.url), "utf8"));
data.clients = JSON.parse(readFileSync(new URL("../../data/getstarted_clients.json", import.meta.url), "utf8"));
const repo = new URL("../../../", import.meta.url).pathname;
const VALUES = { "domain": "example.com", "subdomain-authelia": "auth", "username": "john", "displayname": "John Doe", "email": "john@example.com" };

// Every distinct file the guide can produce, keyed by file name and text.
const files = new Map();
for (const picks of combinations(data))
  for (const file of data.files) {
    const text = assemble(data, file.name, picks, VALUES);
    if (text !== null) files.set(`${file.name}\0${text}`, { file, text, picks });
  }
// Every client's configuration too, which the combinations cover only for the default client.
for (const client of data.clients) {
  const picks = { ...combinations(data)[0], oidc: "on", client: client.key };
  const file = data.files.find((f) => f.name === "configuration");
  files.set(`${file.name}\0${client.key}`, { file, text: assemble(data, file.name, picks, VALUES), picks });
}
const byLang = (lang) => [...files.values()].filter((f) => f.file.lang === lang);

const lint = (lang, ext, argv) => {
  const dir = mkdtempSync(join(tmpdir(), "gs-format-"));
  try {
    const paths = byLang(lang).map(({ file, text }, i) => {
      const path = join(dir, `${file.name}-${i}.${ext}`);
      // Authelia renders template expressions before it parses the file, so lint what it parses.
      writeFileSync(path, lang === "yaml" ? text.replace(/\{\{.*?\}\}/g, "'TEMPLATE'") : text);
      return path;
    });
    return execFileSync(argv[0], [...argv.slice(1), ...paths], { encoding: "utf8", stdio: "pipe" });
  } catch (e) {
    return `${e.stdout || ""}${e.stderr || ""}`.replaceAll(dir, "") || String(e);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
};

test("every file starts with content, has no trailing spaces and ends with one newline", () => {
  for (const { file, text } of files.values()) {
    assert.doesNotMatch(text, /^\s*\n/, `${file.name} starts with a blank line`);
    assert.doesNotMatch(text, /[ \t]+$/m, `${file.name} has trailing spaces`);
    assert.match(text, /[^\n]\n$/, `${file.name} ends with one newline`);
  }
});

test("yaml files pass the repository's yamllint configuration", () => {
  assert.equal(lint("yaml", "yml", ["yamllint", "-c", join(repo, ".yamllint.yml"), "-f", "parsable"]).trim(), "");
});

test("shell scripts pass the repository's shellcheck configuration", () => {
  assert.equal(lint("shell", "sh", ["shellcheck", "--rcfile", join(repo, ".shellcheckrc"), "-f", "gcc"]).trim(), "");
});

test("caddyfiles are indented with tabs like caddy fmt", () => {
  for (const { text } of byLang("caddyfile")) assert.doesNotMatch(text, /^ +\S/m);
});

test("nginx files are indented by four spaces", () => {
  for (const { file, text } of byLang("nginx")) for (const line of text.split("\n")) assert.match(line, /^( {4})*(\S|$)/, `${file.name}: ${JSON.stringify(line)}`);
});

test("json files are indented by two spaces", () => {
  for (const { file, text } of byLang("json")) {
    JSON.parse(text);
    for (const line of text.split("\n")) assert.match(line, /^( {2})*(\S|$)/, `${file.name}: ${JSON.stringify(line)}`);
  }
});
