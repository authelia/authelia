// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useEffect, useMemo } from "react";

import { revalidateLogic, useForm, useStore } from "@tanstack/react-form";
import { useTranslation } from "react-i18next";

import { Button } from "@components/UI/Button";
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@components/UI/Dialog";
import { Field, FieldError, FieldLabel } from "@components/UI/Field";
import { Input } from "@components/UI/Input";
import { useNotifications } from "@contexts/NotificationsContext";
import { useAdminAction } from "@hooks/AdminAction";
import { useUserManagementAttributeMetadataGET } from "@hooks/UserManagement";
import { compileNameRule } from "@models/UserManagement";
import { NewGroupRequest, postNewGroup } from "@services/GroupManagement";

interface Props {
    open: boolean;
    onClose: () => void;
    onSuccess: () => void;
}

const NewGroupDialog = ({ onClose, onSuccess, open }: Props) => {
    const { t: translate } = useTranslation("settings");
    const { createSuccessNotification } = useNotifications();
    const { pending, run } = useAdminAction();
    const { data: metadata } = useUserManagementAttributeMetadataGET(open);
    const isValid = useMemo(() => compileNameRule(metadata?.group_rule), [metadata]);

    const form = useForm({
        defaultValues: {
            name: "",
        } as NewGroupRequest,
        onSubmit: ({ value }) => onSubmit(value),
        validationLogic: revalidateLogic({ mode: "submit", modeAfterSubmission: "change" }),
    });
    const isDirty = useStore(form.store, (state) => !state.isDefaultValue);

    useEffect(() => {
        if (!open) form.reset();
    }, [open, form]);

    const onSubmit = (data: NewGroupRequest) =>
        run(async () => {
            await postNewGroup(data);
            createSuccessNotification(translate("Group created successfully."));
            onSuccess();
            onClose();
        }, translate("Error creating group"));

    const handleClose = () => {
        if (!pending) onClose();
    };

    return (
        <Dialog open={open} onOpenChange={() => handleClose()}>
            <DialogContent id="new-group-dialog" className="sm:max-w-md" showCloseButton={false}>
                <DialogHeader>
                    <DialogTitle>{translate("New {{item}}", { item: translate("Group") })}</DialogTitle>
                </DialogHeader>

                <form
                    noValidate
                    className="grid gap-4"
                    onSubmit={(event) => {
                        event.preventDefault();
                        event.stopPropagation();
                        void form.handleSubmit();
                    }}
                >
                    <form.Field
                        name="name"
                        validators={{
                            onDynamic: ({ value }) => {
                                if (!value) return translate("Group name is required");

                                return !isValid || isValid(value)
                                    ? undefined
                                    : translate(
                                          "Group names must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, and may contain spaces only between other characters.",
                                      );
                            },
                        }}
                    >
                        {(field) => {
                            const error = field.state.meta.errors.find(Boolean);

                            return (
                                <Field data-invalid={!!error}>
                                    <FieldLabel htmlFor="new-group-name">{translate("Group Name")}</FieldLabel>
                                    <Input
                                        id="new-group-name"
                                        name="name"
                                        type="text"
                                        required
                                        error={!!error}
                                        value={field.state.value}
                                        onChange={(event) => field.handleChange(event.target.value)}
                                        onBlur={field.handleBlur}
                                    />
                                    {error ? <FieldError>{error}</FieldError> : null}
                                </Field>
                            );
                        }}
                    </form.Field>

                    <DialogFooter>
                        <Button
                            id="new-group-cancel"
                            type="button"
                            variant="ghost"
                            disabled={pending}
                            onClick={handleClose}
                        >
                            {translate("Cancel")}
                        </Button>
                        <Button id="new-group-submit" type="submit" color="primary" disabled={!isDirty || pending}>
                            {translate("Save")}
                        </Button>
                    </DialogFooter>
                </form>
            </DialogContent>
        </Dialog>
    );
};

export default NewGroupDialog;
