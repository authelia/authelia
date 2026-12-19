// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { parse } from "yaml";
import { assemble, combinations } from "../../assets/js/get-started/assemble.js";
import { tokens } from "../../assets/js/get-started/highlight.js";

const data = parse(readFileSync(new URL("../../data/getstarted.yaml", import.meta.url), "utf8"));
data.clients = JSON.parse(readFileSync(new URL("../../data/getstarted_clients.json", import.meta.url), "utf8"));
const classOf = (lang, text, part) => tokens(lang, text).find(([, t]) => t === part)?.[0];

test("highlighting never changes the text of any file the guide produces", () => {
  const values = { "domain": "example.com", "subdomain-authelia": "auth", "username": "john", "displayname": `Seán O'Brien "$HOME" \`id\``, "email": "o'brien@example.com" };
  for (const picks of combinations(data))
    for (const file of data.files) {
      const text = assemble(data, file.name, picks, values);
      if (text !== null)
        assert.equal(
          tokens(file.lang, text)
            .map(([, t]) => t)
            .join(""),
          text,
          file.name,
        );
    }
});

test("yaml keys, strings, booleans, comments and markers get chroma's classes", () => {
  const y = "---\n## A comment.\nserver:\n  address: 'tcp://:9091'\n  enabled: true\n  list:\n    - \"a #b\"\n...\n";
  assert.equal(classOf("yaml", y, "## A comment."), "c");
  assert.equal(classOf("yaml", y, "server"), "nt");
  assert.equal(classOf("yaml", y, "address"), "nt");
  assert.equal(classOf("yaml", y, "'tcp://:9091'"), "s1");
  assert.equal(classOf("yaml", y, "true"), "kc");
  assert.equal(classOf("yaml", y, '"a #b"'), "s2");
  assert.equal(classOf("yaml", y, "---"), "p");
  assert.equal(classOf("yaml", y, "..."), "p");
  assert.equal(classOf("yaml", "'@type':\n  'x'\n", "'@type'"), "nt");
});

test("shell comments, strings, variables and keywords get chroma's classes", () => {
  const s = "#!/usr/bin/env bash\n# note\nif [ -n \"${VALUE}\" ]; then echo 'it''s'; fi\n";
  assert.equal(classOf("shell", s, "#!/usr/bin/env bash"), "ch");
  assert.equal(classOf("shell", s, "# note"), "c");
  assert.equal(classOf("shell", s, "if"), "k");
  assert.equal(classOf("shell", s, "echo"), "nb");
  assert.equal(classOf("shell", s, "'it'"), "s1");
  assert.equal(tokens("shell", s).find(([, t]) => t.includes("${VALUE}"))?.[0], "s2");
});

test("nginx, caddyfile and json get directives, strings and keys", () => {
  const n = "server {\n    ## note\n    listen 443 ssl;\n    set $upstream http://x;\n}\n";
  assert.equal(classOf("nginx", n, "listen"), "k");
  assert.equal(classOf("nginx", n, "## note"), "c");
  assert.equal(classOf("nginx", n, "$upstream"), "nv");
  assert.equal(classOf("nginx", n, ";"), "p");
  const c = "auth.example.com {\n\treverse_proxy authelia:9091\n}\n";
  assert.equal(classOf("caddyfile", c, "auth.example.com"), "nt");
  assert.equal(classOf("caddyfile", c, "reverse_proxy"), "k");
  const j = '{\n  "id": "john",\n  "groups": ["a"]\n}\n';
  assert.equal(classOf("json", j, '"id"'), "nt");
  assert.equal(classOf("json", j, '"john"'), "s2");
  assert.equal(classOf("json", j, "{"), "p");
});

test("an unknown language comes back as one plain token", () => {
  assert.deepEqual(tokens("text", "a b\n"), [[null, "a b\n"]]);
});
