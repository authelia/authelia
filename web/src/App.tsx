// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { Suspense } from "react";

import { CSPProvider } from "@base-ui/react/csp-provider";
import { QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";

import { TooltipProvider } from "@components/UI/Tooltip";
import LanguageContextProvider from "@contexts/LanguageContext";
import LocalStorageMethodContextProvider from "@contexts/LocalStorageMethodContext";
import NotificationsContextProvider from "@contexts/NotificationsContext";
import ThemeContextProvider from "@contexts/ThemeContext";
import { router } from "@root/router";
import { queryClient } from "@services/QueryClient";
import { getCSPNonce } from "@utils/Configuration";
import LoadingPage from "@views/LoadingPage/LoadingPage";

function App() {
    const { i18n } = useTranslation();

    return (
        <CSPProvider nonce={getCSPNonce()}>
            <QueryClientProvider client={queryClient}>
                <LanguageContextProvider i18n={i18n}>
                    <ThemeContextProvider>
                        <Suspense fallback={<LoadingPage />}>
                            <TooltipProvider>
                                <NotificationsContextProvider>
                                    <LocalStorageMethodContextProvider>
                                        <RouterProvider router={router} />
                                    </LocalStorageMethodContextProvider>
                                </NotificationsContextProvider>
                            </TooltipProvider>
                        </Suspense>
                    </ThemeContextProvider>
                </LanguageContextProvider>
            </QueryClientProvider>
        </CSPProvider>
    );
}

export default App;
