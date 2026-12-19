// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

// Wires the get started guide: reads the picks (shared URL, then this browser, then defaults), fills each file block
// from assemble.js and shows only the prose for the current picks.

import { assemble, matches, normalizePicks, picksFromQuery, picksToQuery } from "./assemble.js";
import { tokens } from "./highlight.js";

// Fills a code block with highlighted spans built from text nodes, so a reader's values are never parsed as markup.
const paint = (code, lang, text) =>
  code.replaceChildren(
    ...tokens(lang, text).map(([cls, part]) => {
      if (!cls) return document.createTextNode(part);
      const span = document.createElement("span");
      span.className = cls;
      span.textContent = part;
      return span;
    }),
  );
import { apply, loadSaved } from "../site-variables.js";

const pickKey = (axis) => `get-started-${axis}`;
const valueKey = (name) => `site-variable-${name}`;

const read = (storage, key) => {
  try {
    return storage ? storage.getItem(key) : null;
  } catch {
    return null;
  }
};

const write = (storage, key, value) => {
  try {
    if (storage) storage.setItem(key, value);
  } catch {
    // Storage can be unavailable (private browsing); the page still works for this visit.
  }
};

export function initialPicks(data, search, storage) {
  const params = new URLSearchParams(search);
  if (data.axes.some((a) => params.has(a.name))) return picksFromQuery(data, search);
  return normalizePicks(data, Object.fromEntries(data.axes.map((a) => [a.name, read(storage, pickKey(a.name))])));
}

const whenOf = (el, data) => {
  const when = {};
  for (const axis of data.axes) {
    const v = el.getAttribute(`data-gs-${axis.name}`);
    if (v !== null) when[axis.name] = v.split(" ");
  }
  return when;
};

export function initGetStarted(root = document, storage = window.localStorage) {
  const source = root.getElementById("gs-data");
  const form = root.getElementById("gs-picker");
  if (!source || !form) return;
  const data = JSON.parse(source.textContent);
  const names = ["domain", "subdomain-authelia", ...data.values.map((v) => v.name)];

  let picks = initialPicks(data, window.location.search, storage);

  const values = () => Object.fromEntries(names.map((n) => [n, read(storage, valueKey(n)) ?? form.querySelector(`[data-gs-value="${n}"]`).value]));

  const render = () => {
    for (const fieldset of form.querySelectorAll("[data-gs-axis]")) {
      const axis = fieldset.getAttribute("data-gs-axis");
      fieldset.hidden = !(axis in picks);
      const input = fieldset.querySelector(`input[value="${picks[axis]}"]`);
      if (input) input.checked = true;
    }
    for (const el of root.querySelectorAll(".au-gs-when")) el.hidden = !matches(whenOf(el, data), picks);
    for (const input of form.querySelectorAll("[data-gs-value]")) {
      if (input !== root.activeElement) input.value = read(storage, valueKey(input.getAttribute("data-gs-value"))) ?? "";
    }
    const filled = values();
    for (const code of root.querySelectorAll("[data-gs-file]")) {
      const name = code.getAttribute("data-gs-file");
      const text = assemble(data, name, picks, filled);
      code.closest(".au-gs-file").hidden = text === null;
      if (text !== null) paint(code, data.files.find((f) => f.name === name).lang, text);
    }
    for (const name of data.values.map((v) => v.name)) {
      for (const el of root.querySelectorAll(`.${valueKey(name)}`)) el.textContent = filled[name] || data.values.find((v) => v.name === name).default;
    }
    apply(loadSaved(storage), root);
  };

  for (const input of form.querySelectorAll("[data-gs-value]")) {
    input.value = read(storage, valueKey(input.getAttribute("data-gs-value"))) ?? "";
    input.addEventListener("input", () => {
      write(storage, valueKey(input.getAttribute("data-gs-value")), input.value);
      render();
    });
  }

  form.addEventListener("change", (ev) => {
    const input = ev.target;
    if (input.type !== "radio") return;
    picks = normalizePicks(data, { ...picks, [input.name.replace(/^gs-/, "")]: input.value });
    for (const axis of data.axes) {
      if (axis.name in picks) write(storage, pickKey(axis.name), picks[axis.name]);
    }
    window.history.replaceState(null, "", `?${picksToQuery(picks)}${window.location.hash}`);
    render();
  });

  window.addEventListener("storage", (ev) => {
    if (ev.key && ev.key.startsWith("site-variable-")) render();
  });
  root.getElementById("site-variables-panel")?.addEventListener("hidden.bs.offcanvas", render);

  root.documentElement.classList.add("au-gs-ready");
  render();
}
