// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

/**
 *  Username and group name rules are served by the user-fields endpoint and compiled from there.
 **/
export const REGEX = {
    EMAIL: /^[a-zA-Z0-9+_~!#$%&'*/=?^{|}-]+(?:\.[a-zA-Z0-9+_~!#$%&'*/=?^{|}-]+)*@(?:[a-zA-Z0-9-]+\.)+[a-zA-Z0-9-]+$/,
    TELEPHONE_NUMBER: /^\+?[0-9 ()./-]{3,32}$/,
};
