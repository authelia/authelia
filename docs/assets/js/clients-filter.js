// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

export function matches(card, query, category) {
    if (category === "popular" && !card.popular) {
        return false;
    }

    if (category !== "all" && category !== "popular" && card.category !== category) {
        return false;
    }

    const q = query.trim().toLowerCase();

    return q === "" || card.name.includes(q) || card.categoryName.includes(q);
}

const decodeHash = (hash) => {
    try {
        return decodeURIComponent(hash.replace(/^#/, ""));
    } catch {
        return "";
    }
};

export function initialState(hash, search) {
    const category = decodeHash(hash) || "all";
    const query = new URLSearchParams(search).get("q") ?? "";

    return { category, query };
}

export function initClientDirectory(root = document) {
    const input = root.getElementById("client-search");

    if (!input) {
        return;
    }

    const cards = [...root.querySelectorAll(".au-client-card")].map((el) => ({
        el,
        name: el.dataset.name,
        category: el.dataset.category,
        categoryName: el.dataset.categoryName,
        popular: el.dataset.popular === "true",
    }));
    const chips = [...root.querySelectorAll(".au-directory-chips .au-chip")];
    const valid = new Set(chips.map((c) => c.dataset.category));
    const empty = root.querySelector(".au-directory-empty");
    const counter = root.querySelector(".au-directory-count");
    const state = initialState(location.hash, location.search);

    if (!valid.has(state.category)) {
        state.category = "all";
    }

    input.value = state.query;

    const filterClients = (query, category) => {
        let shown = 0;

        for (const c of cards) {
            const on = matches(c, query, category);

            c.el.classList.toggle("is-hidden", !on);

            if (on) {
                shown++;
            }
        }

        for (const chip of chips) {
            const on = chip.dataset.category === category;

            chip.classList.toggle("is-on", on);
            chip.setAttribute("aria-pressed", String(on));

            if (on) {
                const row = chip.parentElement;

                row.scrollLeft = chip.offsetLeft - row.offsetLeft - (row.clientWidth - chip.offsetWidth) / 2;
            }
        }

        empty.hidden = shown !== 0;
        counter.textContent = `Showing ${shown} of ${cards.length} guides`;

        return shown;
    };

    const apply = () => {
        filterClients(input.value, state.category);

        const url = new URL(location.href);

        if (input.value.trim()) {
            url.searchParams.set("q", input.value.trim());
        } else {
            url.searchParams.delete("q");
        }

        url.hash = state.category === "all" ? "" : state.category;
        history.replaceState(null, "", url);
    };

    input.addEventListener("input", apply);

    for (const chip of chips) {
        chip.addEventListener("click", () => {
            state.category = chip.dataset.category;
            apply();
        });
    }

    root.querySelector(".au-directory-clear")?.addEventListener("click", () => {
        input.value = "";
        state.category = "all";
        apply();
        input.focus();
    });

    window.addEventListener("hashchange", () => {
        const next = initialState(location.hash, "").category;

        state.category = valid.has(next) ? next : "all";
        filterClients(input.value, state.category);
    });

    filterClients(state.query, state.category);
}
