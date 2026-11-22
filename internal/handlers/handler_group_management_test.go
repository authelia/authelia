// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/mocks"
)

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
				assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
				assert.Equal(t, `{"status":"OK"}`, string(mock.Ctx.Response.Body()))
				mock.AssertLogEntryAdvanced(t, 0, logrus.InfoLevel, "Group 'developers' created by administrator 'admin'", nil)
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
				assert.Empty(t, mock.Ctx.Response.Body())
				mock.AssertLogEntryAdvanced(t, 0, logrus.InfoLevel, "Group 'developers' deleted by administrator 'admin'", nil)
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
