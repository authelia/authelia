// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import i18next from "i18next";

import { formatDuration } from "@utils/Duration";

afterEach(() => {
    i18next.languages = undefined as any;
});

it.each([
    [7776000, "90 days"],
    [3600, "1 hour"],
    [5400, "1 hour, 30 minutes"],
    [90061, "1 day, 1 hour"],
    [45, "45 seconds"],
    [0, "0 seconds"],
])("formats %i seconds as %s", (seconds, expected) => {
    i18next.languages = ["en"];

    expect(formatDuration(seconds)).toBe(expected);
});

it("uses the current language", () => {
    i18next.languages = ["fr", "en"];

    expect(formatDuration(7776000)).toMatch(/^90\sjours$/);
});
