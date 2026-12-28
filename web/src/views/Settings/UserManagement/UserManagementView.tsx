// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useCallback, useEffect, useMemo, useState } from "react";

import { KeyRound, LogOut, Mail, MoreVertical, Pencil, Plus, Trash2 } from "lucide-react";
import { useTranslation } from "react-i18next";

import { ColumnDef, DataTable, RowAction } from "@components/DataTable";
import { Button } from "@components/UI/Button";
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuSeparator,
} from "@components/UI/DropdownMenu";
import { useNotifications } from "@contexts/NotificationsContext";
import { useAdminAction } from "@hooks/AdminAction";
import { useAutheliaState } from "@hooks/State";
import { useAllUserInfoGET, useRefreshAllUserInfo } from "@hooks/UserManagement";
import { FormatDateHumanReadable } from "@i18n/formats";
import { UserDetailsExtended } from "@models/UserManagement";
import { Translate } from "@services/ErrorCode";
import { Method2FA, to2FAString, toSecondFactorMethodOptional } from "@services/UserInfo";
import { postSendResetPasswordEmailForUser } from "@services/UserManagement";
import VerifyActionDialog from "@views/Settings/Common/VerifyActionDialog";
import EditUserDialog from "@views/Settings/UserManagement/EditUserDialog";
import NewUserDialog from "@views/Settings/UserManagement/NewUserDialog";
import SetPasswordDialog from "@views/Settings/UserManagement/SetPasswordDialog";
import SignOutUserDialog from "@views/Settings/UserManagement/SignOutUserDialog";
import VerifyDeleteUserDialog from "@views/Settings/UserManagement/VerifyDeleteUserDialog";

interface MoreMenuAnchor {
    username: string;
    element: HTMLElement;
}

const methodText = (row: UserDetailsExtended, translate: Translate): string => {
    if (!row.has_totp && !row.has_webauthn && !row.has_duo) {
        return "";
    }

    const method = toSecondFactorMethodOptional(row.method as Method2FA | undefined);

    return method ? to2FAString(method, translate) : "";
};

