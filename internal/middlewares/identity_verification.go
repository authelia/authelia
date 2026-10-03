// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/authelia/authelia/v4/internal/events"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/templates"
)

// IdentityVerificationSigner signs an identity verification token with the secret and returns the encoded token.
type IdentityVerificationSigner func(token *jwt.Token, secret []byte) (signed string, err error)

func defaultIdentityVerificationSigner(token *jwt.Token, secret []byte) (signed string, err error) {
	return token.SignedString(secret)
}

// MintTokenAndSendPasswordResetEmail mints an identity verification token and emails it to the user. It does not write
// to the response, the caller is responsible for the response when an error is returned.
func MintTokenAndSendPasswordResetEmail(ctx *AutheliaCtx, args IdentityVerificationStartArgs, identity *session.Identity) (err error) {
	return MintTokenWithSignerAndSendEmail(ctx, args, identity, defaultIdentityVerificationSigner)
}

// MintTokenWithSignerAndSendEmail is MintTokenAndSendPasswordResetEmail with an explicit token signer.
func MintTokenWithSignerAndSendEmail(ctx *AutheliaCtx, args IdentityVerificationStartArgs, identity *session.Identity, signer IdentityVerificationSigner) (err error) {
	var issuerURL *url.URL

	if issuerURL, err = ctx.IssuerURL(); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred determining issuer for identity verification")

		return err
	}

	return mintTokenAndSendEmail(ctx, args, identity, issuerURL, signer)
}

func mintTokenAndSendEmail(ctx *AutheliaCtx, args IdentityVerificationStartArgs, identity *session.Identity, issuerURL *url.URL, signer IdentityVerificationSigner) (err error) {
	jti, err := uuid.NewRandom()
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred generating UUIDv4 jti for identity verification")

		return err
	}

	verification := model.NewIdentityVerification(jti, identity.Username, args.ActionClaim, ctx.RemoteIP(), ctx.Configuration.IdentityValidation.ResetPassword.JWTExpiration)

	// Create the claim with the action to sign it.
	claims := verification.ToIdentityVerificationClaim(issuerURL)

	var method *jwt.SigningMethodHMAC

	switch ctx.Configuration.IdentityValidation.ResetPassword.JWTAlgorithm {
	case "HS256":
		method = jwt.SigningMethodHS256
	case "HS384":
		method = jwt.SigningMethodHS384
	case "HS512":
		method = jwt.SigningMethodHS512
	default:
		method = jwt.SigningMethodHS256
	}

	token := jwt.NewWithClaims(method, claims)

	signedToken, err := signer(token, []byte(ctx.Configuration.IdentityValidation.ResetPassword.JWTSecret))
	if err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred signing the identity verification token")

		return err
	}

	if err = ctx.Providers.StorageProvider.SaveIdentityVerification(ctx, verification); err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred saving the identity verification")

		return err
	}

	linkURL := &url.URL{
		Scheme: issuerURL.Scheme,
		Host:   issuerURL.Host,
		Path:   issuerURL.Path,
	}

	query := linkURL.Query()

	query.Set(queryArgToken, signedToken)

	linkURL.RawQuery = query.Encode()
	linkURL = linkURL.JoinPath(args.TargetEndpoint) //nolint:gosec // The path is a constant.

	revocationLinkURL := &url.URL{
		Scheme: issuerURL.Scheme,
		Host:   issuerURL.Host,
		Path:   issuerURL.Path,
	}

	query = revocationLinkURL.Query()

	query.Set(queryArgToken, signedToken)

	revocationLinkURL.RawQuery = query.Encode()
	revocationLinkURL = revocationLinkURL.JoinPath(args.RevokeEndpoint) //nolint:gosec // The path is a constant.

	domain, _ := ctx.GetCookieDomain()

	data := templates.EmailIdentityVerificationJWTValues{
		Title:              args.MailTitle,
		LinkURL:            linkURL.String(),
		LinkText:           args.MailButtonContent,
		RevocationLinkURL:  revocationLinkURL.String(),
		RevocationLinkText: args.MailButtonRevokeContent,
		DisplayName:        identity.DisplayName,
		Domain:             domain,
		RemoteIP:           ctx.RemoteIP().String(),
	}

	ctx.GetLogger().Debugf("Sending an email to user %s (%s) to confirm identity for %s.",
		identity.Username, identity.Email, args.ActionClaim)

	err = ctx.Providers.Notifier.Send(ctx, identity.Address(), args.MailTitle, ctx.Providers.Templates.GetIdentityVerificationJWTEmailTemplate(), data)

	emails := identity.Emails

	if len(emails) == 0 {
		emails = []string{identity.Email}
	}

	subject := events.Subject{
		Username:    identity.Username,
		DisplayName: identity.DisplayName,
		Emails:      emails,
	}

	eventType := events.TypeUserIdentityVerificationStarted

	if args.Actor != nil && args.Actor.Role == events.ActorRoleAdministrator {
		eventType = events.TypeAdminUserIdentityVerificationStarted
	}

	ctx.EmitEvent(events.NewEvent(&events.DataIdentityVerification{
		Type:    eventType,
		Action:  args.ActionClaim,
		Subject: subject,
		Actor:   newEventIdentityVerificationActor(args.Actor, subject, ctx.RemoteIP().String()),
		Notification: ctx.NewNotification(err, args.MailTitle, []events.Recipient{
			{Email: identity.Email, Username: identity.Username, DisplayName: identity.DisplayName},
		}, &events.NotificationValues{
			Domain:            data.Domain,
			LinkURL:           data.LinkURL,
			LinkText:          data.LinkText,
			RevocationLinkURL: data.RevocationLinkURL,
		}),
	}))

	if err != nil {
		ctx.GetLogger().WithError(err).Error("Error occurred sending the identity verification email")

		return err
	}

	return nil
}

