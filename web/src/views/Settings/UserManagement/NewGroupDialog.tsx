// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useEffect, useMemo } from "react";

import { useForm } from "react-hook-form";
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
    const [metadata, refetch] = useUserManagementAttributeMetadataGET();
    const isValid = useMemo(() => compileNameRule(metadata?.group_rule), [metadata]);

    const {
        formState: { errors, isDirty },
        handleSubmit,
        register,
        reset,
    } = useForm<NewGroupRequest>({
        defaultValues: {
            name: "",
        },
    });

    useEffect(() => {
        if (open) refetch();
    }, [open, refetch]);

    useEffect(() => {
        if (!open) reset();
    }, [open, reset]);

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
        <Dialog
            open={open}
            onOpenChange={(next) => {
                if (!next) handleClose();
            }}
        >
            <DialogContent id="new-group-dialog" className="sm:max-w-md" showCloseButton={false}>
                <DialogHeader>
                    <DialogTitle>{translate("New {{item}}", { item: translate("Group") })}</DialogTitle>
                </DialogHeader>

                <form noValidate className="grid gap-4" onSubmit={handleSubmit(onSubmit)}>
                    <Field data-invalid={!!errors.name}>
                        <FieldLabel htmlFor="new-group-name">{translate("Group Name")}</FieldLabel>
                        <Input
                            id="new-group-name"
                            type="text"
                            required
                            error={!!errors.name}
                            {...register("name", {
                                required: translate("Group name is required"),
                                validate: (value: string) =>
                                    !isValid ||
                                    isValid(value) ||
                                    translate(
                                        "Group names must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, and may contain spaces only between other characters.",
                                    ),
                            })}
                        />
                        {errors.name ? <FieldError>{errors.name.message}</FieldError> : null}
                    </Field>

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
