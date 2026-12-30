// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { browserStorage } from "./storage.js";

export const DEFAULTS = {
    host: "authelia",
    port: 9091,
    tls: false,
    domain: "example.com",
    "subdomain-authelia": "auth",
};

const storageKey = (name) => `site-variable-${name}`;

export function formatDomain(domain, format) {
    if (format === "regex") {
        return domain.replaceAll(".", "\\.");
    }

    if (format === "dn") {
        return `DC=${domain.split(".").join(",DC=")}`;
    }

    return domain;
}

export function display(name, value) {
    if (name === "tls") {
        return value ? "https" : "http";
    }

    return String(value);
}

export function autheliaURL(values) {
    return `https://${values["subdomain-authelia"]}.${values.domain}/`;
}

const allowed = {
    domain: /^[a-zA-Z0-9.-]+$/,
    "subdomain-authelia": /^[a-zA-Z0-9-]+$/,
    host: /^[a-zA-Z0-9.-]+$/,
    port: /^[0-9]+$/,
};

const clean = (name, raw) => {
    let s = String(raw ?? "").trim();

    if (name === "domain" || name === "host") {
        s = s.replace(/^[a-z][a-z0-9+.-]*:\/\//i, "").split("/")[0];
    }

    const pattern = allowed[name];

    if (pattern) {
        s = [...s].filter((c) => pattern.test(c)).join("");
    }

    return s.replace(/^[.-]+|[.-]+$/g, "");
};

export function normalize(values) {
    const out = {};

    for (const [name, fallback] of Object.entries(DEFAULTS)) {
        const value = values[name];

        if (typeof fallback === "boolean") {
            out[name] = value === true || value === "true";
        } else if (typeof fallback === "number") {
            const n = parseInt(String(value ?? "").trim(), 10);

            out[name] = Number.isInteger(n) && n > 0 && n < 65536 ? n : fallback;
        } else {
            const s = clean(name, value);

            out[name] = s === "" ? fallback : s;
        }
    }

    return out;
}

export function parseStored(name, raw) {
    if (raw === null || raw === undefined || raw === "") {
        return undefined;
    }

    const fallback = DEFAULTS[name];

    if (typeof fallback === "boolean") {
        return raw === "true";
    }

    if (typeof fallback === "number") {
        return parseInt(raw, 10);
    }

    return raw;
}

export function apply(values, root = document) {
    for (const name of Object.keys(DEFAULTS)) {
        for (const el of root.querySelectorAll(`.${storageKey(name)}`)) {
            el.textContent = display(name, values[name]);
        }
    }

    for (const format of ["regex", "dn"]) {
        for (const el of root.querySelectorAll(`.${storageKey("domain")}-${format}`)) {
            el.textContent = formatDomain(values.domain, format);
        }
    }
}

export function loadSaved(storage) {
    const stored = {};

    for (const name of Object.keys(DEFAULTS)) {
        const value = storage ? parseStored(name, storage.getItem(storageKey(name))) : undefined;

        if (value !== undefined) {
            stored[name] = value;
        }
    }

    return normalize(stored);
}

const field = (form, name) => form.querySelector(`#${storageKey(name)}`);

export function readForm(form) {
    const values = {};

    for (const name of Object.keys(DEFAULTS)) {
        const el = field(form, name);

        values[name] = el.type === "checkbox" ? el.checked : el.value;
    }

    return values;
}

export function fillForm(form, values) {
    for (const name of Object.keys(DEFAULTS)) {
        const el = field(form, name);

        if (el.type === "checkbox") {
            el.checked = values[name];
        } else {
            el.value = String(values[name]);
        }
    }
}

export function initSiteVariables(Offcanvas, root = document, storage = browserStorage()) {
    let saved = loadSaved(storage);

    apply(saved, root);

    const panel = root.getElementById("site-variables-panel");
    const form = root.getElementById("site-variables-form");
    const url = root.getElementById("site-variables-url");
    let open = false;

    window.addEventListener("storage", (ev) => {
        if (!ev.key || !ev.key.startsWith("site-variable-")) {
            return;
        }

        saved = loadSaved(storage);

        if (!open) {
            apply(saved, root);
        }
    });

    if (!panel || !form) {
        return;
    }

    const preview = () => {
        const draft = normalize(readForm(form));

        apply(draft, root);

        if (url) {
            url.value = autheliaURL(draft);
        }

        return draft;
    };

    for (const [name, pattern] of Object.entries(allowed)) {
        field(form, name).addEventListener("beforeinput", (ev) => {
            if (ev.data && !pattern.test(ev.data)) {
                ev.preventDefault();
            }
        });
    }

    panel.addEventListener("show.bs.offcanvas", () => {
        open = true;
        root.documentElement.classList.add("au-sitevars-open");
        fillForm(form, saved);
        preview();
    });
    panel.addEventListener("shown.bs.offcanvas", () => field(form, "domain").focus());
    panel.addEventListener("hidden.bs.offcanvas", () => {
        open = false;
        root.documentElement.classList.remove("au-sitevars-open");
        apply(saved, root);
    });

    form.addEventListener("input", preview);
    root.getElementById("site-variables-reset").addEventListener("click", () => {
        fillForm(form, DEFAULTS);
        preview();
    });
    form.addEventListener("submit", (ev) => {
        ev.preventDefault();
        saved = preview();

        if (storage) {
            for (const [name, value] of Object.entries(saved)) {
                storage.setItem(storageKey(name), String(value));
            }
        }

        Offcanvas.getOrCreateInstance(panel).hide();
    });
}