// IdentityVerificationStart the handler for initiating the identity validation process.
func IdentityVerificationStart(args IdentityVerificationStartArgs, delayer Delayer) RequestHandler {
	if args.IdentityRetrieverFunc == nil {
		panic(fmt.Errorf("identity verification requires an identity retriever"))
	}

	return func(ctx *AutheliaCtx) {
		var (
			issuerURL *url.URL
			err       error
		)

		if issuerURL, err = ctx.IssuerURL(); err != nil {
			ctx.GetLogger().WithError(err).Error("Error occurred determining issuer for identity verification")
			ctx.SetJSONError(messageOperationFailed)

			return
		}

		if err = ctx.RegenerateSession(); err != nil {
			ctx.GetLogger().WithError(err).Error("Error occurred regenerating user session")
			ctx.SetJSONError(messageOperationFailed)

			return
		}

		requestTime := time.Now()
		success := false

		if delayer != nil {
			defer delayer.Delay(ctx, requestTime, &success)
		}

		identity, err := args.IdentityRetrieverFunc(ctx)
		if err != nil {
			// In that case we reply ok to avoid user enumeration.
			ctx.GetLogger().Error(err)
			ctx.ReplyOK()

			return
		}

		if err = mintTokenAndSendEmail(ctx, args, identity, issuerURL, defaultIdentityVerificationSigner); err != nil {
			ctx.SetJSONError(messageOperationFailed)

			return
		}

		success = true

		ctx.ReplyOK()
	}
}

