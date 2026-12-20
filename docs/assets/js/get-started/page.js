// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

// Wires the get started guide: reads the picks (shared URL, then this browser, then defaults), fills each file block
// from assemble.js and shows only the prose for the current picks.

import { assemble, matches, normalizeClient, normalizePicks, picksFromQuery, picksToQuery, requirementMet } from "./assemble.js";
import { matches as clientMatches } from "../clients-filter.js";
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
  return withClient(normalizePicks(data, Object.fromEntries(data.axes.map((a) => [a.name, read(storage, pickKey(a.name))]))), read(storage, pickKey("client")));
}

// The client isn't an axis, so it's carried across normalizing the picks, and only while OpenID Connect is on.
const withClient = (picks, client) => (picks.oidc === "on" && client ? { ...picks, client } : picks);

const clientLabel = (c) => c.label;
const SHOWN = 24;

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
  let loading = null;
  const search = root.getElementById("gs-client-search");
  const list = root.getElementById("gs-client-list");

  // The client data is fetched the first time it's needed, then the page renders again with it.
  const loadClients = () => {
    if (data.clients || loading || !data.clientsUrl) return;
    loading = fetch(data.clientsUrl)
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error(`${r.status}`))))
      .then((clients) => {
        data.clients = clients;
        if (picks.oidc === "on") picks = { ...picks, client: normalizeClient(data, picks.client) };
        if (search?.value.trim()) renderList();
        render();
      })
      .catch(() => {
        loading = null;
        for (const code of root.querySelectorAll("[data-gs-file]")) if (picks.oidc === "on") code.textContent = "The client guides couldn't be loaded. Reload the page to try again.";
      });
  };

  const save = () => {
    for (const axis of data.axes) {
      if (axis.name in picks) write(storage, pickKey(axis.name), picks[axis.name]);
    }
    if (picks.client) write(storage, pickKey("client"), picks.client);
    window.history.replaceState(null, "", `?${picksToQuery(picks)}${window.location.hash}`);
  };

  const option = (c) => {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "au-gs-client-option";
    button.dataset.gsClient = c.key;
    button.textContent = clientLabel(c);
    return button;
  };

  // Shows the popular clients until something is typed, then the matching ones.
  const renderList = () => {
    if (!list || !data.clients) return;
    const query = search.value.trim();
    const shown = data.clients.filter((c) => (query === "" ? c.popular : clientMatches({ name: clientLabel(c).toLowerCase(), category: c.category, categoryName: c.category.toLowerCase(), popular: c.popular }, query, "all"))).slice(0, SHOWN);
    list.replaceChildren(...shown.map(option));
    if (shown.length === 0) list.textContent = "No client guide matches.";
  };

  const renderClient = () => {
    const client = data.clients?.find((c) => c.key === picks.client);
    for (const button of list?.querySelectorAll("[data-gs-client]") ?? []) button.setAttribute("aria-pressed", String(button.dataset.gsClient === picks.client));
    if (!client) return;
    const policy = client.config.oidc.clients[0].authorization_policy;
    const type = client.config.oidc.clients[0].public === true ? "public" : "confidential";
    for (const el of root.querySelectorAll("[data-gs-client-name]")) el.textContent = clientLabel(client);
    for (const el of root.querySelectorAll("[data-gs-client-default-id]")) el.textContent = client.clientId;
    for (const el of root.querySelectorAll("[data-gs-client-link]")) el.href = `${client.url}${client.anchor ? `#${client.anchor}` : ""}`;
    for (const el of root.querySelectorAll("[data-gs-client-policy]")) el.hidden = el.dataset.gsClientPolicy !== policy;
    for (const el of root.querySelectorAll("[data-gs-client-type]")) el.hidden = el.dataset.gsClientType !== type;
    const field = form.querySelector('[data-gs-value="oidc-client-id"]');
    if (field) field.placeholder = client.clientId;
  };

  const values = () => Object.fromEntries(names.map((n) => [n, read(storage, valueKey(n)) ?? form.querySelector(`[data-gs-value="${n}"]`).value]));

  const render = () => {
    for (const fieldset of form.querySelectorAll("[data-gs-axis]")) {
      const axis = fieldset.getAttribute("data-gs-axis");
      fieldset.hidden = !(axis in picks);
      const input = fieldset.querySelector(`input[value="${picks[axis]}"]`);
      if (input) input.checked = true;
      // A choice that can't apply to the other picks is hidden, e.g. Traefik on bare-metal.
      for (const choice of fieldset.querySelectorAll("input[data-gs-requires]")) {
        const hide = !requirementMet({ requires: JSON.parse(choice.dataset.gsRequires) }, picks);
        choice.hidden = hide;
        fieldset.querySelector(`label[for="${choice.id}"]`).hidden = hide;
      }
    }
    for (const el of root.querySelectorAll(".au-gs-when, .au-gs-cond")) el.hidden = !matches(whenOf(el, data), picks);
    for (const el of form.querySelectorAll("[data-gs-value-when]")) el.hidden = !matches(JSON.parse(el.dataset.gsValueWhen), picks);
    const waiting = picks.oidc === "on" && !data.clients;
    if (waiting) loadClients();
    else renderClient();
    for (const input of form.querySelectorAll("[data-gs-value]")) {
      if (input !== root.activeElement) input.value = read(storage, valueKey(input.getAttribute("data-gs-value"))) ?? "";
    }
    const filled = values();
    for (const code of root.querySelectorAll("[data-gs-file]")) {
      if (waiting) {
        code.textContent = "Loading the client guides…";
        continue;
      }
      const name = code.getAttribute("data-gs-file");
      const text = assemble(data, name, picks, filled);
      code.closest(".au-gs-file").hidden = text === null;
      if (text !== null) paint(code, data.files.find((f) => f.name === name).lang, text);
    }
    for (const name of data.values.map((v) => v.name)) {
      const fallback = name === "oidc-client-id" ? data.clients?.find((c) => c.key === picks.client)?.clientId : data.values.find((v) => v.name === name).default;
      for (const el of root.querySelectorAll(`.${valueKey(name)}`)) el.textContent = filled[name] || fallback;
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
    const next = normalizePicks(data, { ...picks, [input.name.replace(/^gs-/, "")]: input.value });
    picks = withClient(next, picks.client ?? (data.clients ? normalizeClient(data, read(storage, pickKey("client"))) : read(storage, pickKey("client"))));
    if (picks.oidc === "on" && data.clients) picks.client = normalizeClient(data, picks.client);
    save();
    render();
  });

  search?.addEventListener("focus", loadClients);
  search?.addEventListener("input", () => {
    loadClients();
    renderList();
    renderClient();
  });
  list?.addEventListener("click", (ev) => {
    const button = ev.target.closest("[data-gs-client]");
    if (!button) return;
    // A client ID typed for one client doesn't belong to the next.
    if (button.dataset.gsClient !== picks.client) write(storage, valueKey("oidc-client-id"), "");
    picks = { ...picks, client: button.dataset.gsClient };
    save();
    render();
  });

  window.addEventListener("storage", (ev) => {
    if (ev.key && ev.key.startsWith("site-variable-")) render();
  });
  root.getElementById("site-variables-panel")?.addEventListener("hidden.bs.offcanvas", render);

  root.documentElement.classList.add("au-gs-ready");
  render();
}
