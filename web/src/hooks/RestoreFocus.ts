// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { RefObject, useCallback, useEffect, useRef, useState } from "react";

interface Request {
    target: RefObject<HTMLElement | null>;
}

export const useRestoreFocus = (disabled = false) => {
    const originRef = useRef<Element | null>(null);
    const handledRef = useRef<null | Request>(null);
    const [request, setRequest] = useState<null | Request>(null);

    useEffect(() => {
        if (request === null || disabled || handledRef.current === request) return;

        const apply = () => {
            handledRef.current = request;

            const target = request.target.current;
            const active = document.activeElement;

            if (active === null || active === originRef.current || active.contains(target)) target?.focus();
        };

        if (document.hasFocus()) {
            apply();

            return;
        }

        window.addEventListener("focus", apply, { once: true });

        return () => window.removeEventListener("focus", apply);
    }, [disabled, request]);

    const captureFocus = useCallback(() => {
        originRef.current = document.activeElement;
    }, []);

    const restoreFocus = useCallback((target: RefObject<HTMLElement | null>) => setRequest({ target }), []);

    return { captureFocus, restoreFocus };
};

export default useRestoreFocus;
