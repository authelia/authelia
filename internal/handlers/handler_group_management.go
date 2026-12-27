// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"slices"
	"strings"

	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/utils"
)

// GetGroupsGET gets the list of all group names.
func GetGroupsGET(ctx *middlewares.AutheliaCtx) {
	var (
		err    error
		groups []string
	)
	if groups, err = ctx.Providers.UserProvider.ListGroups(); err != nil {
		ctx.Logger.WithError(err).Error("Error occurred retrieving groups")
		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	if err = ctx.SetJSONBody(groups); err != nil {
		ctx.Logger.WithError(err).Error("Error occurred writing the groups response")
		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageOperationFailed)
	}
}

// NewGroupPOST creates a new group.
func NewGroupPOST(ctx *middlewares.AutheliaCtx) {
	var (
		err         error
		userSession session.UserSession
	)

	userSession, _ = ctx.GetSession()

	var requestBody struct {
		GroupName string `json:"name"`
	}

	if err = ctx.ParseBody(&requestBody); err != nil {
		ctx.Logger.WithError(err).Error("Unable to parse request body")

		ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageInvalidRequest)

		return
	}

	if requestBody.GroupName == "" {
		ctx.Logger.Error("Group name is required")

		ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageGroupNameRequired)

		return
	}

	if !utils.ValidateNewGroup(requestBody.GroupName) {
		ctx.Logger.Debugf("Unable to create group '%s': the group name is invalid", requestBody.GroupName)

		ctx.Response.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageGroupNameInvalid)

		return
	}

	if err = ctx.Providers.UserProvider.AddGroup(requestBody.GroupName); err != nil {
		ctx.Logger.WithError(err).Errorf("Error occurred creating group '%s'", requestBody.GroupName)

		if errors.Is(err, authentication.ErrGroupExists) {
			ctx.SetStatusCode(fasthttp.StatusConflict)
			ctx.SetJSONError(messageGroupAlreadyExists)

			return
		}

		ctx.Response.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageUnableToCreateGroup)

		return
	}

	ctx.Logger.WithFields(newAdminAuditFields(ctx, userSession.Username, "group", requestBody.GroupName)).Info("Group was created by admin")
	ctx.Response.SetStatusCode(fasthttp.StatusCreated)
	ctx.ReplyOK()
}

// DeleteGroupDELETE deletes a group.
func DeleteGroupDELETE(ctx *middlewares.AutheliaCtx) {
	var (
		err         error
		groupName   string
		userSession session.UserSession
	)

	if groupName, err = middlewares.PathParam(ctx, "group"); err != nil {
		ctx.Logger.WithError(err).Debug("Unable to delete group: the group name in the path is not correctly encoded")
		ctx.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageGroupNameInvalid)

		return
	}

	if groupName == "" {
		ctx.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetJSONError(messageGroupNameRequired)

		return
	}

	userSession, _ = ctx.GetSession()

	if isGroupNameEqual(groupName, ctx.Configuration.Administration.AdminGroup) {
		ctx.Logger.Debugf("Unable to delete group '%s': it is the administrator group", groupName)
		ctx.SetStatusCode(fasthttp.StatusForbidden)
		ctx.SetJSONError(messageGroupProtected)

		return
	}

	if isGroupReferenced(&ctx.Configuration, groupName) {
		ctx.Logger.Debugf("Unable to delete group '%s': it is referenced by the configuration", groupName)
		ctx.SetStatusCode(fasthttp.StatusConflict)
		ctx.SetJSONError(messageGroupInUse)

		return
	}

	if err = ctx.Providers.UserProvider.DeleteGroup(groupName); err != nil {
		if errors.Is(err, authentication.ErrGroupNotFound) {
			ctx.Logger.WithError(err).Debugf("Group '%s' not found for deletion", groupName)
			ctx.SetStatusCode(fasthttp.StatusNotFound)
			ctx.SetJSONError(messageGroupNotFound)

			return
		}

		ctx.Logger.WithError(err).Errorf("Error occurred deleting group '%s'", groupName)
		ctx.Response.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetJSONError(messageOperationFailed)

		return
	}

	ctx.Logger.WithFields(newAdminAuditFields(ctx, userSession.Username, "group", groupName)).Info("Group was deleted by admin")
	ctx.Response.SetStatusCode(fasthttp.StatusOK)
	ctx.ReplyOK()
}

func isGroupReferenced(config *schema.Configuration, groupName string) bool {
	subject := "group:" + strings.TrimSpace(groupName)

	for _, rule := range config.AccessControl.Rules {
		if subjectsReference(rule.Subjects, subject) {
			return true
		}
	}

	if config.IdentityProviders.OIDC == nil {
		return false
	}

	for _, policy := range config.IdentityProviders.OIDC.AuthorizationPolicies {
		for _, rule := range policy.Rules {
			if subjectsReference(rule.Subjects, subject) {
				return true
			}
		}
	}

	return false
}

func subjectsReference(subjects schema.AccessControlRuleSubjects, subject string) bool {
	for _, group := range subjects {
		if slices.ContainsFunc(group, func(value string) bool { return isGroupNameEqual(value, subject) }) {
			return true
		}
	}

	return false
}

func isGroupNameEqual(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}
