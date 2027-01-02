// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useTranslation } from "react-i18next";

import { useNotifications } from "@contexts/NotificationsContext";
import { ExternalIdentityLink } from "@models/ExternalIdentity";
import { translateErrorCode } from "@services/ErrorCode";
import { deleteExternalIdentityLink } from "@services/ExternalIdentity";
import DeleteDialog from "@views/Settings/TwoFactorAuthentication/DeleteDialog";

interface Props {
    open: boolean;
    link?: ExternalIdentityLink;
    handleClose: () => void;
}

const ExternalIdentityLinkDeleteDialog = function (props: Props) {
    const { t: translate } = useTranslation(["settings", "portal"]);
    const { createErrorNotification, createSuccessNotification, createWarnNotification } = useNotifications();

    const handleCancel = () => {
        props.handleClose();
    };

    const handleRemove = async () => {
        if (!props.link) {
            return;
        }

        const item = translate("{{name}} account", { name: props.link.provider_name });

        let warning: string | undefined;

        try {
            ({ warning } = await deleteExternalIdentityLink(props.link.id));
        } catch (err) {
            console.error(err);

            createErrorNotification(
                translate("There was a problem {{action}} the {{item}}", {
                    action: translate("deleting"),
                    item,
                }),
            );

            return;
        }

        createSuccessNotification(
            translate("Successfully {{action}} the {{item}}", {
                action: translate("deleted"),
                item,
            }),
        );

        if (warning) {
            createWarnNotification(
                translateErrorCode(translate, warning, translate("There was an issue signing out your other sessions")),
            );
        }

        props.handleClose();
    };

    return (
        <DeleteDialog
            open={props.open}
            onConfirm={() => handleRemove().catch(console.error)}
            onCancel={handleCancel}
            title={translate("Remove {{item}}", {
                item: props.link
                    ? translate("{{name}} account", { name: props.link.provider_name })
                    : translate("Linked Accounts"),
            })}
            text={translate(
                "Remove the link to your {{name}} account and sign out any other session which was started by signing in with it",
                { name: props.link?.provider_name },
            )}
        />
    );
};

export default ExternalIdentityLinkDeleteDialog;
