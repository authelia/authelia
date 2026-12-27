// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"fmt"
	"regexp"
	"testing"

	"github.com/fasthttp/router"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
)

func TestGetGroupsGET(t *testing.T) {
	testCases := []struct {
		Name   string
		Setup  func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Assert func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name: "ShouldReturnGroups",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ListGroups().Return([]string{"admins", "my group"}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK","data":["admins","my group"]}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name: "ShouldReturnEmptyGroups",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ListGroups().Return(nil, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK","data":[]}`, string(mock.Ctx.Response.Body()))
			},
		},
		{
			Name: "ShouldReturnErrorWhenResponseCannotBeEncoded",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ListGroups().Return([]string{"admins", "bad\xff"}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageOperationFailed)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Error occurred writing the groups response", map[string]any{"error": regexp.MustCompile("invalid UTF-8")})
			},
		},
		{
			Name: "ShouldReturnErrorWhenProviderFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().ListGroups().Return(nil, errors.New("backend down"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageOperationFailed)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Error occurred retrieving groups", map[string]any{"error": "backend down"})
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			GetGroupsGET(mock.Ctx)

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestNewGroupPOST(t *testing.T) {
	testCases := []struct {
		Name   string
		Setup  func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Assert func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name: "ShouldCreateGroupAndLogTheAdministrator",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"name":"developers"}`)

				mock.UserProviderMock.EXPECT().AddGroup("developers").Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusCreated, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))
				mock.AssertLogEntryAdvanced(t, 0, logrus.InfoLevel, "Group was created by admin", map[string]any{"admin": "admin", "group": "developers", "remote_ip": "0.0.0.0"})
			},
		},
		{
			Name: "ShouldRejectInvalidGroupName",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.Request.SetBodyString(`{"name":"dev,ops"}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageGroupNameInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to create group 'dev,ops': the group name is invalid", nil)
			},
		},
		{
			Name: "ShouldRejectGroupNameWithLeadingOrTrailingSpace",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.Request.SetBodyString(`{"name":" developers "}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageGroupNameInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to create group ' developers ': the group name is invalid", nil)
			},
		},
		{
			Name: "ShouldRejectSingleDotGroupName",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.Request.SetBodyString(`{"name":"."}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageGroupNameInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to create group '.': the group name is invalid", nil)
			},
		},
		{
			Name: "ShouldRejectDoubleDotGroupName",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.Request.SetBodyString(`{"name":".."}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageGroupNameInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to create group '..': the group name is invalid", nil)
			},
		},
		{
			Name: "ShouldAcceptGroupNameWithInnerSpace",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"name":"my  group"}`)

				mock.UserProviderMock.EXPECT().AddGroup("my  group").Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusCreated, mock.Ctx.Response.StatusCode())
				mock.AssertLogEntryAdvanced(t, 0, logrus.InfoLevel, "Group was created by admin", map[string]any{"admin": "admin", "group": "my  group", "remote_ip": "0.0.0.0"})
			},
		},
		{
			Name: "ShouldReturnBadRequestForMalformedBody",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString("not json")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageInvalidRequest, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Unable to parse request body", map[string]any{
					"error": "unable to parse body: jsontext: invalid character 'o' in literal null (expecting 'u') after offset 1",
				})
			},
		},
		{
			Name: "ShouldRequireGroupName",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"name":""}`)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageGroupNameRequired, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Group name is required", nil)
			},
		},
		{
			Name: "ShouldReturnConflictWhenGroupExists",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"name":"developers"}`)

				mock.UserProviderMock.EXPECT().AddGroup("developers").Return(fmt.Errorf("%w: 'developers'", authentication.ErrGroupExists))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageGroupAlreadyExists, fasthttp.StatusConflict)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Error occurred creating group 'developers'", map[string]any{
					"error": "group already exists: 'developers'",
				})
			},
		},
		{
			Name: "ShouldReturnErrorWhenProviderFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Request.SetBodyString(`{"name":"developers"}`)

				mock.UserProviderMock.EXPECT().AddGroup("developers").Return(errors.New("backend down"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageGroupCreateFailed)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Error occurred creating group 'developers'", map[string]any{
					"error": "backend down",
				})
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			setTestGroupManagementSession(t, mock)

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			NewGroupPOST(mock.Ctx)

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestDeleteGroupDELETE(t *testing.T) {
	testCases := []struct {
		Name   string
		Setup  func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Assert func(t *testing.T, mock *mocks.MockAutheliaCtx)
	}{
		{
			Name: "ShouldDeleteGroupAndLogTheAdministrator",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().DeleteGroup("developers").Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))
				mock.AssertLogEntryAdvanced(t, 0, logrus.InfoLevel, "Group was deleted by admin", map[string]any{"admin": "admin", "group": "developers", "remote_ip": "0.0.0.0"})
			},
		},
		{
			Name: "ShouldRefuseAdminGroup",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration.AdminGroup = "developers"
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert403KO(t, middlewares.ErrorMessageGroupProtected)
			},
		},
		{
			Name: "ShouldRefuseAdminGroupWithDifferentCase",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration.AdminGroup = "developers"

				mock.Ctx.SetUserValue("group", "DEVELOPERS")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert403KO(t, middlewares.ErrorMessageGroupProtected)
			},
		},
		{
			Name: "ShouldRefuseAdminGroupWithTrailingSpace",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration.AdminGroup = "developers"

				mock.Ctx.SetUserValue("group", "developers%20")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert403KO(t, middlewares.ErrorMessageGroupProtected)
			},
		},
		{
			Name: "ShouldRefuseGroupReferencedByAccessControl",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.AccessControl.Rules = []schema.AccessControlRule{
					{Subjects: schema.AccessControlRuleSubjects{{"group:other"}}},
					{Subjects: schema.AccessControlRuleSubjects{{"user:john", "group:developers"}}},
				}
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageGroupInUse, fasthttp.StatusConflict)
			},
		},
		{
			Name: "ShouldRefuseGroupReferencedByAuthorizationPolicy",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityProviders.OIDC = &schema.IdentityProvidersOpenIDConnect{
					AuthorizationPolicies: map[string]schema.IdentityProvidersOpenIDConnectPolicy{
						"example": {Rules: []schema.IdentityProvidersOpenIDConnectPolicyRule{
							{Subjects: schema.AccessControlRuleSubjects{{"group:other"}}},
							{Subjects: schema.AccessControlRuleSubjects{{"group:developers"}}},
						}},
					},
				}
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageGroupInUse, fasthttp.StatusConflict)
			},
		},
		{
			Name: "ShouldRefuseGroupReferencedByAccessControlWithDifferentCase",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.AccessControl.Rules = []schema.AccessControlRule{
					{Subjects: schema.AccessControlRuleSubjects{{"group:developers"}}},
				}

				mock.Ctx.SetUserValue("group", "Developers")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageGroupInUse, fasthttp.StatusConflict)
			},
		},
		{
			Name: "ShouldRefuseGroupReferencedByAuthorizationPolicyWithTrailingSpace",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityProviders.OIDC = &schema.IdentityProvidersOpenIDConnect{
					AuthorizationPolicies: map[string]schema.IdentityProvidersOpenIDConnectPolicy{
						"example": {Rules: []schema.IdentityProvidersOpenIDConnectPolicyRule{
							{Subjects: schema.AccessControlRuleSubjects{{"group:developers"}}},
						}},
					},
				}

				mock.Ctx.SetUserValue("group", "developers%20")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageGroupInUse, fasthttp.StatusConflict)
			},
		},
		{
			Name: "ShouldDeleteGroupNotReferencedByAuthorizationPolicy",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityProviders.OIDC = &schema.IdentityProvidersOpenIDConnect{
					AuthorizationPolicies: map[string]schema.IdentityProvidersOpenIDConnectPolicy{
						"example": {Rules: []schema.IdentityProvidersOpenIDConnectPolicyRule{
							{Subjects: schema.AccessControlRuleSubjects{{"group:other"}}},
						}},
					},
				}

				mock.UserProviderMock.EXPECT().DeleteGroup("developers").Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
			},
		},
		{
			Name: "ShouldReturnNotFoundForUnknownGroup",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.UserProviderMock.EXPECT().DeleteGroup("developers").Return(authentication.ErrGroupNotFound)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert404KO(t, middlewares.ErrorMessageGroupNotFound)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Group 'developers' not found for deletion", map[string]any{
					"error": "group not found",
				})
			},
		},
		{
			Name: "ShouldReturnErrorWhenProviderFails",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.UserProviderMock.EXPECT().DeleteGroup("developers").Return(errors.New("backend down"))
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Assert500KO(t, middlewares.ErrorMessageOperationFailed)

				mock.AssertLogEntryAdvanced(t, 0, logrus.ErrorLevel, "Error occurred deleting group 'developers'", map[string]any{
					"error": "backend down",
				})
			},
		},
		{
			Name: "ShouldDeleteGroupWithSpaceInName",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				r := router.New()
				r.DELETE("/api/admin/groups/{group}", func(*fasthttp.RequestCtx) {})

				mock.Ctx.Request.Header.SetMethod(fasthttp.MethodDelete)
				mock.Ctx.Request.SetRequestURI("/api/admin/groups/my%20group")

				r.Handler(mock.Ctx.RequestCtx)

				mock.UserProviderMock.EXPECT().DeleteGroup("my group").Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				mock.AssertLogEntryAdvanced(t, 0, logrus.InfoLevel, "Group was deleted by admin", map[string]any{"admin": "admin", "group": "my group", "remote_ip": "0.0.0.0"})
			},
		},
		{
			Name: "ShouldRejectGroupWithInvalidPathEncoding",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.SetLogLevel(logrus.DebugLevel)

				mock.Ctx.SetUserValue("group", "my%zzgroup")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageGroupNameInvalid, fasthttp.StatusBadRequest)

				mock.AssertLogEntryAdvanced(t, 0, logrus.DebugLevel, "Unable to delete group: the group name in the path is not correctly encoded", map[string]any{
					"error": `invalid URL escape "%zz"`,
				})
			},
		},
		{
			Name: "ShouldRequireGroupInPath",
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.SetUserValue("group", "")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.AssertKO(t, middlewares.ErrorMessageGroupNameRequired, fasthttp.StatusBadRequest)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			setTestGroupManagementSession(t, mock)

			mock.Ctx.SetUserValue("group", "developers")

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			DeleteGroupDELETE(mock.Ctx)

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func setTestGroupManagementSession(t *testing.T, mock *mocks.MockAutheliaCtx) {
	t.Helper()

	userSession, err := mock.Ctx.GetSession()
	require.NoError(t, err)

	userSession.Username = "admin"
	userSession.AuthenticationMethodRefs.UsernameAndPassword = true

	require.NoError(t, mock.Ctx.SaveSession(&userSession))
}
