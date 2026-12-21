// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { test } from "node:test";
import assert from "node:assert/strict";
import { configureTabs } from "../../assets/js/tabs.js";

const element = (attrs, classes) => {
  const handlers = {};
  const list = new Set(classes);
  return {
    attrs,
    handlers,
    getAttribute: (name) => attrs[name] ?? null,
    setAttribute: (name, value) => (attrs[name] = String(value)),
    removeAttribute: (name) => delete attrs[name],
    classList: { add: (...c) => c.forEach((x) => list.add(x)), remove: (...c) => c.forEach((x) => list.delete(x)), contains: (c) => list.has(c) },
    addEventListener: (type, fn) => (handlers[type] = fn),
    fire: (type, ev) => handlers[type]?.(ev),
  };
};

const page = (blocks, formats = () => ["yaml", "toml"]) => {
  const tabs = [];
  const panes = [];
  for (let i = 0; i < blocks; i++) {
    for (const value of formats(i)) {
      const on = value === "yaml" ? ["active"] : [];
      const block = { "data-config-block": `config-${i}` };
      tabs.push(element({ ...block, "data-toggle-config-tab": value, "aria-selected": String(value === "yaml"), ...(value === "yaml" ? {} : { tabindex: "-1" }) }, on));
      panes.push(element({ ...block, "data-config-pane": value }, value === "yaml" ? ["show", "active"] : []));
    }
  }
  const root = {
    querySelectorAll: (sel) => {
      const m = /^\[data-(toggle-config-tab|config-pane)(?:=(\w+))?\]$/.exec(sel);
      if (!m) return [];
      const pool = m[1] === "toggle-config-tab" ? tabs : panes;
      const attr = `data-${m[1]}`;
      return pool.filter((el) => el.getAttribute(attr) !== null && (!m[2] || el.getAttribute(attr) === m[2]));
    },
  };
  return { root, tabs, panes };
};

const memory = () => {
  const m = new Map();
  return { getItem: (k) => (m.has(k) ? m.get(k) : null), setItem: (k, v) => m.set(k, String(v)) };
};

const browser = () => {
  const listeners = {};
  return { listeners, addEventListener: (type, fn) => (listeners[type] = fn), fire: (type, ev) => listeners[type]?.(ev) };
};

const active = (panes) => panes.filter((p) => p.classList.contains("show") && p.classList.contains("active")).map((p) => p.getAttribute("data-config-pane"));

test("a stored choice is applied to every block on load", () => {
  const { root, panes } = page(2);
  const storage = memory();
  storage.setItem("tab-preference-config", "toml");
  configureTabs("config", root, storage, browser());
  assert.deepEqual(active(panes), ["toml", "toml"]);
});

test("clicking a tab switches every block and stores the choice", () => {
  const { root, tabs, panes } = page(2);
  const storage = memory();
  configureTabs("config", root, storage, browser());
  const toml = tabs[3];
  toml.fire("click", { target: toml, currentTarget: toml, preventDefault() {} });
  assert.deepEqual(active(panes), ["toml", "toml"]);
  assert.equal(storage.getItem("tab-preference-config"), "toml");
});

test("a choice made in another browser tab switches this one", () => {
  const { root, panes } = page(2);
  const win = browser();
  configureTabs("config", root, memory(), win);
  win.fire("storage", { key: "tab-preference-config", newValue: "toml" });
  assert.deepEqual(active(panes), ["toml", "toml"]);
});

test("a stored value no tab has leaves the blocks as they are", () => {
  const { root, panes } = page(2);
  const storage = memory();
  storage.setItem("tab-preference-config", "json");
  configureTabs("config", root, storage, browser());
  assert.deepEqual(active(panes), ["yaml", "yaml"]);
});

test("a page without the group does nothing", () => {
  const { root } = page(0);
  const win = browser();
  configureTabs("config", root, memory(), win);
  assert.equal(win.listeners.storage, undefined);
});

test("switching updates which tabs assistive technology and the keyboard treat as selected", () => {
  const { root, tabs } = page(2);
  const storage = memory();
  storage.setItem("tab-preference-config", "toml");
  configureTabs("config", root, storage, browser());
  assert.deepEqual(
    tabs.map((t) => [t.getAttribute("data-toggle-config-tab"), t.getAttribute("aria-selected"), t.getAttribute("tabindex")]),
    [
      ["yaml", "false", "-1"],
      ["toml", "true", null],
      ["yaml", "false", "-1"],
      ["toml", "true", null],
    ],
  );
});

test("choosing a format only some blocks have leaves the other blocks on their current tab", () => {
  const { root, tabs, panes } = page(2, (i) => (i === 0 ? ["yaml", "toml", "json"] : ["yaml", "toml"]));
  const storage = memory();
  configureTabs("config", root, storage, browser());
  const json = tabs.find((t) => t.getAttribute("data-toggle-config-tab") === "json");
  json.fire("click", { target: json, currentTarget: json, preventDefault() {} });
  assert.deepEqual(active(panes), ["json", "yaml"]);
  assert.equal(storage.getItem("tab-preference-config"), "json");
});

test("tabs still switch when the browser blocks storage", (t) => {
  const { root, tabs, panes } = page(1);
  globalThis.window = {
    get localStorage() {
      throw new Error("blocked");
    },
    addEventListener: () => {},
  };
  t.after(() => delete globalThis.window);
  configureTabs("config", root);
  tabs[1].fire("click", { currentTarget: tabs[1], target: tabs[1], preventDefault: () => {} });
  assert.deepEqual(active(panes), ["toml"]);
});
