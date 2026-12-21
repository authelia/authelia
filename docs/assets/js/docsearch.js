// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import docsearch from "@docsearch/js";

const search = docsearch({
    container: "#docsearch",
    appId: "BIQ7DDWR39",
    indices: ["Production"],
    apiKey: "27590c872bf247526427720080358240",
    insights: true,
});

// Loaded on demand by search.js, which sends this event.
document.getElementById("docsearch").addEventListener("search:open", () => search.open());
