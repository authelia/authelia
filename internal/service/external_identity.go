// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"

	"github.com/sirupsen/logrus"

	"github.com/authelia/authelia/v4/internal/identity"
)

// ProvisionExternalIdentityPreloader provisions the service which obtains the metadata and keys of the external identity
// providers when Authelia starts. No service is provisioned when no provider has them.
func ProvisionExternalIdentityPreloader(ctx Context) (service Provider, err error) {
	providers := ctx.GetProviders().ExternalIdentity

	if !providers.PreloadEnabled() {
		return nil, nil
	}

	return NewExternalIdentityPreloader(serviceNameExternalIdentity, providers, ctx, ctx.GetLogger()), nil
}

// NewExternalIdentityPreloader creates a new ExternalIdentityPreloader with the appropriate logger etc.
func NewExternalIdentityPreloader(name string, providers *identity.Providers, ctx context.Context, log *logrus.Entry) (service *ExternalIdentityPreloader) {
	cctx, cancel := context.WithCancel(ctx)

	return &ExternalIdentityPreloader{
		name:      name,
		providers: providers,
		ctx:       cctx,
		cancel:    cancel,
		log:       log.WithFields(map[string]any{logFieldService: serviceTypePreloader, serviceTypePreloader: name}),
	}
}

// ExternalIdentityPreloader is a Provider which obtains the metadata and keys of the external identity providers once. It
// never prevents Authelia from starting or stops it, as the availability of a third party must not determine that of
// Authelia.
type ExternalIdentityPreloader struct {
	name      string
	providers *identity.Providers
	ctx       context.Context
	cancel    context.CancelFunc
	log       *logrus.Entry
}

// ServiceType returns the service type for this service, which is always 'preloader'.
func (service *ExternalIdentityPreloader) ServiceType() string {
	return serviceTypePreloader
}

// ServiceName returns the individual name for this service.
func (service *ExternalIdentityPreloader) ServiceName() string {
	return service.name
}

// Run the ExternalIdentityPreloader. It returns once every provider has either succeeded or failed, which doesn't affect
// the other services.
func (service *ExternalIdentityPreloader) Run() (err error) {
	defer func() {
		if r := recover(); r != nil {
			service.log.WithError(recoverErr(r)).Error("Critical error caught (recovered)")
		}
	}()

	service.providers.Preload(service.ctx, func(provider identity.Provider, err error) {
		log := service.log.WithField(logFieldProvider, provider.ID())

		switch {
		case err == nil:
			log.Debug("Obtained the metadata and keys of the external identity provider")
		case service.ctx.Err() == nil:
			log.WithError(err).Warn("Could not obtain the metadata and keys of the external identity provider: users can't sign in with it until this is resolved, and it's attempted again each time a user tries to")
		}
	})

	return nil
}

// Shutdown the ExternalIdentityPreloader.
func (service *ExternalIdentityPreloader) Shutdown() {
	service.cancel()
}

// Log returns the *logrus.Entry of the ExternalIdentityPreloader.
func (service *ExternalIdentityPreloader) Log() *logrus.Entry {
	return service.log
}

var (
	_ Provider = (*ExternalIdentityPreloader)(nil)
)
