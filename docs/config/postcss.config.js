// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import autoprefixer from "autoprefixer";
import purgeCSSPlugin from "@fullhuman/postcss-purgecss";

const purgecss = purgeCSSPlugin({
  content: ["./hugo_stats.json"],
  defaultExtractor: (content) => {
    const els = JSON.parse(content).htmlElements;
    return [...(els.tags || []), ...(els.classes || []), ...(els.ids || [])];
  },
  dynamicAttributes: [
    "aria-expanded",
    "data-bs-popper",
    "data-bs-target",
    "data-bs-theme",
    "data-dark-mode",
    "data-global-alert",
    "data-pane", // tabs.js
    "data-popper-placement",
    "data-sizes",
    "data-toggle-tab", // tabs.js
    "id",
    "size",
    "type",
  ],
  safelist: {
    standard: [
      "active",
      "btn-clipboard", // clipboards.js
      "clipboard", // clipboards.js
      "disabled",
      "hidden",
      "modal-backdrop", // search-modal.js
      "selected", // search-modal.js
      "show",
      "img-fluid",
      "blur-up",
      "lazyload",
      "lazyloaded",
      "alert-link",
      "container-fw ",
      "container-lg",
      "container-fluid",
      "offcanvas-backdrop",
      "figcaption",
      "dt",
      "dd",
      "showing",
      "hiding",
      "page-item",
      "page-link",
      "not-content",
      "copy",
      "btn-copy",
      "is-active",
      "is-hidden",
      "is-on",
      "au-gs-ready", // get-started/page.js
      "au-sitevars-open", // site-variables.js
    ],
    greedy: [/^DocSearch/, /^chroma$/], // chroma: Hugo stats omit highlighted token classes
  },
});

export default {
  plugins: [autoprefixer(), ...(process.env.HUGO_ENVIRONMENT === "production" ? [purgecss] : [])],
};
