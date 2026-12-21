// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

export default {
  bracketSameLine: true,
  embeddedLanguageFormatting: "off",
  endOfLine: "lf",
  experimentalTernaries: true,
  overrides: [
    {
      files: ["*.json"],
      options: {
        printWidth: 1,
      },
    },
    {
      // Matches web/prettier.config.mjs.
      files: ["assets/js/**/*.js"],
      options: {
        bracketSameLine: false,
        experimentalTernaries: false,
        printWidth: 120,
        quoteProps: "as-needed",
        tabWidth: 4,
      },
    },
  ],
  printWidth: 100000,
  quoteProps: "consistent",
  singleQuote: false,
  tabWidth: 2,
  trailingComma: "all",
};
