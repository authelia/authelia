// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useCallback, useRef, useState } from "react";

type PromisifiedFunction<Ret> = (..._args: any) => Promise<Ret>;

export interface RemoteCallOptions {
    resetDataOnCall?: boolean;
}

export function useRemoteCall<Ret>(
    fn: PromisifiedFunction<Ret>,
    options?: RemoteCallOptions,
): [Ret | undefined, () => void, boolean, Error | undefined] {
    const [data, setData] = useState(undefined as Ret | undefined);
    const [inProgress, setInProgress] = useState(false);
    const [error, setError] = useState(undefined as Error | undefined);
    const generationRef = useRef(0);

    const resetDataOnCall = options?.resetDataOnCall ?? false;

    const fnCallback = useCallback(() => fn(), [fn]);

    const triggerCallback = useCallback(() => {
        const generation = ++generationRef.current;

        (async () => {
            try {
                setInProgress(true);
                setError(undefined);

                if (resetDataOnCall) {
                    setData(undefined);
                }

                const res = await fnCallback();

                if (generation === generationRef.current) setData(res);
            } catch (err) {
                console.error(err);

                if (generation === generationRef.current) setError(err as Error);
            } finally {
                if (generation === generationRef.current) setInProgress(false);
            }
        })();
    }, [setInProgress, setError, fnCallback, resetDataOnCall]);

    return [data, triggerCallback, inProgress, error];
}
