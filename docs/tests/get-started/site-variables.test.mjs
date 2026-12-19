// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { test } from "node:test";
import assert from "node:assert/strict";
import { DEFAULTS, initSiteVariables } from "../../assets/js/site-variables.js";

const target = () => {
  const handlers = {};
  return { handlers, addEventListener: (type, fn) => (handlers[type] = fn), fire: (type, ev = {}) => handlers[type]?.(ev) };
};

const page = () => {
  const inputs = Object.fromEntries(Object.keys(DEFAULTS).map((name) => [name, { ...target(), type: name === "tls" ? "checkbox" : "text", value: "", checked: false, focus() {} }]));
  const form = { ...target(), querySelector: (sel) => inputs[sel.replace("#site-variable-", "")] };
  const elements = { "site-variables-panel": target(), "site-variables-form": form, "site-variables-url": { value: "" }, "site-variables-reset": target() };
  const root = {
    getElementById: (id) => elements[id],
    querySelectorAll: () => [],
    documentElement: { classList: { add() {}, remove() {} } },
  };
  return { root, inputs, panel: elements["site-variables-panel"] };
};

const memory = () => {
  const m = new Map();
  return { getItem: (k) => (m.has(k) ? m.get(k) : null), setItem: (k, v) => m.set(k, String(v)) };
};

test("the panel opens with values another part of the page saved since it loaded", () => {
  globalThis.window = target();
  const storage = memory();
  const { root, inputs, panel } = page();
  initSiteVariables({ getOrCreateInstance: () => ({ hide() {} }) }, root, storage);
  storage.setItem("site-variable-domain", "mydomain.org");
  panel.fire("show.bs.offcanvas");
  assert.equal(inputs.domain.value, "mydomain.org");
});