const UserManagementView = () => {
    const { t: translate } = useTranslation("settings");
    const { createErrorNotification, createInfoNotification, createSuccessNotification } = useNotifications();

    const { data: users, error: fetchUsersError, isFetching: loading } = useAllUserInfoGET();
    const refreshUsers = useRefreshAllUserInfo();
    const { data: state } = useAutheliaState();
    const { pending: sendingResetEmail, run } = useAdminAction();

    const [selectedUser, setSelectedUser] = useState<null | UserDetailsExtended>(null);
    const [userToDelete, setUserToDelete] = useState("");
    const [userForPasswordReset, setUserForPasswordReset] = useState("");
    const [userForPasswordChange, setUserForPasswordChange] = useState("");
    const [userToSignOut, setUserToSignOut] = useState("");

    const [isEditUserDialogOpen, setIsEditUserDialogOpen] = useState(false);
    const [isNewUserDialogOpen, setIsNewUserDialogOpen] = useState(false);
    const [isVerifyDeleteUserDialogOpen, setIsVerifyDeleteUserDialogOpen] = useState(false);
    const [isPasswordResetDialogOpen, setIsPasswordResetDialogOpen] = useState(false);
    const [isPasswordChangeDialogOpen, setIsPasswordChangeDialogOpen] = useState(false);
    const [isSignOutDialogOpen, setIsSignOutDialogOpen] = useState(false);

    const [moreMenuAnchor, setMoreMenuAnchor] = useState<MoreMenuAnchor | null>(null);

    const fetchUsers = useCallback(() => {
        void refreshUsers();
    }, [refreshUsers]);

    useEffect(() => {
        if (fetchUsersError) {
            createErrorNotification(translate("There was an issue retrieving user info"));
        }
    }, [createErrorNotification, fetchUsersError, translate]);

    const handleOpenEditUserDialog = useCallback(
        (username: string) => {
            const user = users?.find((candidate) => candidate.username === username);

            if (!user) {
                createInfoNotification(translate("The user no longer exists"));

                return;
            }

            setSelectedUser(user);
            setIsEditUserDialogOpen(true);
        },
        [createInfoNotification, translate, users],
    );

    const handleCloseEditUserDialog = useCallback(() => {
        setIsEditUserDialogOpen(false);
    }, []);

    const handleOpenNewUserDialog = useCallback(() => {
        setIsNewUserDialogOpen(true);
    }, []);

    const handleCloseNewUserDialog = useCallback(() => {
        setIsNewUserDialogOpen(false);
    }, []);

    const handleOpenVerifyDeleteUserDialog = useCallback((username: string) => {
        setUserToDelete(username);
        setIsVerifyDeleteUserDialogOpen(true);
    }, []);

    const handleCloseVerifyDeleteUserDialog = useCallback(() => {
        setIsVerifyDeleteUserDialogOpen(false);
    }, []);

    const handleOpenPasswordResetDialog = useCallback((username: string) => {
        setUserForPasswordReset(username);
        setIsPasswordResetDialogOpen(true);
    }, []);

    const handleClosePasswordResetDialog = useCallback(() => {
        setIsPasswordResetDialogOpen(false);
    }, []);

    const handleOpenPasswordChangeDialog = useCallback((username: string) => {
        setUserForPasswordChange(username);
        setIsPasswordChangeDialogOpen(true);
    }, []);

    const handleClosePasswordChangeDialog = useCallback(() => {
        setIsPasswordChangeDialogOpen(false);
    }, []);

    const handleCloseSignOutDialog = useCallback(() => {
        setIsSignOutDialogOpen(false);
    }, []);

    const handleSendPasswordResetEmail = useCallback(
        () =>
            run(async () => {
                await postSendResetPasswordEmailForUser(userForPasswordReset);
                createSuccessNotification(translate("Password reset email sent successfully"));
                handleClosePasswordResetDialog();
            }, translate("Error sending password reset email")),
        [createSuccessNotification, handleClosePasswordResetDialog, run, translate, userForPasswordReset],
    );

    const handleCloseMoreMenu = useCallback(() => {
        setMoreMenuAnchor(null);
    }, []);

    const handleOpenMoreMenu = useCallback((username: string) => {
        const element = document.getElementById(`user-row-${username}-more`);

        if (!element) {
            return;
        }

        setMoreMenuAnchor({ element, username });
    }, []);

    const menuUsername = moreMenuAnchor?.username ?? "";

    const handleMenuResetEmail = useCallback(() => {
        handleCloseMoreMenu();
        handleOpenPasswordResetDialog(menuUsername);
    }, [handleCloseMoreMenu, handleOpenPasswordResetDialog, menuUsername]);

    const handleMenuChangePassword = useCallback(() => {
        handleCloseMoreMenu();
        handleOpenPasswordChangeDialog(menuUsername);
    }, [handleCloseMoreMenu, handleOpenPasswordChangeDialog, menuUsername]);

    const handleMenuSignOut = useCallback(() => {
        handleCloseMoreMenu();
        setUserToSignOut(menuUsername);
        setIsSignOutDialogOpen(true);
    }, [handleCloseMoreMenu, menuUsername]);

    const handleMenuEdit = useCallback(() => {
        handleCloseMoreMenu();
        handleOpenEditUserDialog(menuUsername);
    }, [handleCloseMoreMenu, handleOpenEditUserDialog, menuUsername]);

    const handleMenuDelete = useCallback(() => {
        handleCloseMoreMenu();
        handleOpenVerifyDeleteUserDialog(menuUsername);
    }, [handleCloseMoreMenu, handleOpenVerifyDeleteUserDialog, menuUsername]);

    const refreshedUser = users?.find((candidate) => candidate.username === selectedUser?.username);

    if (refreshedUser && refreshedUser !== selectedUser) {
        setSelectedUser(refreshedUser);
    }

    const isOwnRow = state !== undefined && moreMenuAnchor?.username.toLowerCase() === state.username.toLowerCase();

    const formatDate = useCallback(
        (value: string) =>
            translate("{{when, datetime}}", { formatParams: { when: FormatDateHumanReadable }, when: new Date(value) }),
        [translate],
    );

    const columns = useMemo<ColumnDef<UserDetailsExtended>[]>(
        () => [
            { field: "username", header: translate("Username"), value: (row) => row.username },
            {
                field: "display_name",
                header: translate("Display Name"),
                text: (row) => row.display_name ?? "",
                value: (row) => row.display_name || "-",
            },
            {
                field: "mail",
                header: translate("Email"),
                text: (row) => (row.mail ?? []).join("; "),
                value: (row) => (row.mail && row.mail.length > 0 ? row.mail.join(", ") : "-"),
            },
            {
                field: "last_logged_in",
                header: translate("Last Log In"),
                kind: "date",
                raw: (row) => (row.last_logged_in ? new Date(row.last_logged_in).getTime() : null),
                text: (row) => (row.last_logged_in ? new Date(row.last_logged_in).toISOString() : ""),
                value: (row) => (row.last_logged_in ? formatDate(row.last_logged_in) : "-"),
            },
            {
                field: "last_password_change",
                header: translate("Last Password Change"),
                kind: "date",
                raw: (row) => (row.last_password_change ? new Date(row.last_password_change).getTime() : null),
                text: (row) => (row.last_password_change ? new Date(row.last_password_change).toISOString() : ""),
                value: (row) => (row.last_password_change ? formatDate(row.last_password_change) : "-"),
            },
            {
                field: "user_created_at",
                header: translate("User Created At"),
                kind: "date",
                raw: (row) => (row.user_created_at ? new Date(row.user_created_at).getTime() : null),
                text: (row) => (row.user_created_at ? new Date(row.user_created_at).toISOString() : ""),
                value: (row) => (row.user_created_at ? formatDate(row.user_created_at) : "-"),
            },
            {
                field: "method",
                header: translate("Default 2FA Method"),
                text: (row) => methodText(row, translate),
                value: (row) => methodText(row, translate) || "-",
            },
            {
                field: "has_webauthn",
                header: translate("WebAuthn?"),
                hidden: true,
                value: (row) => (row.has_webauthn ? translate("Yes") : translate("No")),
            },
            {
                field: "has_totp",
                header: translate("Totp?"),
                hidden: true,
                value: (row) => (row.has_totp ? translate("Yes") : translate("No")),
            },
            {
                field: "has_duo",
                header: translate("Duo?"),
                hidden: true,
                value: (row) => (row.has_duo ? translate("Yes") : translate("No")),
            },
        ],
        [formatDate, translate],
    );

    const rowActions = useMemo<RowAction<UserDetailsExtended>[]>(
        () => [
            {
                icon: <Pencil />,
                id: () => "edit",
                label: translate("Edit this {{item}}", { item: translate("User") }),
                onClick: (row) => handleOpenEditUserDialog(row.username),
            },
            {
                destructive: true,
                icon: <Trash2 />,
                id: () => "delete",
                label: translate("Delete this {{item}}", { item: translate("User") }),
                onClick: (row) => handleOpenVerifyDeleteUserDialog(row.username),
            },
            {
                icon: <MoreVertical />,
                id: () => "more",
                label: translate("More actions"),
                onClick: (row) => handleOpenMoreMenu(row.username),
            },
        ],
        [handleOpenEditUserDialog, handleOpenMoreMenu, handleOpenVerifyDeleteUserDialog, translate],
    );

    return (
        <div className="flex h-[calc(100dvh-3.5rem)] flex-col overflow-hidden px-4 pt-4 pb-6 sm:h-[calc(100dvh-6.5rem)] sm:px-0 sm:pt-0">
            <h4 className="mb-4 shrink-0 text-2xl font-semibold">{translate("User Management")}</h4>

            {selectedUser ? (
                <EditUserDialog
                    key={selectedUser.username}
                    onClose={handleCloseEditUserDialog}
                    onSuccess={fetchUsers}
                    open={isEditUserDialogOpen}
                    user={selectedUser}
                />
            ) : null}
            <NewUserDialog onClose={handleCloseNewUserDialog} onSuccess={fetchUsers} open={isNewUserDialogOpen} />
            <VerifyDeleteUserDialog
                onCancel={handleCloseVerifyDeleteUserDialog}
                onSuccess={fetchUsers}
                open={isVerifyDeleteUserDialogOpen}
                username={userToDelete || ""}
            />
            <SetPasswordDialog
                onCancel={handleClosePasswordChangeDialog}
                onSuccess={fetchUsers}
                open={isPasswordChangeDialogOpen}
                username={userForPasswordChange || ""}
            />
            <SignOutUserDialog onClose={handleCloseSignOutDialog} open={isSignOutDialogOpen} username={userToSignOut} />
            <VerifyActionDialog
                cancelText={translate("Cancel")}
                confirmText={translate("Send Password Reset Email")}
                message={translate(
                    "You are about to send a password reset email to {{user}} {{username}}, would you like to continue?",
                    { user: translate("user"), username: userForPasswordReset },
                )}
                onCancel={handleClosePasswordResetDialog}
                onConfirm={handleSendPasswordResetEmail}
                open={isPasswordResetDialogOpen}
                pending={sendingResetEmail}
                title={translate("Reset Password")}
            />

            <DropdownMenu onOpenChange={() => handleCloseMoreMenu()} open={Boolean(moreMenuAnchor)}>
                <DropdownMenuContent align="end" anchor={moreMenuAnchor?.element} id="user-row-menu">
                    {isOwnRow ? null : (
                        <>
                            <DropdownMenuItem id="user-menu-reset-email" onClick={handleMenuResetEmail}>
                                <Mail />
                                {translate("Send Password Reset Email")}
                            </DropdownMenuItem>
                            <DropdownMenuItem id="user-menu-change-password" onClick={handleMenuChangePassword}>
                                <KeyRound />
                                {translate("Change Password")}
                            </DropdownMenuItem>
                            <DropdownMenuItem id="user-menu-sign-out" onClick={handleMenuSignOut}>
                                <LogOut />
                                {translate("Sign Out")}
                            </DropdownMenuItem>
                            <DropdownMenuSeparator />
                        </>
                    )}
                    <DropdownMenuItem id="user-menu-edit" onClick={handleMenuEdit}>
                        <Pencil />
                        {translate("Edit User")}
                    </DropdownMenuItem>
                    <DropdownMenuItem id="user-menu-delete" onClick={handleMenuDelete} variant="destructive">
                        <Trash2 />
                        {translate("Delete User")}
                    </DropdownMenuItem>
                </DropdownMenuContent>
            </DropdownMenu>

            <DataTable
                columns={columns}
                csvFileName="users.csv"
                emptyText={translate("No {{item}} found", { item: translate("user") })}
                getRowId={(row) => row.username}
                id="user-management-table"
                initialSort={{ direction: "asc", field: "username" }}
                loading={loading}
                onRowDoubleClick={(row) => handleOpenEditUserDialog(row.username)}
                rowActions={rowActions}
                rowClassPrefix="user-row-"
                rows={users ?? []}
                toolbarEnd={
                    <Button id="user-management-add" onClick={handleOpenNewUserDialog}>
                        <Plus />
                        {translate("Add a {{item}}", { item: translate("user") })}
                    </Button>
                }
            />
        </div>
    );
};

export default UserManagementView;
