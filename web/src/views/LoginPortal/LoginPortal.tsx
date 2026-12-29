// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { Fragment, ReactNode, createContext, lazy, use, useCallback, useEffect, useRef, useState } from "react";

import { Outlet, useLocation } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";

import {
    AuthenticatedRoute,
    ExternalIdentityLinkRoute,
    IndexRoute,
    SecondFactorPasswordSubRoute,
    SecondFactorPushSubRoute,
    SecondFactorRoute,
    SecondFactorTOTPSubRoute,
    SecondFactorWebAuthnSubRoute,
} from "@constants/Routes";
import {
    ExternalIdentityError,
    ExternalIdentityLinkProvider,
    RedirectionURL,
    RequestMethod,
} from "@constants/SearchParams";
import { useLocalStorageMethodContext } from "@contexts/LocalStorageMethodContext";
import { useNotifications } from "@contexts/NotificationsContext";
import { useConfiguration } from "@hooks/Configuration";
import { useQueryParam } from "@hooks/QueryParam";
import { useRedirector } from "@hooks/Redirector";
import { useRouterNavigate } from "@hooks/RouterNavigate";
import { useAutheliaState } from "@hooks/State";
import { useUserInfoPOST } from "@hooks/UserInfo";
import { SecondFactorMethod } from "@models/Methods";
import { UserInfo } from "@models/UserInfo";
import { postExternalIdentityStart } from "@services/ExternalIdentity";
import { checkSafeRedirection } from "@services/SafeRedirection";
import { clearSignedOutNotice, hasSignedOutNotice } from "@services/SignedOutNotice";
import { AuthenticationLevel } from "@services/State";
import LoadingPage from "@views/LoadingPage/LoadingPage";
import PasswordChangeRequiredForm from "@views/LoginPortal/PasswordChangeRequired/PasswordChangeRequiredForm";

const AuthenticatedView = lazy(() => import("@views/LoginPortal/AuthenticatedView/AuthenticatedView"));
const FirstFactorForm = lazy(() => import("@views/LoginPortal/FirstFactor/FirstFactorForm"));
const SecondFactorForm = lazy(() => import("@views/LoginPortal/SecondFactor/SecondFactorForm"));

export interface Props {
    duoSelfEnrollment: boolean;
    externalIdentityLogin: boolean;
    federationLogin: boolean;
    federationUpstreamHost: string;
    passkeyLogin: boolean;
    rememberMe: boolean;
    resetPassword: boolean;
    resetPasswordCustomURL: string;
    registrationURL: string;
}

const RedirectionErrorMessage =
    "Redirection was determined to be unsafe and aborted ensure the redirection URL is correct";

const resolveSecondFactorMethod = function (
    preferred: SecondFactorMethod,
    available: Set<SecondFactorMethod>,
    userInfo: UserInfo,
): SecondFactorMethod {
    if (available.has(preferred)) {
        return preferred;
    }

    const registered: [SecondFactorMethod, boolean][] = [
        [SecondFactorMethod.TOTP, userInfo.has_totp],
        [SecondFactorMethod.WebAuthn, userInfo.has_webauthn],
        [SecondFactorMethod.MobilePush, userInfo.has_duo],
    ];

    const fallback = registered.find(([method, has]) => has && available.has(method));

    return fallback ? fallback[0] : [...available][0];
};

