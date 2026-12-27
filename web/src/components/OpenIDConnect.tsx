// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import {
    CircleUserRound,
    Home,
    KeyRound,
    Lock,
    Mail,
    Phone,
    RefreshCw,
    Shield,
    Terminal,
    UserRound,
    Users,
} from "lucide-react";

import {
    ScopeAddress,
    ScopeAutheliaBearerAuthz,
    ScopeAutheliaPAM,
    ScopeBoundKey,
    ScopeEmail,
    ScopeGroups,
    ScopeOfflineAccess,
    ScopeOnlineAccess,
    ScopeOpenID,
    ScopePhone,
    ScopeProfile,
} from "@constants/OpenIDConnect";

export function ScopeAvatar(scope: string) {
    switch (scope) {
        case ScopeOpenID:
            return <CircleUserRound className="size-5" />;
        case ScopeOfflineAccess:
        case ScopeOnlineAccess:
            return <RefreshCw className="size-5" />;
        case ScopeProfile:
            return <UserRound className="size-5" />;
        case ScopeGroups:
            return <Users className="size-5" />;
        case ScopeEmail:
            return <Mail className="size-5" />;
        case ScopePhone:
            return <Phone className="size-5" />;
        case ScopeAddress:
            return <Home className="size-5" />;
        case ScopeAutheliaBearerAuthz:
            return <Lock className="size-5" />;
        case ScopeAutheliaPAM:
            return <Terminal className="size-5" />;
        case ScopeBoundKey:
            return <KeyRound className="size-5" />;
        default:
            return <Shield className="size-5" />;
    }
}

export function ScopeDescription(scope: string): string {
    switch (scope) {
        case ScopeOpenID:
            return "Use OpenID to verify your identity";
        case ScopeOfflineAccess:
            return "Automatically refresh these permissions without user interaction";
        case ScopeOnlineAccess:
            return "Automatically refresh these permissions while you're signed in";
        case ScopeProfile:
            return "Access your profile information";
        case ScopeGroups:
            return "Access your group membership";
        case ScopeEmail:
            return "Access your email addresses";
        case ScopePhone:
            return "Access your phone number";
        case ScopeAddress:
            return "Access your address";
        case ScopeAutheliaBearerAuthz:
            return "Access protected resources logged in as you";
        case ScopeAutheliaPAM:
            return "Authenticate to a Linux system as you";
        case ScopeBoundKey:
            return "Bind your identity to a key held by this application";
        default:
            return scope;
    }
}
