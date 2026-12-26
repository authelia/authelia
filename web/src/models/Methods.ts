// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

export enum SecondFactorMethod {
    TOTP = 1,
    WebAuthn,
    MobilePush,
}

// Whether the second factor is needed to continue to where the user is going, which is unknown when there is nowhere to
// go or the level it requires couldn't be determined.
export enum SecondFactorRequirement {
    Unknown = 0,
    Required,
    NotRequired,
}
