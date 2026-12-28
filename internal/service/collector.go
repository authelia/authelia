// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"sync"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/identity"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/session"
)

// ProvisionSessionCollector provisions the service which periodically collects expired sessions from the session
// repository. No service is provisioned when there is no repository, or when the repository expires records itself.
func ProvisionSessionCollector(ctx Context) (service Provider, err error) {
	repository := ctx.GetProviders().SessionRepository

	if repository == nil {
		return nil, nil
	}

	collector := NewCollector("session", repository, ctx)

	if collector == nil {
		return nil, nil
	}

	return collector, nil
}

// ProvisionOAuth2SessionIDCollector provisions the service which periodically collects OpenID Connect session id
// mappings whose session no longer exists. No service is provisioned when there is no session repository or storage
// provider.
func ProvisionOAuth2SessionIDCollector(ctx Context) (service Provider, err error) {
	providers := ctx.GetProviders()

	repository := providers.SessionRepository
	store := providers.StorageProvider

	if repository == nil || store == nil || ctx.GetConfiguration().IdentityProviders.OIDC == nil {
		return nil, nil
	}

	collector := NewCollector("oauth2_session_id", oidc.NewSessionIDCollector(ctx.GetConfiguration().IdentityProviders.OIDC, store, sessionIDLookup{repository: repository}, clock.New(), oidc.SessionIDCollectionConfirm), ctx)

	if collector == nil {
		return nil, nil
	}

	return collector, nil
}

// ProvisionExternalIdentitySessionCollector provisions the service which periodically removes the records of the sessions
// established with an external identity provider which no longer exist. It's provisioned regardless of which
// providers are configured, as the records of a provider which has since been removed also have to be removed.
func ProvisionExternalIdentitySessionCollector(ctx Context) (service Provider, err error) {
	providers := ctx.GetProviders()

	if providers.SessionRepository == nil || providers.StorageProvider == nil {
		return nil, nil
	}

	collector := NewCollector("external_identity_session", identity.NewSessionCollector(providers.StorageProvider, sessionIDLookup{repository: providers.SessionRepository}, clock.New(), identity.SessionCollectionConfirm), ctx)

	if collector == nil {
		return nil, nil
	}

	return collector, nil
}

// ProvisionOAuth2MissingUserCollector provisions the service which periodically ends what was issued to users who were
// disabled in or removed from the authentication backend. No service is provisioned when the user details are never
// refreshed from the authentication backend.
func ProvisionOAuth2MissingUserCollector(ctx Context) (service Provider, err error) {
	config, providers := ctx.GetConfiguration(), ctx.GetProviders()

	if config.IdentityProviders.OIDC == nil || config.AuthenticationBackend.RefreshInterval.Never() {
		return nil, nil
	}

	if providers.StorageProvider == nil || providers.UserProvider == nil || providers.Session == nil {
		return nil, nil
	}

	collector := NewCollector("oauth2_missing_user", oidc.NewMissingUserCollector(config.IdentityProviders.OIDC, providers.StorageProvider, providers.UserProvider, providers.Session, clock.New()), ctx)

	if collector == nil {
		return nil, nil
	}

	return collector, nil
}

// ProvisionOAuth2SessionLogoutTaskCollector provisions the service which periodically processes the follow up work of the
// OpenID Connect sessions which have ended. No service is provisioned when there is no storage provider.
func ProvisionOAuth2SessionLogoutTaskCollector(ctx Context) (service Provider, err error) {
	providers := ctx.GetProviders()

	store := providers.StorageProvider

	if store == nil || ctx.GetConfiguration().IdentityProviders.OIDC == nil {
		return nil, nil
	}

	var deliverer oidc.LogoutTokenDeliverer

	if providers.OpenIDConnect != nil {
		deliverer = oidc.NewBackChannelLogoutDeliverer(providers.OpenIDConnect, oidc.DetachedContextProviders{
			Clock:    providers.Clock,
			Random:   providers.Random,
			Config:   ctx.GetConfiguration(),
			Storage:  store,
			Users:    providers.UserProvider,
			Resolver: providers.UserAttributeResolver,
		})
	}

	collector := NewCollector("oauth2_session_logout_task", oidc.NewLogoutTaskCollector(store, clock.New(), deliverer), ctx)

	if collector == nil {
		return nil, nil
	}

	return collector, nil
}

type sessionIDLookup struct {
	repository session.Repository
}

// GetByPublicID implements the oidc.SessionIDLookup interface. A record without any data, such as a session whose move
// to a new id is still in progress, is found, as the session may not be treated as absent.
func (l sessionIDLookup) GetByPublicID(ctx context.Context, issuer, pid string) (found bool, err error) {
	record, err := l.repository.GetByPublicID(ctx, issuer, pid)
	if err != nil {
		return false, err
	}

	return record != nil, nil
}

// NewCollector creates a new Collector with the appropriate logger etc. A nil Collector is returned when the
// GarbageCollectorProvider reports a frequency of zero as it expires records itself.
func NewCollector(name string, collector GarbageCollectorProvider, ctx Context) (service *Collector) {
	frequency := collector.GarbageCollectionFrequency(ctx)

	if frequency <= 0 {
		return nil
	}

	return &Collector{
		name:      name,
		collector: collector,
		frequency: frequency,
		ctx:       ctx,
		log:       ctx.GetLogger().WithFields(map[string]any{logFieldService: serviceTypeCollector, serviceTypeCollector: name}),
		quit:      make(chan struct{}),
	}
}

// Collector is a Provider which periodically performs garbage collection on a GarbageCollectorProvider.
type Collector struct {
	name      string
	collector GarbageCollectorProvider
	frequency time.Duration
	ctx       Context

	log  *logrus.Entry
	once sync.Once
	quit chan struct{}
}

// ServiceType returns the service type for this service, which is always 'collector'.
func (service *Collector) ServiceType() string {
	return serviceTypeCollector
}

// ServiceName returns the individual name for this service.
func (service *Collector) ServiceName() string {
	return service.name
}

// Run the Collector.
func (service *Collector) Run() (err error) {
	defer func() {
		if r := recover(); r != nil {
			service.log.WithError(recoverErr(r)).Error("Critical error caught (recovered)")
		}
	}()

	ticker := time.NewTicker(service.frequency)

	defer ticker.Stop()

	service.log.WithField(logFieldFrequency, service.frequency.String()).Info("Collecting expired records on a frequency")

	for {
		select {
		case <-ticker.C:
			service.collect()
		case <-service.ctx.Done():
			return nil
		case <-service.quit:
			return nil
		}
	}
}

// Shutdown the Collector.
func (service *Collector) Shutdown() {
	service.once.Do(func() {
		close(service.quit)
	})
}

// Log returns the *logrus.Entry of the Collector.
func (service *Collector) Log() *logrus.Entry {
	return service.log
}

func (service *Collector) collect() {
	defer func() {
		if r := recover(); r != nil {
			service.log.WithError(recoverErr(r)).Error("Critical error caught (recovered) collecting expired records")
		}
	}()

	if service.ctx.Err() != nil {
		return
	}

	if err := service.collector.GarbageCollection(service.ctx); err != nil {
		if service.ctx.Err() == nil {
			service.log.WithError(err).Error("Error occurred collecting expired records")
		}

		return
	}

	service.log.Debug("Collection of expired records completed successfully")
}

var (
	_ Provider = (*Collector)(nil)
)
