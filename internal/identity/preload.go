// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"context"
	"sync"
)

type preloadProvider interface {
	Provider

	preload(ctx context.Context) (err error)
}

// PreloadEnabled returns true when any provider has metadata or keys which can be obtained before it's used.
func (p *Providers) PreloadEnabled() bool {
	return len(p.preloadProviders()) != 0
}

// Preload obtains the metadata and keys of every provider which has them, and returns once each of them has either
// succeeded or failed. The report is called with the result of each provider, one at a time. A failure isn't final, as what
// couldn't be obtained is obtained when the provider is used.
func (p *Providers) Preload(ctx context.Context, report func(provider Provider, err error)) {
	var (
		wg sync.WaitGroup
		mu sync.Mutex
	)

	for _, provider := range p.preloadProviders() {
		wg.Go(func() {
			err := provider.preload(ctx)

			mu.Lock()
			defer mu.Unlock()

			report(provider, err)
		})
	}

	wg.Wait()
}

func (p *Providers) preloadProviders() (providers []preloadProvider) {
	for _, provider := range p.All() {
		if mapped, wrapped := provider.(*claimsMappedProvider); wrapped {
			provider = mapped.Provider
		}

		if result, ok := provider.(preloadProvider); ok {
			providers = append(providers, result)
		}
	}

	return providers
}

func (p *OpenIDConnectProvider) preload(ctx context.Context) (err error) {
	return p.rp.preload(ctx)
}

var (
	_ preloadProvider = (*OpenIDConnectProvider)(nil)
)
