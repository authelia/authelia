// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

export const PasswordMaxLength = 256;

const encoder = new TextEncoder();

export function isPasswordTooLong(value: string) {
    return encoder.encode(value).length > PasswordMaxLength;
}
