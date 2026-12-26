// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import css from "@eslint/css";
import json from "@eslint/json";
import markdown from "@eslint/markdown";
import stylistic from "@stylistic/eslint-plugin";
import prettier from "eslint-plugin-prettier";

// The @eslint/* packages are only here as parsers. Prettier does the formatting, so don't enable their
// `recommended` configs. The scriptRules must only cover what Prettier leaves alone.
const rules = { "prettier/prettier": "error" };

const scriptRules = {
  "@stylistic/padding-line-between-statements": ["error", { blankLine: "always", prev: ["const", "let"], next: "*" }, { blankLine: "any", prev: ["const", "let"], next: ["const", "let"] }, { blankLine: "always", prev: "*", next: ["block-like", "return"] }, { blankLine: "always", prev: "block-like", next: "*" }],
  "curly": ["error", "all"],
  "eqeqeq": "error",
  "no-var": "error",
  "object-shorthand": "error",
  "prefer-const": "error",
};

export default [
  {
    ignores: ["public/", "resources/", ".versions/", "content/reference/cli/", "hugo_stats.json", "test-results-*.json"],
  },
  {
    files: ["**/*.md"],
    language: "markdown/gfm",
    plugins: { markdown, prettier },
    rules,
  },
  {
    files: ["**/*.json"],
    language: "json/json",
    plugins: { json, prettier },
    rules,
  },
  {
    files: ["**/*.scss"],
    language: "css/css",
    // The CSS parser rejects SCSS outright unless recoverable errors are tolerated.
    languageOptions: { tolerant: true },
    plugins: { css, prettier },
    rules,
  },
  {
    files: ["**/*.{js,cjs,mjs}"],
    plugins: { prettier },
    rules,
  },
  {
    files: ["assets/js/**/*.js"],
    plugins: { "@stylistic": stylistic },
    rules: scriptRules,
  },
];
