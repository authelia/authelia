// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import {
    ErrorComponentProps,
    Outlet,
    RouterHistory,
    createRootRoute,
    createRoute,
    createRouter,
    lazyRouteComponent,
} from "@tanstack/react-router";

import {
    AuthenticatedRoute,
    ConsentCompletionSubRoute,
    ConsentDecisionSubRoute,
    ConsentOpenIDDeviceAuthorizationSubRoute,
    ConsentOpenIDSubRoute,
    ConsentRoute,
    ErrorRoute,
    ExternalIdentityLinkRoute,
    IndexRoute,
    LogoutRoute,
    ResetPasswordStep1Route,
    ResetPasswordStep2Route,
    RevokeOneTimeCodeRoute,
    RevokeResetPasswordRoute,
    SecondFactorPasswordSubRoute,
    SecondFactorPushSubRoute,
    SecondFactorRoute,
    SecondFactorTOTPSubRoute,
    SecondFactorWebAuthnSubRoute,
    SecuritySubRoute,
    SettingsExternalIdentitySubRoute,
    SettingsGroupManagementSubRoute,
    SettingsRoute,
    SettingsTwoFactorAuthenticationSubRoute,
    SettingsUserManagementSubRoute,
} from "@constants/Routes";
import {
    requireAdministration,
    requireExternalIdentityLogin,
    requireOneFactor,
    requireResetPasswordSelfService,
} from "@root/router/Guards";
import { PortalSearch, parseSearch, stringifySearch } from "@root/router/Search";
import { getBasePath } from "@utils/BasePath";
import {
    getDuoSelfEnrollment,
    getExternalIdentityLogin,
    getPasskeyLogin,
    getRegistrationURL,
    getRememberMe,
    getResetPassword,
    getResetPasswordCustomURL,
} from "@utils/Configuration";
import LoadingPage from "@views/LoadingPage/LoadingPage";
import LoginPortal, {
    AuthenticatedRouteView,
    ExternalIdentityLinkView,
    FirstFactorView,
    SecondFactorView,
} from "@views/LoginPortal/LoginPortal";

const rootRoute = createRootRoute({
    component: Outlet,
    validateSearch: (search: Record<string, unknown>) => search as PortalSearch,
});

const loginRoute = createRoute({
    component: function LoginPortalRoute() {
        return (
            <LoginPortal
                duoSelfEnrollment={getDuoSelfEnrollment()}
                externalIdentityLogin={getExternalIdentityLogin()}
                passkeyLogin={getPasskeyLogin()}
                rememberMe={getRememberMe()}
                resetPassword={getResetPassword()}
                resetPasswordCustomURL={getResetPasswordCustomURL()}
                registrationURL={getRegistrationURL()}
            />
        );
    },
    getParentRoute: () => rootRoute,
    id: "login",
});

const firstFactorRoute = createRoute({
    component: FirstFactorView,
    getParentRoute: () => loginRoute,
    path: IndexRoute,
});

const externalIdentityLinkRoute = createRoute({
    component: ExternalIdentityLinkView,
    getParentRoute: () => loginRoute,
    path: ExternalIdentityLinkRoute,
});

const secondFactorRoute = createRoute({
    component: SecondFactorView,
    getParentRoute: () => loginRoute,
    path: SecondFactorRoute,
});

const secondFactorPasswordRoute = createRoute({
    component: lazyRouteComponent(
        () => import("@views/LoginPortal/SecondFactor/SecondFactorForm"),
        "PasswordMethodView",
    ),
    getParentRoute: () => secondFactorRoute,
    path: SecondFactorPasswordSubRoute,
});

const secondFactorOneTimePasswordRoute = createRoute({
    component: lazyRouteComponent(
        () => import("@views/LoginPortal/SecondFactor/SecondFactorForm"),
        "OneTimePasswordMethodView",
    ),
    getParentRoute: () => secondFactorRoute,
    path: SecondFactorTOTPSubRoute,
});

const secondFactorWebAuthnRoute = createRoute({
    component: lazyRouteComponent(
        () => import("@views/LoginPortal/SecondFactor/SecondFactorForm"),
        "WebAuthnMethodView",
    ),
    getParentRoute: () => secondFactorRoute,
    path: SecondFactorWebAuthnSubRoute,
});

const secondFactorPushNotificationRoute = createRoute({
    component: lazyRouteComponent(
        () => import("@views/LoginPortal/SecondFactor/SecondFactorForm"),
        "PushNotificationMethodView",
    ),
    getParentRoute: () => secondFactorRoute,
    path: SecondFactorPushSubRoute,
});

const authenticatedRoute = createRoute({
    component: AuthenticatedRouteView,
    getParentRoute: () => loginRoute,
    path: AuthenticatedRoute,
});

// Any other path lands on the login portal, which sends the user where their session belongs.
const fallbackRoute = createRoute({
    component: () => null,
    getParentRoute: () => loginRoute,
    path: "$",
});

const consentRoute = createRoute({
    component: lazyRouteComponent(() => import("@views/ConsentPortal/ConsentPortal")),
    getParentRoute: () => rootRoute,
    path: ConsentRoute,
});

const consentOpenIDDecisionRoute = createRoute({
    component: lazyRouteComponent(() => import("@views/ConsentPortal/ConsentPortal"), "OpenIDConnectDecisionView"),
    getParentRoute: () => consentRoute,
    path: `${ConsentOpenIDSubRoute}${ConsentDecisionSubRoute}` as const,
});

const consentOpenIDDeviceAuthorizationRoute = createRoute({
    component: lazyRouteComponent(
        () => import("@views/ConsentPortal/ConsentPortal"),
        "OpenIDConnectDeviceAuthorizationView",
    ),
    getParentRoute: () => consentRoute,
    path: `${ConsentOpenIDSubRoute}${ConsentOpenIDDeviceAuthorizationSubRoute}` as const,
});

