// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useEffect, useState } from "react";

import { Path, useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";

import { Alert, AlertDescription } from "@components/UI/Alert";
import { Button } from "@components/UI/Button";
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@components/UI/Dialog";
import { Spinner } from "@components/UI/Spinner";
import UserFormField from "@components/UserInputField";
import { useNotifications } from "@contexts/NotificationsContext";
import { useAdminAction } from "@hooks/AdminAction";
import { useAllGroupsGET } from "@hooks/GroupManagement";
import { useUserManagementAttributeMetadataGET } from "@hooks/UserManagement";
import { CreateUserRequest, addressFields } from "@models/UserManagement";
import { getErrorCode, translateErrorCode } from "@services/ErrorCode";
import { postNewUser } from "@services/UserManagement";
import { generateRandomPassword } from "@utils/GeneratePassword";
import VerifyExitDialog from "@views/Settings/Common/VerifyExitDialog";

interface Props {
    open: boolean;
    onClose: () => void;
    onSuccess: () => void;
}

const basicFields = ["username", "mail", "password", "groups"];

const standardOptionalFields = [
    "display_name",
    "given_name",
    "middle_name",
    "family_name",
    "nickname",
    "phone_number",
    "phone_extension",
    "birthdate",
    "gender",
    "website",
    "profile",
    "picture",
    "zoneinfo",
    "locale",
    "street_address",
    "locality",
    "region",
    "postal_code",
    "country",
];

// Fields that are excluded from CreateUserRequest
const excludedFields = [
    "last_logged_in",
    "last_password_change",
    "user_created_at",
    "method",
    "has_totp",
    "has_webauthn",
    "has_duo",
];

const NewUserDialogSession = ({ onClose, onSuccess, open }: Props) => {
    const { t: translate } = useTranslation("settings");
    const { createSuccessNotification, createWarnNotification } = useNotifications();
    const { pending, run } = useAdminAction();
    const [metadata, refetch, loading, error] = useUserManagementAttributeMetadataGET();
    const [groups, groupsRefetch, groupsLoading, groupsError] = useAllGroupsGET();
    const [showAdditional, setShowAdditional] = useState(false);
    const [verifyExitDialogOpen, setVerifyExitDialogOpen] = useState(false);

    const groupsFieldType = metadata?.supported_attributes?.groups?.type;
    const shouldFetchGroups = groupsFieldType === "groups";

    useEffect(() => {
        if (open) refetch();
    }, [open, refetch]);

    useEffect(() => {
        if (open && shouldFetchGroups) groupsRefetch();
    }, [open, shouldFetchGroups, groupsRefetch]);

    const {
        control,
        formState: { errors, isDirty },
        handleSubmit,
        register,
        setValue,
    } = useForm<CreateUserRequest>({
        defaultValues: {
            password: "",
            username: "",
        },
    });

    const categorizeFields = () => {
        if (!metadata) return { basic: [], extra: [], optional: [], required: [] };

        const allSupportedFields = Object.keys(metadata.supported_attributes);

        const basic: string[] = [];
        const required: string[] = [];
        const optional: string[] = [];
        const extra: string[] = [];

        allSupportedFields.forEach((fieldName) => {
            if (excludedFields.includes(fieldName)) return;

            const isRequiredField = metadata.required_attributes.includes(fieldName);
            const isBasicField = basicFields.includes(fieldName);
            const isStandardOptionalField = standardOptionalFields.includes(fieldName);

            const isExtra = !isBasicField && !isStandardOptionalField;

            if (isBasicField) {
                basic.push(fieldName);
            } else if (isRequiredField && !isExtra) {
                required.push(fieldName);
            } else if (isExtra) {
                extra.push(fieldName);
            } else {
                optional.push(fieldName);
            }
        });

        basic.sort((a, b) => basicFields.indexOf(a) - basicFields.indexOf(b));
        required.sort((a, b) => standardOptionalFields.indexOf(a) - standardOptionalFields.indexOf(b));
        optional.sort((a, b) => standardOptionalFields.indexOf(a) - standardOptionalFields.indexOf(b));

        return { basic, extra, optional, required };
    };

    const buildFieldConfig = (fieldName: string) => {
        if (!metadata) return null;

        return {
            description: translate(`user_management.attributes.${fieldName}.description`, { defaultValue: "" }),
            label: translate(`user_management.attributes.${fieldName}.label`, { defaultValue: fieldName }),
            meta: metadata.supported_attributes[fieldName],
            name: (addressFields.includes(fieldName) ? `address.${fieldName}` : fieldName) as Path<CreateUserRequest>,
            required: metadata.required_attributes.includes(fieldName),
        };
    };

    const onSubmit = (data: CreateUserRequest) =>
        run(async () => {
            // Extra attribute names from the backend already carry the "extra." prefix (e.g.
            // "extra.test_flag"), so react-hook-form nests their values under `data.extra` on its
            // own - no manual lifting of top-level fields into an `extra` object is needed here.
            const { warning } = await postNewUser(data);

            if (warning) {
                createWarnNotification(translateErrorCode(translate, warning, translate("User created successfully.")));
            } else {
                createSuccessNotification(translate("User created successfully."));
            }

            onSuccess();
            onClose();
        }, translate("Error creating user"));

    const handleClose = () => {
        setVerifyExitDialogOpen(false);
        onClose();
    };

    const handleSafeClose = () => {
        if (pending) return;

        if (isDirty) {
            setVerifyExitDialogOpen(true);
        } else {
            handleClose();
        }
    };

    const handleConfirmExit = () => {
        handleClose();
    };

    const handleCancelExit = () => {
        setVerifyExitDialogOpen(false);
    };

    const generatePassword = () => {
        const newPassword = generateRandomPassword(16);
        setValue("password", newPassword, { shouldDirty: true });
    };

    const { basic = [], extra = [], optional = [], required = [] } = categorizeFields();

    const shownByDefaultFields = [...basic.map(buildFieldConfig), ...required.map(buildFieldConfig)].filter(Boolean);
    const additionalFields = [...optional.map(buildFieldConfig), ...extra.map(buildFieldConfig)].filter(Boolean);

    return (
        <>
            <Dialog
                open={open}
                onOpenChange={(next) => {
                    if (!next) handleSafeClose();
                }}
            >
                <DialogContent id="new-user-dialog" className="sm:max-w-lg" showCloseButton={false}>
                    <DialogHeader>
                        <DialogTitle>{translate("New {{item}}", { item: translate("User") })}</DialogTitle>
                    </DialogHeader>

                    {(loading || groupsLoading) && <Spinner size={20} />}

                    {error && (
                        <Alert variant="destructive">
                            <AlertDescription>
                                {translateErrorCode(
                                    translate,
                                    getErrorCode(error),
                                    translate("Error loading the user attributes"),
                                )}
                            </AlertDescription>
                        </Alert>
                    )}
                    {groupsError && (
                        <Alert variant="destructive">
                            <AlertDescription>
                                {translateErrorCode(
                                    translate,
                                    getErrorCode(groupsError),
                                    translate("Error loading groups"),
                                )}
                            </AlertDescription>
                        </Alert>
                    )}

                    {!loading && !groupsLoading && !error && !groupsError && metadata && (
                        <form noValidate className="grid gap-4" onSubmit={handleSubmit(onSubmit)}>
                            {shownByDefaultFields.map((field) => (
                                <UserFormField
                                    key={field!.name}
                                    idPrefix="new-user"
                                    field={field!}
                                    register={register}
                                    control={control}
                                    errors={errors}
                                    setValue={setValue}
                                    options={groups}
                                    usernameRule={metadata.username_rule}
                                    groupRule={metadata.group_rule}
                                    onGeneratePassword={field!.name === "password" ? generatePassword : undefined}
                                />
                            ))}

                            {additionalFields.length > 0 && (
                                <Button
                                    id="new-user-toggle-additional"
                                    type="button"
                                    variant="ghost"
                                    size="sm"
                                    className="w-fit"
                                    onClick={() => setShowAdditional(!showAdditional)}
                                >
                                    {showAdditional
                                        ? translate("Hide Additional Fields")
                                        : translate("Show Additional Fields")}
                                </Button>
                            )}

                            {showAdditional &&
                                additionalFields.map((field) => (
                                    <UserFormField
                                        key={field!.name}
                                        idPrefix="new-user"
                                        field={field!}
                                        register={register}
                                        control={control}
                                        errors={errors}
                                        setValue={setValue}
                                        usernameRule={metadata.username_rule}
                                        groupRule={metadata.group_rule}
                                        onGeneratePassword={field!.name === "password" ? generatePassword : undefined}
                                    />
                                ))}

                            <DialogFooter>
                                <Button
                                    id="new-user-cancel"
                                    type="button"
                                    variant="ghost"
                                    disabled={pending}
                                    onClick={handleSafeClose}
                                >
                                    {translate("Cancel")}
                                </Button>
                                <Button
                                    id="new-user-submit"
                                    type="submit"
                                    color="primary"
                                    disabled={!isDirty || pending}
                                >
                                    {translate("Save")}
                                </Button>
                            </DialogFooter>
                        </form>
                    )}
                </DialogContent>
            </Dialog>
            <VerifyExitDialog open={verifyExitDialogOpen} onConfirm={handleConfirmExit} onCancel={handleCancelExit} />
        </>
    );
};

const NewUserDialog = (props: Props) => {
    const [wasOpen, setWasOpen] = useState(props.open);
    const [session, setSession] = useState(0);

    if (props.open !== wasOpen) {
        setWasOpen(props.open);
        if (props.open) setSession(session + 1);
    }

    return <NewUserDialogSession key={session} {...props} />;
};

export default NewUserDialog;
