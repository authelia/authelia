// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useTranslation } from "react-i18next";

import { Item, ItemActions, ItemContent, ItemDescription, ItemTitle } from "@components/UI/Item";
import { Label } from "@components/UI/Label";
import { Switch } from "@components/UI/Switch";
import { formatDuration } from "@utils/Duration";

export interface Props {
    checked: boolean;
    onChangePreConfiguration: (_value: boolean) => void;
    pre_configuration: boolean;
    pre_configuration_lifespan?: number;
}

function DecisionFormPreConfiguration({
    checked,
    onChangePreConfiguration,
    pre_configuration,
    pre_configuration_lifespan,
}: Props) {
    const { t: translate } = useTranslation(["consent"]);

    if (!pre_configuration) {
        return null;
    }

    return (
        <Item variant={"muted"} size={"sm"} className="w-full text-left">
            <ItemContent>
                <ItemTitle>
                    <Label htmlFor="pre-configure">{translate("Remember Consent")}</Label>
                </ItemTitle>
                <ItemDescription className="text-xs">
                    {pre_configuration_lifespan
                        ? translate("You will not be asked for this consent again for {{duration}}", {
                              duration: formatDuration(pre_configuration_lifespan),
                          })
                        : translate("This saves this consent as a pre-configured consent for future use")}
                </ItemDescription>
            </ItemContent>
            <ItemActions>
                <Switch
                    id="pre-configure"
                    checked={checked}
                    onCheckedChange={(value) => onChangePreConfiguration(value)}
                    aria-label={translate("Remember Consent")}
                />
            </ItemActions>
        </Item>
    );
}

export default DecisionFormPreConfiguration;
