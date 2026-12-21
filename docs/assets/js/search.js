// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

export const isApple = (platform) => /(Mac|iPhone|iPod|iPad)/i.test(platform);

const isEditable = (el) => el?.isContentEditable || ["INPUT", "SELECT", "TEXTAREA"].includes(el?.tagName);

export const isShortcut = (ev) => {
    if ((ev.ctrlKey || ev.metaKey) && !ev.altKey && !ev.shiftKey) {
        return ev.key?.toLowerCase() === "k";
    }

    return ev.key === "/" && !ev.ctrlKey && !ev.metaKey && !ev.altKey && !isEditable(ev.target);
};

/**
 * DocSearch is large, so docsearch.js is only loaded when a search button is hovered, focused or clicked, or a search
 * shortcut is pressed. DocSearch handles the shortcuts itself once it's loaded.
 */
export function initSearch(root = document) {
    const mount = root.getElementById("docsearch");

    if (!mount?.dataset.src) {
        return;
    }

    const buttons = ["searchToggleMobile", "searchToggleDesktop", "searchToggleNotFound"]
        .map((id) => root.getElementById(id))
        .filter(Boolean);
    let loading = null;

    const load = () => {
        loading ??= new Promise((resolve, reject) => {
            const script = root.createElement("script");

            script.src = mount.dataset.src;
            script.integrity = mount.dataset.integrity;

            script.onload = () => {
                root.removeEventListener("keydown", onKeydown);
                resolve();
            };

            script.onerror = () => {
                loading = null;
                script.remove();
                reject(new Error("Failed to load the search"));
            };

            root.head.append(script);
        });

        return loading;
    };

    const open = () =>
        load().then(
            () => mount.dispatchEvent(new Event("search:open")),
            (err) => console.error(err),
        );
    const preload = () => load().catch(() => {});

    const onKeydown = (ev) => {
        if (isShortcut(ev)) {
            ev.preventDefault();
            open();
        }
    };

    for (const button of buttons) {
        button.addEventListener("pointerenter", preload);
        button.addEventListener("focus", preload);
        button.addEventListener("click", open);

        const hint = button.querySelector("kbd");

        if (hint && isApple(navigator.platform)) {
            hint.textContent = "⌘K";
        }
    }

    root.addEventListener("keydown", onKeydown);
}
