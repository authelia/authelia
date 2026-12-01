// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { MobileCredentialPictures } from "@constants/MobileCredentialPictures";

function codePoints(value: string) {
    return Array.from(value).map((c) => `U+${c.codePointAt(0)?.toString(16).toUpperCase()}`);
}

it("has 100 pictures", () => {
    expect(MobileCredentialPictures).toHaveLength(100);
});

it("has distinct pictures and names", () => {
    expect(new Set(MobileCredentialPictures.map((p) => p.emoji)).size).toBe(100);
    expect(new Set(MobileCredentialPictures.map((p) => p.name)).size).toBe(100);

    for (const picture of MobileCredentialPictures) {
        expect(picture.emoji).not.toBe("");
        expect(picture.name).not.toBe("");
    }
});

it.each([
    [0, ["U+1F436"], "Dog"],
    [43, ["U+1F308"], "Rainbow"],
    [99, ["U+2708", "U+FE0F"], "Aeroplane"],
])("matches the specification at index %i", (index, points, name) => {
    expect(codePoints(MobileCredentialPictures[index].emoji)).toEqual(points);
    expect(MobileCredentialPictures[index].name).toBe(name);
});
