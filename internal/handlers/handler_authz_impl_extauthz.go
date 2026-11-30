// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/utils"
)

func handleAuthzGetObjectExtAuthz(ctx AuthzContext, parser *utils.URIParser) (object authorization.Object, err error) {
	var requestedObject *authorization.Object

	host := ctx.Host()

	if requestedObject, err = authorization.NewObjectMethodSchemeHostPath(parser, []byte(ctx.Method()), []byte(ctx.XForwardedProto()), []byte(host), []byte(ctx.AuthzPath())); err != nil {
		return object, err
	}

	return *requestedObject, nil
}
