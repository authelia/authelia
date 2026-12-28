// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/oidc/conformance"
)

// conformanceDownstreamAddress is where the test receives the Back-Channel Logout requests of Authelia. The test runs on
// the gateway of the network of the suite, or in the container of the agent, which is attached to that network.
func conformanceDownstreamAddress() string {
	octet := 1

	if agentContainer() != "" {
		octet = agentAddressOctet
	}

	return net.JoinHostPort(SuiteAddress(octet), conformanceDownstreamPort)
}

func newConformanceDownstreamClient() schema.IdentityProvidersOpenIDConnectClient {
	return schema.IdentityProvidersOpenIDConnectClient{
		ID:                               conformanceDownstreamClientID,
		Name:                             "Conformance Downstream",
		Secret:                           conformance.MustHash(conformanceDownstreamClientSecret),
		RedirectURIs:                     []string{conformanceDownstreamRedirectURI},
		BackChannelLogoutURI:             "http://" + conformanceDownstreamAddress() + "/backchannel-logout",
		BackChannelLogoutSessionRequired: true,
		AuthorizationPolicy:              "one_factor",
		ConsentMode:                      "implicit",
		Scopes:                           []string{"openid"},
		ResponseTypes:                    []string{"code"},
		GrantTypes:                       []string{"authorization_code"},
		TokenEndpointAuthMethod:          "client_secret_post",
	}
}

// conformanceDownstream is a client of Authelia which signs in with the session an external provider established, and
// observes the Back-Channel Logout requests Authelia sends it. The plans use it at the same time, so it keeps what it
// received for each session.
type conformanceDownstream struct {
	server *http.Server

	mu       sync.Mutex
	received map[string]bool
}

// Start receiving the Back-Channel Logout requests of Authelia.
func (d *conformanceDownstream) Start() (err error) {
	listener, err := net.Listen("tcp", conformanceDownstreamAddress())
	if err != nil {
		return fmt.Errorf("error listening for the Back-Channel Logout requests of Authelia: %w", err)
	}

	d.server = &http.Server{ReadHeaderTimeout: conformanceDownstreamTimeout, Handler: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		sid, err := conformanceTokenSessionID(r.PostFormValue("logout_token"))
		if err != nil {
			rw.WriteHeader(http.StatusBadRequest)

			return
		}

		d.receive(sid)

		rw.WriteHeader(http.StatusOK)
	})}

	go func() {
		_ = d.server.Serve(listener)
	}()

	return nil
}

func (d *conformanceDownstream) receive(sid string) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.received == nil {
		d.received = map[string]bool{}
	}

	d.received[sid] = true
}

func (d *conformanceDownstream) hasReceived(sid string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.received[sid]
}

// Stop receiving the Back-Channel Logout requests of Authelia.
func (d *conformanceDownstream) Stop() {
	if d.server != nil {
		_ = d.server.Close()
	}
}

// SignedIn implements conformanceRelyingPartyObserver. It signs in to the client with the Authorization Code Flow, and
// returns the Session ID the client has.
func (d *conformanceDownstream) SignedIn(ctx context.Context, browser *ConformanceBrowser) (sid string, err error) {
	verifier := rand.Text() + rand.Text()
	digest := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(digest[:])

	uri := LoginBaseURL + "/api/oidc/authorization?" + url.Values{
		"client_id": {conformanceDownstreamClientID}, "redirect_uri": {conformanceDownstreamRedirectURI}, "response_type": {"code"}, "scope": {"openid"},
		"state": {rand.Text()}, "nonce": {rand.Text()}, "code_challenge": {challenge}, "code_challenge_method": {"S256"},
	}.Encode()

	if err = browser.session.doOpen(ctx, browser.page, uri); err != nil {
		return "", err
	}

	var code string

	for deadline := time.Now().Add(conformanceDownstreamTimeout); code == ""; time.Sleep(conformanceDriveInterval) {
		if u, e := url.Parse(browser.url()); e == nil && strings.HasPrefix(browser.url(), conformanceDownstreamRedirectURI) {
			code = u.Query().Get("code")
		}

		if code == "" && (ctx.Err() != nil || time.Now().After(deadline)) {
			return "", fmt.Errorf("the browser was not redirected to the client with a code, the last page was '%s'", browser.url())
		}
	}

	if sid, err = d.exchange(ctx, code, verifier); err != nil {
		return "", err
	}

	if sid == "" {
		return "", errors.New("the ID Token of the client has no 'sid' claim")
	}

	return sid, nil
}

// SignedOut implements conformanceRelyingPartyObserver.
func (d *conformanceDownstream) SignedOut(ctx context.Context, sid string, ended bool) (err error) {
	timeout := conformanceDownstreamQuiet

	if ended {
		timeout = conformanceDownstreamTimeout
	}

	for deadline := time.Now().Add(timeout); !d.hasReceived(sid); time.Sleep(conformanceDriveInterval) {
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case time.Now().Before(deadline):
			continue
		case ended:
			return errors.New("expected Authelia to log the user out of its client but it did not")
		default:
			return nil
		}
	}

	if !ended {
		return errors.New("expected Authelia to not log the user out of its client but it did")
	}

	return nil
}

func (d *conformanceDownstream) exchange(ctx context.Context, code, verifier string) (sid string, err error) {
	form := url.Values{"grant_type": {"authorization_code"}, "client_id": {conformanceDownstreamClientID}, "client_secret": {conformanceDownstreamClientSecret}, "code": {code}, "redirect_uri": {conformanceDownstreamRedirectURI}, "code_verifier": {verifier}}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, LoginBaseURL+"/api/oidc/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := &http.Client{Transport: NewHTTPTransport(), Timeout: conformanceDownstreamTimeout}

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}

	defer resp.Body.Close()

	body := struct {
		IDToken string `json:"id_token"`
		Error   string `json:"error"`
	}{}

	if err = json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", err
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the token endpoint responded with the status %d and the error '%s'", resp.StatusCode, body.Error)
	}

	return conformanceTokenSessionID(body.IDToken)
}

func conformanceTokenSessionID(token string) (sid string, err error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", errors.New("the token is not a compact JWS")
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", err
	}

	claims := struct {
		SessionID string `json:"sid"`
	}{}

	if err = json.Unmarshal(payload, &claims); err != nil {
		return "", err
	}

	return claims.SessionID, nil
}
