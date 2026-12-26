// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import docsearch from "@docsearch/js";

const version = document.getElementById("docsearch").dataset.version;

const search = docsearch({
    container: "#docsearch",
    appId: "BIQ7DDWR39",
    indices: [
        version ? { name: "Production", searchParameters: { facetFilters: [`version:${version}`] } } : "Production",
    ],
    apiKey: "27590c872bf247526427720080358240",
    insights: true,
});

document.getElementById("docsearch").addEventListener("search:open", () => search.open());
