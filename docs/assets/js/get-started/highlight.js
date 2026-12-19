// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

// Highlights the get started guide's assembled files in the browser, where Hugo's Chroma can't reach them. Tokens carry
// Chroma's class names so the site's code palette applies, and joined together they are always the original text.
// Small on purpose: it knows only the shapes of the files this guide writes.

// Scans one line with an ordered list of [sticky regex, class or function returning a class] rules; the first rule
// that matches at the current position wins, and any character no rule matches is plain text.
const scan = (line, rules, out, start = 0) => {
  let i = start;
  while (i < line.length) {
    let matched = false;
    for (const [re, cls] of rules) {
      re.lastIndex = i;
      const m = re.exec(line);
      if (!m || m[0].length === 0) continue;
      out.push([typeof cls === "function" ? cls(m[0], line, i) : cls, m[0]]);
      i += m[0].length;
      matched = true;
      break;
    }
    if (!matched) out.push([null, line[i++]]);
  }
  return out;
};

const sticky = (source) => new RegExp(source, "y");
const WS = [sticky(/\s+/.source), null];
const SQ = [sticky(/'(?:[^']|'')*'/.source), "s1"];
const DQ = [sticky(/"(?:[^"\\]|\\.)*"/.source), "s2"];
const TRAILING_COMMENT = [sticky(/(?<=^|\s)#.*/.source), "c"];

const YAML_VALUE = [WS, TRAILING_COMMENT, SQ, DQ, [sticky(/(?:true|false|null)(?=$|[\s,\]}])/.source), "kc"], [sticky(/-?\d+(?:\.\d+)?(?=$|[\s,\]}])/.source), "m"], [sticky(/[[\]{},]|[|>][-+]?(?=$)/.source), "p"], [sticky(/[^\s'"#[\]{},]+/.source), null]];
const YAML_KEY = /^(\s*)((?:- )*)('(?:[^']|'')*'|"(?:[^"\\]|\\.)*"|[^\s'"#\-[\]{}][^:#]*?|-[^\s:#][^:#]*?)(:)(?=\s|$)/;

const yaml = (line, out) => {
  if (/^(---|\.\.\.)$/.test(line)) return out.push(["p", line]);
  const lead = line.match(/^\s*/)[0];
  if (lead) out.push([null, lead]);
  if (line.startsWith("#", lead.length)) return out.push(["c", line.slice(lead.length)]);
  const key = line.match(YAML_KEY);
  let i = lead.length;
  if (key) {
    for (const dash of key[2].match(/- /g) || []) out.push(["p", "-"], [null, " "]);
    out.push(["nt", key[3]], ["p", key[4]]);
    i = key[0].length;
  } else {
    const dashes = line.slice(i).match(/^(?:- ?)+/);
    if (dashes) {
      for (const d of dashes[0].match(/- ?/g)) out.push(["p", "-"], ...(d.length > 1 ? [[null, " "]] : []));
      i += dashes[0].length;
    }
  }
  return scan(line, YAML_VALUE, out, i);
};

const SHELL_KEYWORDS = new Set(["if", "then", "else", "elif", "fi", "for", "while", "until", "do", "done", "case", "esac", "in", "function", "return"]);
const SHELL_BUILTINS = new Set(["echo", "printf", "cd", "set", "read", "exit", "umask", "export", "local", "test", "source", "trap", "shift"]);
const SHELL = [
  WS,
  TRAILING_COMMENT,
  [sticky(/'[^']*'/.source), "s1"],
  DQ,
  [sticky(/\$\{[^}]*\}|\$[A-Za-z_]\w*|\$[0-9@#?$!*-]/.source), "nv"],
  [sticky(/\|\||&&|>>|[|;&<>=]/.source), "o"],
  [
    sticky(/[A-Za-z0-9_./:@%+,-]+/.source),
    (w) =>
      SHELL_KEYWORDS.has(w) ? "k"
      : SHELL_BUILTINS.has(w) ? "nb"
      : null,
  ],
];
const shell = (line, out, index) => (index === 0 && line.startsWith("#!") ? out.push(["ch", line]) : scan(line, SHELL, out));

const NGINX = [WS, TRAILING_COMMENT, SQ, DQ, [sticky(/\$\w+/.source), "nv"], [sticky(/[;{}]/.source), "p"], [sticky(/(?:on|off)(?=[\s;])/.source), "no"], [sticky(/[^\s;{}$"'#]+/.source), "s"]];
const nginx = (line, out) => {
  const head = line.match(/^(\s*)([A-Za-z_][\w.-]*)/);
  if (!head || line.trimStart().startsWith("#")) return scan(line, NGINX, out);
  if (head[1]) out.push([null, head[1]]);
  out.push(["k", head[2]]);
  return scan(line, NGINX, out, head[0].length);
};

const CADDY = [WS, TRAILING_COMMENT, DQ, [sticky(/[{}]/.source), "p"], [sticky(/[^\s{}"#]+/.source), null]];
const caddyfile = (line, out) => {
  const head = line.match(/^(\s*)([^\s{}#]+)/);
  if (!head) return scan(line, CADDY, out);
  if (head[1]) out.push([null, head[1]]);
  out.push([!head[1] && /\{\s*$/.test(line) ? "nt" : "k", head[2]]);
  return scan(line, CADDY, out, head[0].length);
};

const JSON_RULES = [WS, [sticky(/"(?:[^"\\]|\\.)*"/.source), (s, line, i) => (/^\s*:/.test(line.slice(i + s.length)) ? "nt" : "s2")], [sticky(/(?:true|false|null)\b/.source), "kc"], [sticky(/-?\d+(?:\.\d+)?/.source), "m"], [sticky(/[{}[\],:]/.source), "p"]];
const json = (line, out) => scan(line, JSON_RULES, out);

const LANGUAGES = { yaml, shell, nginx, caddyfile, json };

// Returns [class, text] pairs for a whole file; class is null for plain text, and adjacent plain text is merged.
export function tokens(lang, text) {
  const highlight = LANGUAGES[lang];
  if (!highlight) return [[null, text]];
  const out = [];
  text.split("\n").forEach((line, index, lines) => {
    highlight(line, out, index);
    if (index < lines.length - 1) out.push([null, "\n"]);
  });
  return out.reduce((merged, token) => {
    const last = merged.at(-1);
    if (last && last[0] === null && token[0] === null) last[1] += token[1];
    else merged.push([...token]);
    return merged;
  }, []);
}
