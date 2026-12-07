// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useFlow, useFlowPresent } from "@hooks/Flow";
import { renderHookWithRouter } from "@utils/Testing";

vi.mock("@constants/SearchParams", () => ({
    Flow: "flow",
    FlowID: "flow_id",
    RedirectionURL: "rd",
    SubFlow: "subflow",
}));

it("returns flow parameters when present", async () => {
    const { result } = await renderHookWithRouter(() => useFlow(), { path: "/?flow=login&flow_id=123&subflow=auth" });
    expect(result.current).toEqual({ flow: "login", id: "123", subflow: "auth" });
});

it("returns undefined values when parameters are absent", async () => {
    const { result } = await renderHookWithRouter(() => useFlow(), { path: "/" });
    expect(result.current).toEqual({ flow: undefined, id: undefined, subflow: undefined });
});

it("returns true when flow is present", async () => {
    const { result } = await renderHookWithRouter(() => useFlowPresent(), { path: "/?flow=login" });
    expect(result.current).toBe(true);
});

it("returns true when redirection is present", async () => {
    const { result } = await renderHookWithRouter(() => useFlowPresent(), { path: "/?rd=https://example.com" });
    expect(result.current).toBe(true);
});

it("returns false when neither flow nor redirection is present", async () => {
    const { result } = await renderHookWithRouter(() => useFlowPresent(), { path: "/" });
    expect(result.current).toBe(false);
});