// IdentityVerificationFinish the middleware for finishing the identity validation process.
//
//nolint:gocyclo
func IdentityVerificationFinish(args IdentityVerificationFinishArgs, next func(ctx *AutheliaCtx, username, action string)) RequestHandler {
	return func(ctx *AutheliaCtx) {
		var finishBody IdentityVerificationFinishBody

		b := ctx.PostBody()

		err := json.Unmarshal(b, &finishBody)
		if err != nil {
			ctx.GetLogger().WithError(err).Error("Error occurred parsing the identity verification request")
			ctx.SetJSONError(messageOperationFailed)

			return
		}

		if finishBody.Token == "" {
			ctx.GetLogger().Error("No token was provided for identity verification")
			ctx.SetJSONError(messageOperationFailed)

			return
		}

		var issuerURL *url.URL

		if issuerURL, err = ctx.IssuerURL(); err != nil {
			ctx.GetLogger().WithError(err).Error("Error occurred determining the issuer")
			ctx.SetJSONError(messageOperationFailed)

			return
		}

		token, err := jwt.ParseWithClaims(finishBody.Token, &model.IdentityVerificationClaim{},
			func(token *jwt.Token) (any, error) {
				return []byte(ctx.Configuration.IdentityValidation.ResetPassword.JWTSecret), nil
			},
			jwt.WithIssuedAt(),
			jwt.WithStrictDecoding(),
			jwt.WithIssuer(issuerURL.String()),
			jwt.WithValidMethods([]string{ctx.Configuration.IdentityValidation.ResetPassword.JWTAlgorithm}),
			ctx.GetClock().GetJWTWithTimeFuncOption(),
		)

		switch {
		case err == nil:
			break
		case errors.Is(err, jwt.ErrTokenMalformed):
			ctx.GetLogger().WithError(err).Error("Error occurred validating the identity verification token as it appears to be malformed, this potentially can occur if you've not copied the full link")
			ctx.SetJSONError(messageOperationFailed)

			return
		case errors.Is(err, jwt.ErrTokenExpired):
			ctx.GetLogger().WithError(err).Error("Error occurred validating the identity verification token validity period as it appears to be expired")
			ctx.SetJSONError(messageIdentityVerificationTokenHasExpired)

			return
		case errors.Is(err, jwt.ErrTokenNotValidYet):
			ctx.GetLogger().WithError(err).Error("Error occurred validating the identity verification token validity period as it appears to only be valid in the future")
			ctx.SetJSONError(messageIdentityVerificationTokenNotValidYet)

			return
		case errors.Is(err, jwt.ErrTokenSignatureInvalid):
			ctx.GetLogger().WithError(err).Error("Error occurred validating the identity verification token signature")
			ctx.SetJSONError(messageIdentityVerificationTokenSig)

			return
		default:
			ctx.GetLogger().WithError(err).Error("Error occurred validating the identity verification token")
			ctx.SetJSONError(messageOperationFailed)

			return
		}

		claims, ok := token.Claims.(*model.IdentityVerificationClaim)
		if !ok {
			ctx.GetLogger().WithError(fmt.Errorf("failed to map the %T claims to a *model.IdentityVerificationClaim", claims)).Error("Error occurred validating the identity verification token claims")
			ctx.SetJSONError(messageOperationFailed)

			return
		}

		verification, err := claims.ToIdentityVerification()
		if err != nil {
			ctx.GetLogger().WithError(err).Error("Error occurred validating the identity verification token claims as they appear to be malformed")
			ctx.SetJSONError(messageOperationFailed)

			return
		}

		found, err := ctx.Providers.StorageProvider.FindIdentityVerification(ctx, verification.JTI.String())
		if err != nil {
			ctx.GetLogger().WithError(err).Error("Error occurred looking up identity verification during the validation phase")
			ctx.SetJSONError(messageOperationFailed)

			return
		}

		if !found {
			ctx.GetLogger().Error("Error occurred looking up identity verification during the validation phase, the token was not found in the database which could indicate it was never generated or was already used")
			ctx.SetJSONError(messageIdentityVerificationTokenAlreadyUsed)

			return
		}

		// Verify that the action claim in the token is the one expected for the given endpoint.
		switch {
		case args.IsActionValidFunc != nil:
			if !args.IsActionValidFunc(ctx, claims.Action) {
				ctx.GetLogger().Errorf("Error occurred handling the identity verification token, the token action '%s' is not allowed by the endpoint", claims.Action)
				ctx.SetJSONError(messageOperationFailed)

				return
			}
		case claims.Action != args.ActionClaim:
			ctx.GetLogger().Errorf("Error occurred handling the identity verification token, the token action '%s' does not match the endpoint action '%s' which is not allowed", claims.Action, args.ActionClaim)
			ctx.SetJSONError(messageOperationFailed)

			return
		}

		if args.IsTokenUserValidFunc != nil && !args.IsTokenUserValidFunc(ctx, claims.Username) {
			ctx.GetLogger().Errorf("Error occurred handling the identity verification token, the user is not allowed to use this token")
			ctx.SetJSONError(messageOperationFailed)

			return
		}

		if err = ctx.RegenerateSession(); err != nil {
			ctx.GetLogger().WithError(err).Error("Unable to regenerate session during identity verification")
			ctx.SetJSONError(messageOperationFailed)

			return
		}

		if err = ctx.Providers.StorageProvider.ConsumeIdentityVerification(ctx, claims.ID, model.NewNullIP(ctx.RemoteIP())); err != nil {
			ctx.GetLogger().WithError(err).Error("Error occurred consuming the identity verification during the validation phase")
			ctx.SetJSONError(messageOperationFailed)

			return
		}

		next(ctx, claims.Username, claims.Action)
	}
}

func newEventIdentityVerificationActor(actor *events.Actor, subject events.Subject, remoteIP string) events.Actor {
	if actor != nil {
		return *actor
	}

	return events.NewActorUser(subject, remoteIP)
}