const consentCompletionRoute = createRoute({
    component: lazyRouteComponent(() => import("@views/ConsentPortal/CompletionView")),
    getParentRoute: () => consentRoute,
    path: ConsentCompletionSubRoute,
});

const errorRoute = createRoute({
    component: lazyRouteComponent(() => import("@views/Error/ErrorView")),
    getParentRoute: () => rootRoute,
    path: ErrorRoute,
});

const logoutRoute = createRoute({
    component: lazyRouteComponent(() => import("@views/LoginPortal/SignOut/SignOut")),
    getParentRoute: () => rootRoute,
    path: LogoutRoute,
});

const resetPasswordStep1Route = createRoute({
    beforeLoad: requireResetPasswordSelfService,
    component: lazyRouteComponent(() => import("@views/ResetPassword/ResetPasswordStep1")),
    getParentRoute: () => rootRoute,
    path: ResetPasswordStep1Route,
});

const resetPasswordStep2Route = createRoute({
    component: lazyRouteComponent(() => import("@views/ResetPassword/ResetPasswordStep2")),
    getParentRoute: () => rootRoute,
    path: ResetPasswordStep2Route,
});

const revokeOneTimeCodeRoute = createRoute({
    component: lazyRouteComponent(() => import("@views/Revoke/RevokeOneTimeCodeView")),
    getParentRoute: () => rootRoute,
    path: RevokeOneTimeCodeRoute,
});

const revokeResetPasswordRoute = createRoute({
    component: lazyRouteComponent(() => import("@views/Revoke/RevokeResetPasswordTokenView")),
    getParentRoute: () => rootRoute,
    path: RevokeResetPasswordRoute,
});

const settingsRoute = createRoute({
    beforeLoad: requireOneFactor,
    component: lazyRouteComponent(() => import("@views/Settings/SettingsRouter")),
    getParentRoute: () => rootRoute,
    path: SettingsRoute,
});

const settingsIndexRoute = createRoute({
    component: lazyRouteComponent(() => import("@views/Settings/SettingsRouter"), "SettingsView"),
    getParentRoute: () => settingsRoute,
    path: IndexRoute,
});

const settingsSecurityRoute = createRoute({
    component: lazyRouteComponent(() => import("@views/Settings/SettingsRouter"), "SecurityView"),
    getParentRoute: () => settingsRoute,
    path: SecuritySubRoute,
});

const settingsTwoFactorAuthenticationRoute = createRoute({
    component: lazyRouteComponent(() => import("@views/Settings/SettingsRouter"), "TwoFactorAuthenticationView"),
    getParentRoute: () => settingsRoute,
    path: SettingsTwoFactorAuthenticationSubRoute,
});

const settingsExternalIdentityRoute = createRoute({
    beforeLoad: requireExternalIdentityLogin,
    component: lazyRouteComponent(() => import("@views/Settings/SettingsRouter"), "ExternalIdentityView"),
    getParentRoute: () => settingsRoute,
    path: SettingsExternalIdentitySubRoute,
});

const settingsUserManagementRoute = createRoute({
    beforeLoad: requireAdministration("user_management"),
    component: lazyRouteComponent(() => import("@views/Settings/SettingsRouter"), "UserManagementRouteView"),
    getParentRoute: () => settingsRoute,
    path: SettingsUserManagementSubRoute,
});

const settingsGroupManagementRoute = createRoute({
    beforeLoad: requireAdministration("group_management"),
    component: lazyRouteComponent(() => import("@views/Settings/SettingsRouter"), "GroupManagementRouteView"),
    getParentRoute: () => settingsRoute,
    path: SettingsGroupManagementSubRoute,
});

export const routeTree = rootRoute.addChildren([
    loginRoute.addChildren([
        firstFactorRoute,
        externalIdentityLinkRoute,
        secondFactorRoute.addChildren([
            secondFactorPasswordRoute,
            secondFactorOneTimePasswordRoute,
            secondFactorWebAuthnRoute,
            secondFactorPushNotificationRoute,
        ]),
        authenticatedRoute,
        fallbackRoute,
    ]),
    consentRoute.addChildren([
        consentOpenIDDecisionRoute,
        consentOpenIDDeviceAuthorizationRoute,
        consentCompletionRoute,
    ]),
    errorRoute,
    logoutRoute,
    resetPasswordStep1Route,
    resetPasswordStep2Route,
    revokeOneTimeCodeRoute,
    revokeResetPasswordRoute,
    settingsRoute.addChildren([
        settingsIndexRoute,
        settingsSecurityRoute,
        settingsTwoFactorAuthenticationRoute,
        settingsExternalIdentityRoute,
        settingsUserManagementRoute,
        settingsGroupManagementRoute,
    ]),
]);

// The portal has no error boundary on purpose: a failed chunk leaves the page empty, which the integration suites
// detect and reload, so route errors are rethrown rather than rendered and the router's own global boundary, which
// would otherwise catch them and render its error panel, is disabled.
function RethrowError({ error }: ErrorComponentProps): never {
    throw error;
}

export function createAppRouter(history?: RouterHistory) {
    return createRouter({
        basepath: getBasePath() || "/",
        defaultErrorComponent: RethrowError,
        defaultPendingComponent: LoadingPage,
        disableGlobalCatchBoundary: true,
        history,
        parseSearch,
        routeTree,
        stringifySearch,
    });
}

export const router = createAppRouter();

declare module "@tanstack/react-router" {
    interface Register {
        router: typeof router;
    }
}
