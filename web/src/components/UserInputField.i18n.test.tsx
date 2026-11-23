// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render } from "@testing-library/react";
import { useForm } from "react-hook-form";

import UserFormField from "@components/UserInputField";
import { AttributeMetadata } from "@services/UserManagement";

vi.mock("react-i18next", () => ({
    useTranslation: () => ({
        t: (key: string, opts?: Record<string, unknown>) => `⟦${key}${opts ? `|${JSON.stringify(opts)}` : ""}⟧`,
    }),
}));

const Harness = ({ meta, name, value }: { meta: AttributeMetadata; name: string; value?: string }) => {
    const {
        control,
        formState: { errors },
        handleSubmit,
        register,
        setValue,
    } = useForm<any>({ defaultValues: value === undefined ? {} : { [name]: value } });

    return (
        <form onSubmit={handleSubmit(() => {})}>
            <UserFormField
                control={control}
                errors={errors}
                field={{ description: "«Description»", label: "«Label»", meta, name, required: true }}
                idPrefix="t"
                onGeneratePassword={() => {}}
                options={["«option»"]}
                register={register}
                setValue={setValue}
            />
            <button type="submit">«submit»</button>
        </form>
    );
};

const untagged = (text: string): string => {
    const stripped = text.replaceAll(/⟦[^⟦⟧]*⟧/g, "").replaceAll(/«[^»]*»/g, "");

    return stripped === text ? text.trim() : untagged(stripped);
};

const testCases: { name: string; fieldName: string; meta: AttributeMetadata; value?: string }[] = [
    { fieldName: "nickname", meta: { type: "text" }, name: "text" },
    { fieldName: "nickname", meta: { multiple: true, type: "text" }, name: "multiple text" },
    { fieldName: "username", meta: { type: "text" }, name: "username" },
    { fieldName: "mail", meta: { type: "email" }, name: "email" },
    { fieldName: "mail", meta: { multiple: true, type: "email" }, name: "multiple email" },
    { fieldName: "mail", meta: { multiple: true, type: "email" }, name: "multiple email invalid", value: "nope" },
    { fieldName: "phone_number", meta: { type: "tel" }, name: "tel" },
    { fieldName: "website", meta: { type: "url" }, name: "url" },
    { fieldName: "website", meta: { type: "url" }, name: "url invalid", value: "not a url" },
    { fieldName: "birthdate", meta: { type: "date" }, name: "date" },
    { fieldName: "flag", meta: { type: "checkbox" }, name: "checkbox" },
    { fieldName: "age", meta: { type: "number" }, name: "number" },
    { fieldName: "ages", meta: { multiple: true, type: "number" }, name: "multiple number" },
    { fieldName: "groups", meta: { type: "groups" }, name: "groups" },
    { fieldName: "password", meta: { type: "password" }, name: "password" },
];

describe("tags every user visible string", () => {
    it.each(testCases)("$name", async (tc) => {
        const { container } = render(<Harness meta={tc.meta} name={tc.fieldName} value={tc.value} />);

        await act(async () => {
            fireEvent.submit(container.querySelector("form")!);
        });

        expect(untagged(container.textContent ?? "")).toBe("");

        for (const el of container.querySelectorAll("[aria-label],[placeholder]")) {
            expect(el.getAttribute("aria-label") ?? el.getAttribute("placeholder")).toMatch(/^(⟦.*⟧|«.*»)$/);
        }
    });
});
