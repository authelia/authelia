// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import axios from "axios";

import { PostWithOptionalResponse, PostWithWarning } from "@services/Client";
import {
    completeResetPasswordProcess,
    deleteResetPasswordToken,
    initiateResetPasswordProcess,
    resetPassword,
} from "@services/ResetPassword";

vi.mock("axios");
vi.mock("@services/Api", () => ({
    CompleteResetPasswordPath: "/reset-password/finish",
    InitiateResetPasswordPath: "/reset-password/start",
    ResetPasswordPath: "/reset-password",
}));
vi.mock("@services/Client", () => ({
    PostWithOptionalResponse: vi.fn(),
    PostWithWarning: vi.fn(),
}));

it("initiates reset password process", async () => {
    (PostWithOptionalResponse as any).mockResolvedValue("response");
    const result = await initiateResetPasswordProcess("user");
    expect(PostWithOptionalResponse).toHaveBeenCalledWith("/reset-password/start", { username: "user" });
    expect(result).toBe("response");
});

it("completes reset password process", async () => {
    (PostWithOptionalResponse as any).mockResolvedValue("response");
    const result = await completeResetPasswordProcess("token123");
    expect(PostWithOptionalResponse).toHaveBeenCalledWith("/reset-password/finish", { token: "token123" });
    expect(result).toBe("response");
});

it("resets password and returns the warning", async () => {
    vi.mocked(PostWithWarning).mockResolvedValue({ warning: "password_reset_logout_incomplete" });
    const result = await resetPassword("newpass");
    expect(PostWithWarning).toHaveBeenCalledWith("/reset-password", { password: "newpass" });
    expect(result).toEqual({ warning: "password_reset_logout_incomplete" });
});

it("deletes reset password token with ok", async () => {
    const mockRes = { data: { status: "OK" }, status: 200 };
    (axios as any).mockResolvedValue(mockRes);
    const result = await deleteResetPasswordToken("token123");
    expect(axios).toHaveBeenCalledWith({
        data: { token: "token123" },
        method: "DELETE",
        url: "/reset-password",
    });
    expect(result).toEqual({ ok: true, status: 200 });
});

it("deletes reset password token with error", async () => {
    const mockRes = { data: { status: "KO" }, status: 400 };
    (axios as any).mockResolvedValue(mockRes);
    const result = await deleteResetPasswordToken("token123");
    expect(result).toEqual({ ok: false, status: 400 });
});
