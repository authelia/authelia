// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/model"
)

// UserUpdatedAtFunc is a function which determines when the details of a user were last updated. It's only called when a
// claim which may depend on the value is hydrated.
type UserUpdatedAtFunc func() (updated time.Time, err error)

// NewUserUpdatedAtFunc returns a UserUpdatedAtFunc which determines the time using UserDetailsUpdatedAt.
func NewUserUpdatedAtFunc(ctx Context, detailer UserDetailer) UserUpdatedAtFunc {
	return func() (updated time.Time, err error) {
		if updated, err = UserDetailsUpdatedAt(ctx, detailer); err != nil {
			return time.Time{}, oauthelia2.ErrServerError.WithWrap(err).WithDebugf("Error occurred determining when the user details were last updated: %v.", err)
		}

		return updated, nil
	}
}

// NewStaticUserUpdatedAtFunc returns a UserUpdatedAtFunc which always returns the given time.
func NewStaticUserUpdatedAtFunc(updated time.Time) UserUpdatedAtFunc {
	return func() (time.Time, error) {
		return updated, nil
	}
}

// UserDetailsUpdatedAt returns the time the details of the user which are used to populate claims were last observed
// to change, which is the value of the 'updated_at' claim. The details are identified by their digest, and the first
// time a digest is observed for a user it is saved along with the current time.
func UserDetailsUpdatedAt(ctx Context, detailer UserDetailer) (updated time.Time, err error) {
	var (
		digest string
		stored *model.UserDetailsDigest
	)

	if digest, err = UserDetailsDigest(detailer); err != nil {
		return time.Time{}, err
	}

	username := detailer.GetUsername()

	if stored, err = ctx.GetProviderStorage().LoadUserDetailsDigest(ctx, username); err != nil {
		return time.Time{}, err
	}

	if stored != nil && stored.Digest == digest {
		return stored.UpdatedAt, nil
	}

	updated = ctx.GetClock().Now().UTC().Truncate(time.Second)

	if err = ctx.GetProviderStorage().SaveUserDetailsDigest(ctx, username, model.UserDetailsDigest{Digest: digest, UpdatedAt: updated}); err != nil {
		return time.Time{}, err
	}

	return updated, nil
}

// UserDetailsDigest returns the hex encoded SHA-256 digest of the details of the user which are used to populate
// claims. The order of the groups is not significant to the digest.
func UserDetailsDigest(detailer UserDetailer) (digest string, err error) {
	groups := slices.Clone(detailer.GetGroups())

	slices.Sort(groups)

	details := userDetailsDigestValues{
		Username:       detailer.GetUsername(),
		Groups:         groups,
		DisplayName:    detailer.GetDisplayName(),
		Emails:         detailer.GetEmails(),
		GivenName:      detailer.GetGivenName(),
		FamilyName:     detailer.GetFamilyName(),
		MiddleName:     detailer.GetMiddleName(),
		Nickname:       detailer.GetNickname(),
		Profile:        detailer.GetProfile(),
		Picture:        detailer.GetPicture(),
		Website:        detailer.GetWebsite(),
		Gender:         detailer.GetGender(),
		Birthdate:      detailer.GetBirthdate(),
		ZoneInfo:       detailer.GetZoneInfo(),
		Locale:         detailer.GetLocale(),
		PhoneNumber:    detailer.GetPhoneNumber(),
		PhoneExtension: detailer.GetPhoneExtension(),
		StreetAddress:  detailer.GetStreetAddress(),
		Locality:       detailer.GetLocality(),
		Region:         detailer.GetRegion(),
		PostalCode:     detailer.GetPostalCode(),
		Country:        detailer.GetCountry(),
		Extra:          detailer.GetExtra(),
	}

	var data []byte

	if data, err = json.Marshal(details); err != nil {
		return "", fmt.Errorf("error calculating the digest of the details of user '%s': %w", details.Username, err)
	}

	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:]), nil
}

type userDetailsDigestValues struct {
	Username       string         `json:"username"`
	Groups         []string       `json:"groups"`
	DisplayName    string         `json:"display_name"`
	Emails         []string       `json:"emails"`
	GivenName      string         `json:"given_name"`
	FamilyName     string         `json:"family_name"`
	MiddleName     string         `json:"middle_name"`
	Nickname       string         `json:"nickname"`
	Profile        string         `json:"profile"`
	Picture        string         `json:"picture"`
	Website        string         `json:"website"`
	Gender         string         `json:"gender"`
	Birthdate      string         `json:"birthdate"`
	ZoneInfo       string         `json:"zoneinfo"`
	Locale         string         `json:"locale"`
	PhoneNumber    string         `json:"phone_number"`
	PhoneExtension string         `json:"phone_extension"`
	StreetAddress  string         `json:"street_address"`
	Locality       string         `json:"locality"`
	Region         string         `json:"region"`
	PostalCode     string         `json:"postal_code"`
	Country        string         `json:"country"`
	Extra          map[string]any `json:"extra"`
}