const LoginPortal = function (props: Props) {
    const location = useLocation();
    const redirectionURL = useQueryParam(RedirectionURL);
    const requestMethod = useQueryParam(RequestMethod);
    const linkProviderParam = useQueryParam(ExternalIdentityLinkProvider);
    const openIDConnectError = useQueryParam(ExternalIdentityError);
    const { createErrorNotification } = useNotifications();
    const [firstFactorDisabled, setFirstFactorDisabled] = useState(true);
    const [broadcastRedirect, setBroadcastRedirect] = useState(false);
    const [signedOut] = useState(hasSignedOutNotice);
    const linkStartedRef = useRef(false);
    const redirector = useRedirector();
    const { localStorageMethod } = useLocalStorageMethodContext();
    const { t: translate } = useTranslation();

    const { data: state, error: fetchStateError, refetch: refetchState } = useAutheliaState();
    const authenticated = state !== undefined && state.authentication_level >= AuthenticationLevel.OneFactor;
    const { data: userInfo, error: fetchUserInfoError, refetch: refetchUserInfo } = useUserInfoPOST(authenticated);
    const { data: configuration, error: fetchConfigurationError } = useConfiguration(authenticated);

    const navigate = useRouterNavigate();

    const fetchState = useCallback(() => {
        void refetchState();
    }, [refetchState]);

    // The sign in form clears the notice once it's shown, which never happens for a user who is already signed in.
    useEffect(() => {
        if (authenticated) {
            clearSignedOutNotice();
        }
    }, [authenticated]);

    useEffect(() => {
        if (fetchStateError) {
            createErrorNotification(translate("There was an issue retrieving the current user state"));
        }
    }, [fetchStateError, createErrorNotification, translate]);

    useEffect(() => {
        if (fetchConfigurationError) {
            createErrorNotification(translate("There was an issue retrieving global configuration"));
        }
    }, [fetchConfigurationError, createErrorNotification, translate]);

    useEffect(() => {
        if (fetchUserInfoError) {
            createErrorNotification(translate("There was an issue retrieving user preferences"));
        }
    }, [fetchUserInfoError, createErrorNotification, translate]);

    useEffect(() => {
        if (openIDConnectError) {
            createErrorNotification(translate("There was an issue signing in with the external provider"));
        }
    }, [openIDConnectError, createErrorNotification, translate]);

    // The link is only in progress on the link page and the second factor pages it continues to, the index page is always
    // the plain login page.
    const linkProvider = location.pathname === IndexRoute ? undefined : linkProviderParam;
    const linkPage = location.pathname === ExternalIdentityLinkRoute && !!linkProvider;

    const authenticationComplete =
        state !== undefined &&
        ((configuration?.available_methods?.size === 0 &&
            state.authentication_level >= AuthenticationLevel.OneFactor) ||
            state.authentication_level === AuthenticationLevel.TwoFactor);

    const handleExternalIdentityLink = useCallback(async () => {
        if (!linkProvider || !authenticationComplete) {
            return false;
        }

        // The link has already started so nothing else may act until the user is sent to the authorization URL.
        if (linkStartedRef.current) {
            return true;
        }

        linkStartedRef.current = true;

        try {
            const response = await postExternalIdentityStart(linkProvider, {
                keepMeLoggedIn: false,
                requestMethod,
                targetURL: redirectionURL,
            });

            redirector(response.authorization_url);
        } catch (err) {
            console.error(err);

            linkStartedRef.current = false;

            createErrorNotification(translate("There was an issue signing in with the external provider"));

            return false;
        }

        return true;
    }, [
        linkProvider,
        authenticationComplete,
        requestMethod,
        redirectionURL,
        redirector,
        createErrorNotification,
        translate,
    ]);

    const handleRedirection = useCallback(async () => {
        if (!redirectionURL) {
            return false;
        }

        const shouldRedirect = authenticationComplete || broadcastRedirect;

        if (!shouldRedirect) {
            return false;
        }

        try {
            const res = await checkSafeRedirection(redirectionURL);
            if (res?.ok) {
                redirector(redirectionURL);
            } else {
                createErrorNotification(translate(RedirectionErrorMessage));
            }
        } catch {
            createErrorNotification(translate(RedirectionErrorMessage));
        }

        return true;
    }, [redirectionURL, authenticationComplete, broadcastRedirect, redirector, createErrorNotification, translate]);

    const handleAuthenticationNavigation = useCallback(() => {
        if (state!.authentication_level === AuthenticationLevel.Unauthenticated) {
            setFirstFactorDisabled(false);

            if (!linkPage) {
                navigate(IndexRoute);
            }
        } else if (state!.authentication_level >= AuthenticationLevel.OneFactor && userInfo && configuration) {
            if (configuration.available_methods.size === 0) {
                navigate(AuthenticatedRoute, false);
            } else {
                const method = resolveSecondFactorMethod(
                    localStorageMethod || userInfo.method,
                    configuration.available_methods,
                    userInfo,
                );

                if (!state!.factor_knowledge) {
                    navigate(`${SecondFactorRoute}${SecondFactorPasswordSubRoute}`);
                } else if (method === SecondFactorMethod.WebAuthn) {
                    navigate(`${SecondFactorRoute}${SecondFactorWebAuthnSubRoute}`);
                } else if (method === SecondFactorMethod.MobilePush) {
                    navigate(`${SecondFactorRoute}${SecondFactorPushSubRoute}`);
                } else {
                    navigate(`${SecondFactorRoute}${SecondFactorTOTPSubRoute}`);
                }
            }
        }
    }, [state, userInfo, configuration, navigate, localStorageMethod, linkPage]);

    useEffect(() => {
        (async function () {
            if (!state) {
                return;
            }

            const resumed = await handleExternalIdentityLink();
            if (resumed) {
                return;
            }

            const redirected = await handleRedirection();
            if (redirected) {
                return;
            }

            handleAuthenticationNavigation();
        })();
    }, [
        state,
        redirectionURL,
        navigate,
        userInfo,
        setFirstFactorDisabled,
        configuration,
        createErrorNotification,
        redirector,
        broadcastRedirect,
        localStorageMethod,
        translate,
        handleAuthenticationNavigation,
        handleExternalIdentityLink,
        handleRedirection,
    ]);

    const handleChannelStateChange = async () => {
        setBroadcastRedirect(true);
        fetchState();
    };

    const handleAuthSuccess = async (redirectionURL: string | undefined) => {
        // The link continues from the state once the user is signed in, so the redirection waits until it's done.
        if (redirectionURL && !linkPage) {
            redirector(redirectionURL);
        } else {
            fetchState();
        }
    };

    const passwordChangeRequired = state !== undefined && state.password_change_required === true;

    const firstFactorReady =
        state !== undefined &&
        !passwordChangeRequired &&
        state.authentication_level === AuthenticationLevel.Unauthenticated &&
        (location.pathname === IndexRoute || linkPage);

    const firstFactorForm = (externalIdentityLink?: string) => (
        <ComponentOrLoading ready={firstFactorReady}>
            <FirstFactorForm
                disabled={firstFactorDisabled}
                externalIdentityLogin={props.externalIdentityLogin}
                externalIdentityLink={externalIdentityLink}
                federationLogin={props.federationLogin}
                federationUpstreamHost={props.federationUpstreamHost}
                passkeyLogin={props.passkeyLogin}
                rememberMe={props.rememberMe}
                resetPassword={props.resetPassword}
                resetPasswordCustomURL={props.resetPasswordCustomURL}
                registrationURL={props.registrationURL}
                signedOut={signedOut && !externalIdentityLink}
                onAuthenticationStart={() => setFirstFactorDisabled(true)}
                onAuthenticationStop={() => setFirstFactorDisabled(false)}
                onAuthenticationSuccess={handleAuthSuccess}
                onChannelStateChange={handleChannelStateChange}
            />
        </ComponentOrLoading>
    );

    const passwordChangeRequiredForm = passwordChangeRequired ? (
        <PasswordChangeRequiredForm username={state!.username} onPasswordChanged={fetchState} />
    ) : undefined;

    const views: LoginPortalViews = {
        authenticated: userInfo ? <AuthenticatedView userInfo={userInfo} /> : null,
        externalIdentityLink: passwordChangeRequiredForm ?? firstFactorForm(linkProvider),
        firstFactor: passwordChangeRequiredForm ?? firstFactorForm(),
        secondFactor:
            state && userInfo && configuration ? (
                <SecondFactorForm
                    authenticationLevel={state.authentication_level}
                    factorKnowledge={state.factor_knowledge}
                    userInfo={userInfo}
                    configuration={configuration}
                    duoSelfEnrollment={props.duoSelfEnrollment}
                    onMethodChanged={() => void refetchUserInfo()}
                    onAuthenticationSuccess={handleAuthSuccess}
                />
            ) : null,
    };

    return (
        <LoginPortalViewsContext value={views}>
            <Outlet />
        </LoginPortalViewsContext>
    );
};

interface LoginPortalViews {
    authenticated: ReactNode;
    externalIdentityLink: ReactNode;
    firstFactor: ReactNode;
    secondFactor: ReactNode;
}

const LoginPortalViewsContext = createContext<LoginPortalViews | null>(null);

function useLoginPortalView(view: keyof LoginPortalViews) {
    const views = use(LoginPortalViewsContext);

    if (views === null) {
        throw new Error("Login portal views must be rendered within the LoginPortal route");
    }

    return views[view];
}

export function FirstFactorView() {
    return useLoginPortalView("firstFactor");
}

export function ExternalIdentityLinkView() {
    return useLoginPortalView("externalIdentityLink");
}

export function SecondFactorView() {
    return useLoginPortalView("secondFactor");
}

export function AuthenticatedRouteView() {
    return useLoginPortalView("authenticated");
}

interface ComponentOrLoadingProps {
    readonly ready: boolean;
    readonly children: ReactNode;
}

function ComponentOrLoading(props: ComponentOrLoadingProps) {
    return (
        <Fragment>
            <div className={props.ready ? "hidden" : ""}>
                <LoadingPage />
            </div>
            {props.ready ? props.children : null}
        </Fragment>
    );
}

export default LoginPortal;
