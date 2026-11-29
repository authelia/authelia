// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package notification

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	th "html/template"
	"io"
	"math/big"
	"net"
	"net/mail"
	"strconv"
	"strings"
	"sync"
	"testing"
	tt "text/template"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/templates"
)

func TestNewSMTPNotifier(t *testing.T) {
	testCases := []struct {
		name     string
		config   *schema.NotifierSMTP
		certPool *x509.CertPool
		validate func(t *testing.T, notifier *SMTPNotifier)
	}{
		{
			"ShouldHandleNormalConfig",
			&schema.NotifierSMTP{
				Address: schema.NewSMTPAddress("submission", "example.com", 587),
			},
			nil,
			nil,
		},
		{
			"ShouldHandleNormalConfigDisableStartTlS",
			&schema.NotifierSMTP{
				Address:         schema.NewSMTPAddress("submission", "example.com", 587),
				DisableStartTLS: true,
			},
			nil,
			nil,
		},
		{
			name: "ShouldHandleNormalConfigDisableRequireTlS",
			config: &schema.NotifierSMTP{
				Address:           schema.NewSMTPAddress("submission", "example.com", 587),
				DisableRequireTLS: true,
				Sender:            mail.Address{Name: "Example Name", Address: "example@example.com"},
			},
		},
		{
			"ShouldRequireExplicitTLS",
			&schema.NotifierSMTP{
				Address: schema.NewSMTPAddress("submissions", "example.com", 465),
				TLS: &schema.TLS{
					MinimumVersion: schema.TLSVersion{Value: tls.VersionTLS12},
					MaximumVersion: schema.TLSVersion{Value: tls.VersionTLS13},
					SkipVerify:     false,
					ServerName:     "example.com",
				},
			},
			nil,
			func(t *testing.T, notifier *SMTPNotifier) {
				require.NotNil(t, notifier.tls)
				assert.Equal(t, uint16(tls.VersionTLS12), notifier.tls.MinVersion)
				assert.Equal(t, uint16(tls.VersionTLS13), notifier.tls.MaxVersion)
				assert.False(t, notifier.tls.InsecureSkipVerify)
				assert.Equal(t, "example.com", notifier.tls.ServerName)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			notifier := NewSMTPNotifier(tc.config, tc.certPool)
			require.NotNil(t, notifier)

			if tc.validate != nil {
				tc.validate(t, notifier)
			}
		})
	}
}

func TestSMTPNotifierClientUsesSOCKS5ProxyFromEnvironment(t *testing.T) {
	proxyServer := getTestSOCKS5Proxy(t)

	t.Setenv("ALL_PROXY", "socks5://"+proxyServer.listener.Addr().String())
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")

	certificate, pool := newTestSMTPCertificate(t)

	testCases := []struct {
		name     string
		scheme   string
		mode     testSMTPServerMode
		disable  bool
		expected bool
		err      string
	}{
		{
			name:     "ShouldDialWithoutTLS",
			scheme:   "smtp",
			mode:     testSMTPServerModePlain,
			disable:  true,
			expected: false,
		},
		{
			name:     "ShouldDialWithStartTLS",
			scheme:   "smtp",
			mode:     testSMTPServerModeStartTLS,
			expected: true,
		},
		{
			name:     "ShouldDialWithImplicitTLS",
			scheme:   "submissions",
			mode:     testSMTPServerModeImplicitTLS,
			expected: true,
		},
		{
			name:   "ShouldFailWhenStartTLSIsRequiredButUnsupported",
			scheme: "smtp",
			mode:   testSMTPServerModePlain,
			err:    "STARTTLS mode set to: \"TLSMandatory\", but target host does not support STARTTLS",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestSMTPServer(t, tc.mode, certificate)

			config := &schema.NotifierSMTP{
				Address:         schema.NewSMTPAddress(tc.scheme, "127.0.0.1", server.port()),
				Timeout:         time.Second * 5,
				Identifier:      "localhost",
				Sender:          mail.Address{Name: "Example Name", Address: "example@example.com"},
				DisableStartTLS: tc.disable,
				TLS: &schema.TLS{
					ServerName:     "localhost",
					MinimumVersion: schema.TLSVersion{Value: tls.VersionTLS12},
				},
			}

			notifier := NewSMTPNotifier(config, pool)

			client, err := notifier.factory.GetClient()
			require.NoError(t, err)

			err = client.DialWithContext(context.Background())

			if tc.err != "" {
				assert.EqualError(t, err, tc.err)
			} else {
				require.NoError(t, err)
				require.NoError(t, client.Close())

				assert.Equal(t, tc.expected, server.negotiatedTLS())
			}

			remotes := server.remotes()

			require.NotEmpty(t, remotes)

			for _, remote := range remotes {
				assert.True(t, proxyServer.forwarded(server.listener.Addr().String(), remote))
			}
		})
	}
}

func TestStandardSMTPClientFactory_GetClient(t *testing.T) {
	testCases := []struct {
		name     string
		address  *schema.AddressSMTP
		expected string
	}{
		{
			"ShouldHandleHostname",
			schema.NewSMTPAddress("submission", "example.com", 587),
			"example.com:587",
		},
		{
			"ShouldHandleIPv4",
			schema.NewSMTPAddress("smtp", "127.0.0.1", 1025),
			"127.0.0.1:1025",
		},
		{
			"ShouldHandleIPv6",
			schema.NewSMTPAddress("smtp", "[::1]", 1025),
			"[::1]:1025",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := &schema.NotifierSMTP{
				Address:    tc.address,
				Identifier: "localhost",
				Username:   "admin",
				Password:   "password",
				Timeout:    time.Second * 5,
				TLS:        &schema.TLS{},
			}

			notifier := NewSMTPNotifier(config, nil)
			require.NotNil(t, notifier)

			client, err := notifier.factory.GetClient()
			require.NoError(t, err)
			require.NotNil(t, client)

			assert.Equal(t, tc.expected, client.ServerAddr())

			host := strings.TrimSuffix(client.ServerAddr(), fmt.Sprintf(":%d", tc.address.Port()))

			auth, ok := NewOpportunisticSMTPAuth(config).(*OpportunisticSMTPAuth)
			require.True(t, ok)

			assert.Equal(t, host, auth.host)
		})
	}
}

func SetupMockTest(t *testing.T) (ctrl *gomock.Controller, factory *MockSMTPClientFactory, client *MockSMTPClient, et *templates.EmailTemplate) {
	t.Helper()

	var err error

	et = &templates.EmailTemplate{}

	et.HTML, err = th.New("example").Parse("Example")
	require.NoError(t, err)

	et.Text, err = tt.New("example").Parse("Hello World")
	require.NoError(t, err)

	ctrl = gomock.NewController(t)

	factory = NewMockSMTPClientFactory(ctrl)

	client = NewMockSMTPClient(ctrl)

	return
}

func SetupNotifier(factory SMTPClientFactory, log *logrus.Logger) (notifier *SMTPNotifier) {
	return &SMTPNotifier{
		config: &schema.NotifierSMTP{
			Address: schema.NewSMTPAddress("submission", "example.com", 587),
		},
		random:  random.NewMathematical(),
		factory: factory,
		log:     log.WithField("notifier", "smtp"),
	}
}

func TestSMTPNotifier_StartupCheck_AllGreen(t *testing.T) {
	ctrl, factory, client, _ := SetupMockTest(t)

	defer ctrl.Finish()

	logger, hook := test.NewNullLogger()
	logger.Level = logrus.TraceLevel

	notifier := SetupNotifier(factory, logger)

	gomock.InOrder(
		factory.EXPECT().GetClient().Return(client, nil),
		client.EXPECT().DialWithContext(context.Background()).Return(nil),
		client.EXPECT().Close().Return(nil),
	)

	assert.NoError(t, notifier.StartupCheck())

	entry := hook.LastEntry()

	require.NotNil(t, entry)
	assert.Equal(t, logrus.TraceLevel, entry.Level)
	assert.Equal(t, "Closing Startup Check Connection", entry.Message)
}

func TestSMTPNotifier_StartupCheck_ErrorClose(t *testing.T) {
	ctrl, factory, client, _ := SetupMockTest(t)

	defer ctrl.Finish()

	logger, _ := test.NewNullLogger()
	logger.Level = logrus.TraceLevel

	notifier := SetupNotifier(factory, logger)

	gomock.InOrder(
		factory.EXPECT().GetClient().Return(client, nil),
		client.EXPECT().DialWithContext(context.Background()).Return(nil),
		client.EXPECT().Close().Return(fmt.Errorf("bad connection")),
	)

	assert.EqualError(t, notifier.StartupCheck(), "failed to close connection: bad connection")
}

func TestSMTPNotifier_StartupCheck_ErrorDial(t *testing.T) {
	ctrl, factory, client, _ := SetupMockTest(t)

	defer ctrl.Finish()

	logger, _ := test.NewNullLogger()
	logger.Level = logrus.TraceLevel

	notifier := SetupNotifier(factory, logger)

	gomock.InOrder(
		factory.EXPECT().GetClient().Return(client, nil),
		client.EXPECT().DialWithContext(context.Background()).Return(fmt.Errorf("failed to dial the dude")),
	)

	assert.EqualError(t, notifier.StartupCheck(), "failed to dial connection: failed to dial the dude")
}

func TestSMTPNotifier_StartupCheck_ErrorGetClientFromFactory(t *testing.T) {
	ctrl, factory, _, _ := SetupMockTest(t)
	defer ctrl.Finish()

	logger, _ := test.NewNullLogger()
	logger.Level = logrus.TraceLevel

	notifier := SetupNotifier(factory, logger)

	gomock.InOrder(
		factory.EXPECT().GetClient().Return(nil, fmt.Errorf("no client found")),
	)

	assert.EqualError(t, notifier.StartupCheck(), "notifier: smtp: failed to establish client: no client found")
}

func TestSMTPNotifier_ErrorSender(t *testing.T) {
	ctrl, factory, _, et := SetupMockTest(t)
	defer ctrl.Finish()

	logger, _ := test.NewNullLogger()
	logger.Level = logrus.TraceLevel

	notifier := SetupNotifier(factory, logger)

	assert.EqualError(t, notifier.Send(context.Background(), mail.Address{Name: "Example One", Address: "admin@example.cm"}, "example subject", et, nil), "notifier: smtp: failed to create envelope: failed to set from address: failed to parse mail address \"<@>\": mail: invalid string")
}

func TestSMTPNotifier_Send_Success(t *testing.T) {
	ctrl, factory, client, et := SetupMockTest(t)
	defer ctrl.Finish()

	logger, _ := test.NewNullLogger()
	logger.Level = logrus.TraceLevel

	notifier := SetupNotifier(factory, logger)

	notifier.config.Sender = mail.Address{
		Name:    "Admin",
		Address: "admin@example.com",
	}

	gomock.InOrder(
		factory.EXPECT().GetClient().Return(client, nil),
		client.EXPECT().DialWithContext(context.Background()).Return(nil),
		client.EXPECT().Send(gomock.Any()).Return(nil),
		client.EXPECT().Close().Return(nil),
	)

	assert.NoError(t, notifier.Send(context.Background(), mail.Address{Name: "Example One", Address: "admin@example.cm"}, "example subject", et, nil))
}

func TestSMTPNotifier_Send_SuccessDisableHTML(t *testing.T) {
	ctrl, factory, client, et := SetupMockTest(t)
	defer ctrl.Finish()

	logger, _ := test.NewNullLogger()
	logger.Level = logrus.TraceLevel

	notifier := SetupNotifier(factory, logger)

	notifier.config.Sender = mail.Address{
		Name:    "Admin",
		Address: "admin@example.com",
	}

	notifier.config.DisableHTMLEmails = true

	gomock.InOrder(
		factory.EXPECT().GetClient().Return(client, nil),
		client.EXPECT().DialWithContext(context.Background()).Return(nil),
		client.EXPECT().Send(gomock.Any()).Return(nil),
		client.EXPECT().Close().Return(nil),
	)

	assert.NoError(t, notifier.Send(context.Background(), mail.Address{Name: "Example One", Address: "admin@example.cm"}, "example subject", et, nil))
}

func TestSMTPNotifier_Send_ErrorRecipient(t *testing.T) {
	ctrl, factory, _, et := SetupMockTest(t)
	defer ctrl.Finish()

	logger, _ := test.NewNullLogger()
	logger.Level = logrus.TraceLevel

	notifier := SetupNotifier(factory, logger)

	notifier.config.Sender = mail.Address{
		Name:    "Admin",
		Address: "admin@example.com",
	}

	assert.EqualError(t, notifier.Send(context.Background(), mail.Address{}, "example subject", et, nil), "notifier: smtp: failed to create envelope: failed to set to address: failed to parse mail address \"<@>\": mail: invalid string")
}

func TestSMTPNotifier_Send_ErrorClose(t *testing.T) {
	ctrl, factory, client, et := SetupMockTest(t)
	defer ctrl.Finish()

	logger, _ := test.NewNullLogger()
	logger.Level = logrus.TraceLevel

	notifier := SetupNotifier(factory, logger)

	notifier.config.Sender = mail.Address{
		Name:    "Admin",
		Address: "admin@example.com",
	}

	gomock.InOrder(
		factory.EXPECT().GetClient().Return(client, nil),
		client.EXPECT().DialWithContext(context.Background()).Return(nil),
		client.EXPECT().Send(gomock.Any()).Return(nil),
		client.EXPECT().Close().Return(fmt.Errorf("bad connection")),
	)

	assert.EqualError(t, notifier.Send(context.Background(), mail.Address{Name: "Example One", Address: "admin@example.cm"}, "example subject", et, nil), "notifier: smtp: failed to close connection: bad connection")
}

func TestSMTPNotifier_Send_ErrorSend(t *testing.T) {
	ctrl, factory, client, et := SetupMockTest(t)
	defer ctrl.Finish()

	logger, _ := test.NewNullLogger()
	logger.Level = logrus.TraceLevel

	notifier := SetupNotifier(factory, logger)

	notifier.config.Sender = mail.Address{
		Name:    "Admin",
		Address: "admin@example.com",
	}

	gomock.InOrder(
		factory.EXPECT().GetClient().Return(client, nil),
		client.EXPECT().DialWithContext(context.Background()).Return(nil),
		client.EXPECT().Send(gomock.Any()).Return(fmt.Errorf("no way mister")),
	)

	assert.EqualError(t, notifier.Send(context.Background(), mail.Address{Name: "Example One", Address: "admin@example.cm"}, "example subject", et, nil), "notifier: smtp: failed to send message: no way mister")
}

func TestSMTPNotifier_Send_ErrorDial(t *testing.T) {
	ctrl, factory, client, et := SetupMockTest(t)
	defer ctrl.Finish()

	logger, _ := test.NewNullLogger()
	logger.Level = logrus.TraceLevel

	notifier := SetupNotifier(factory, logger)

	notifier.config.Sender = mail.Address{
		Name:    "Admin",
		Address: "admin@example.com",
	}

	gomock.InOrder(
		factory.EXPECT().GetClient().Return(client, nil),
		client.EXPECT().DialWithContext(context.Background()).Return(fmt.Errorf("DIND NX container: there's no way it's DIND")),
	)

	assert.EqualError(t, notifier.Send(context.Background(), mail.Address{Name: "Example One", Address: "admin@example.cm"}, "example subject", et, nil), "notifier: smtp: failed to dial connection: DIND NX container: there's no way it's DIND")
}

func TestSMTPNotifier_Send_ErrorTemplate(t *testing.T) {
	failText := tt.Must(tt.New("fail").Funcs(tt.FuncMap{
		"fail": func() (string, error) { return "", fmt.Errorf("text template error") },
	}).Parse("{{ fail }}"))

	failHTML := th.Must(th.New("fail").Funcs(th.FuncMap{
		"fail": func() (string, error) { return "", fmt.Errorf("html template error") },
	}).Parse("{{ fail }}"))

	goodText, err := tt.New("good").Parse("Hello World")
	require.NoError(t, err)

	goodHTML, err := th.New("good").Parse("<p>Hello World</p>")
	require.NoError(t, err)

	testCases := []struct {
		name        string
		disableHTML bool
		et          *templates.EmailTemplate
		err         string
	}{
		{
			"ShouldReturnErrorWhenTextTemplateFailsWithHTMLDisabled",
			true,
			&templates.EmailTemplate{Text: failText, HTML: goodHTML},
			`notifier: smtp: failed to create envelope: failed to set body: text template errored: failed to execute template: template: fail:1:3: executing "fail" at <fail>: error calling fail: text template error`,
		},
		{
			"ShouldReturnErrorWhenTextTemplateFailsWithHTMLEnabled",
			false,
			&templates.EmailTemplate{Text: failText, HTML: goodHTML},
			`notifier: smtp: failed to create envelope: failed to set body: text template errored: failed to execute template: template: fail:1:3: executing "fail" at <fail>: error calling fail: text template error`,
		},
		{
			"ShouldReturnErrorWhenHTMLTemplateFails",
			false,
			&templates.EmailTemplate{Text: goodText, HTML: failHTML},
			`notifier: smtp: failed to create envelope: failed to set body: html template errored: failed to execute template: template: fail:1:3: executing "fail" at <fail>: error calling fail: html template error`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			factory := NewMockSMTPClientFactory(ctrl)
			logger, _ := test.NewNullLogger()

			notifier := SetupNotifier(factory, logger)
			notifier.config.Sender = mail.Address{Name: "Admin", Address: "admin@example.com"}
			notifier.config.DisableHTMLEmails = tc.disableHTML

			err := notifier.Send(context.Background(), mail.Address{Name: "User", Address: "user@example.com"}, "subject", tc.et, nil)

			if len(tc.err) != 0 {
				assert.EqualError(t, err, tc.err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestSMTPNotifier_Send_ErrorGetClient(t *testing.T) {
	ctrl, factory, _, et := SetupMockTest(t)
	defer ctrl.Finish()

	logger, _ := test.NewNullLogger()
	logger.Level = logrus.TraceLevel

	notifier := SetupNotifier(factory, logger)

	notifier.config.Sender = mail.Address{
		Name:    "Admin",
		Address: "admin@example.com",
	}

	gomock.InOrder(
		factory.EXPECT().GetClient().Return(nil, fmt.Errorf("no client for you, 1 year")),
	)

	assert.EqualError(t, notifier.Send(context.Background(), mail.Address{Name: "Example One", Address: "admin@example.cm"}, "example subject", et, nil), "notifier: smtp: failed to establish client: no client for you, 1 year")
}

type testSOCKS5Proxy struct {
	listener net.Listener

	mu     sync.Mutex
	routes map[string]string
}

func (p *testSOCKS5Proxy) serve() {
	for {
		conn, err := p.listener.Accept()
		if err != nil {
			return
		}

		go p.handle(conn)
	}
}

func (p *testSOCKS5Proxy) handle(conn net.Conn) {
	defer conn.Close()

	target, err := readTestSOCKS5Connect(conn)
	if err != nil {
		return
	}

	upstream, err := net.DialTimeout("tcp", target, time.Second*5)
	if err != nil {
		_, _ = conn.Write([]byte{0x05, 0x05, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00})

		return
	}

	defer upstream.Close()

	p.mu.Lock()
	p.routes[upstream.LocalAddr().String()] = target
	p.mu.Unlock()

	if _, err = conn.Write([]byte{0x05, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}); err != nil {
		return
	}

	done := make(chan struct{}, 2)

	go func() {
		_, _ = io.Copy(upstream, conn)

		done <- struct{}{}
	}()

	go func() {
		_, _ = io.Copy(conn, upstream)

		done <- struct{}{}
	}()

	<-done
}

func (p *testSOCKS5Proxy) forwarded(target, remote string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.routes[remote] == target
}

var (
	testSOCKS5ProxyOnce     sync.Once
	testSOCKS5ProxyInstance *testSOCKS5Proxy
	testSOCKS5ProxyErr      error
)

func getTestSOCKS5Proxy(t *testing.T) *testSOCKS5Proxy {
	t.Helper()

	testSOCKS5ProxyOnce.Do(func() {
		var listener net.Listener

		if listener, testSOCKS5ProxyErr = net.Listen("tcp", "127.0.0.1:0"); testSOCKS5ProxyErr != nil {
			return
		}

		testSOCKS5ProxyInstance = &testSOCKS5Proxy{listener: listener, routes: map[string]string{}}

		go testSOCKS5ProxyInstance.serve()
	})

	require.NoError(t, testSOCKS5ProxyErr)

	return testSOCKS5ProxyInstance
}

func readTestSOCKS5Connect(conn net.Conn) (target string, err error) {
	buf := make([]byte, 256)

	if _, err = io.ReadFull(conn, buf[:2]); err != nil {
		return "", err
	}

	if buf[0] != 0x05 {
		return "", fmt.Errorf("unsupported socks version %d", buf[0])
	}

	if _, err = io.ReadFull(conn, buf[:buf[1]]); err != nil {
		return "", err
	}

	if _, err = conn.Write([]byte{0x05, 0x00}); err != nil {
		return "", err
	}

	if _, err = io.ReadFull(conn, buf[:4]); err != nil {
		return "", err
	}

	if buf[1] != 0x01 {
		return "", fmt.Errorf("unsupported socks command %d", buf[1])
	}

	var host string

	switch buf[3] {
	case 0x01, 0x04:
		size := net.IPv4len

		if buf[3] == 0x04 {
			size = net.IPv6len
		}

		if _, err = io.ReadFull(conn, buf[:size]); err != nil {
			return "", err
		}

		host = net.IP(buf[:size]).String()
	case 0x03:
		if _, err = io.ReadFull(conn, buf[:1]); err != nil {
			return "", err
		}

		size := int(buf[0])

		if _, err = io.ReadFull(conn, buf[:size]); err != nil {
			return "", err
		}

		host = string(buf[:size])
	default:
		return "", fmt.Errorf("unsupported socks address type %d", buf[3])
	}

	if _, err = io.ReadFull(conn, buf[:2]); err != nil {
		return "", err
	}

	return net.JoinHostPort(host, strconv.Itoa(int(buf[0])<<8|int(buf[1]))), nil
}

type testSMTPServerMode int

const (
	testSMTPServerModePlain testSMTPServerMode = iota
	testSMTPServerModeStartTLS
	testSMTPServerModeImplicitTLS
)

type testSMTPServer struct {
	listener    net.Listener
	mode        testSMTPServerMode
	certificate tls.Certificate

	mu      sync.Mutex
	addrs   []string
	secured bool
}

func newTestSMTPServer(t *testing.T, mode testSMTPServerMode, certificate tls.Certificate) *testSMTPServer {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	server := &testSMTPServer{listener: listener, mode: mode, certificate: certificate}

	t.Cleanup(func() {
		_ = listener.Close()
	})

	go server.serve()

	return server
}

func (s *testSMTPServer) port() uint16 {
	return uint16(s.listener.Addr().(*net.TCPAddr).Port) //nolint:gosec // G115: TCP ports always fit in a uint16.
}

func (s *testSMTPServer) remotes() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]string(nil), s.addrs...)
}

func (s *testSMTPServer) negotiatedTLS() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.secured
}

func (s *testSMTPServer) serve() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}

		s.mu.Lock()
		s.addrs = append(s.addrs, conn.RemoteAddr().String())
		s.mu.Unlock()

		go s.handle(conn)
	}
}

func (s *testSMTPServer) secure(conn net.Conn) (*tls.Conn, error) {
	tlsConn := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{s.certificate}, MinVersion: tls.VersionTLS12})

	if err := tlsConn.Handshake(); err != nil {
		return nil, err
	}

	s.mu.Lock()
	s.secured = true
	s.mu.Unlock()

	return tlsConn, nil
}

func (s *testSMTPServer) handle(conn net.Conn) {
	defer func() {
		_ = conn.Close()
	}()

	_ = conn.SetDeadline(time.Now().Add(time.Second * 10))

	upgraded := false

	if s.mode == testSMTPServerModeImplicitTLS {
		tlsConn, err := s.secure(conn)
		if err != nil {
			return
		}

		conn, upgraded = tlsConn, true
	}

	reader := bufio.NewReader(conn)

	if _, err := conn.Write([]byte("220 localhost ESMTP\r\n")); err != nil {
		return
	}

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}

		command := strings.ToUpper(strings.TrimSpace(line))

		switch {
		case command == "QUIT":
			_, _ = conn.Write([]byte("221 Bye\r\n"))

			return
		case strings.HasPrefix(command, "EHLO"), strings.HasPrefix(command, "HELO"):
			if s.mode == testSMTPServerModeStartTLS && !upgraded {
				_, _ = conn.Write([]byte("250-localhost\r\n250 STARTTLS\r\n"))
			} else {
				_, _ = conn.Write([]byte("250 localhost\r\n"))
			}
		case command == "STARTTLS" && s.mode == testSMTPServerModeStartTLS && !upgraded:
			if _, err = conn.Write([]byte("220 Ready to start TLS\r\n")); err != nil {
				return
			}

			tlsConn, err := s.secure(conn)
			if err != nil {
				return
			}

			conn, upgraded = tlsConn, true
			reader = bufio.NewReader(conn)
		default:
			_, _ = conn.Write([]byte("250 OK\r\n"))
		}
	}
}

func newTestSMTPCertificate(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "localhost"},
		DNSNames:              []string{"localhost"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)

	leaf, err := x509.ParseCertificate(der)
	require.NoError(t, err)

	pool := x509.NewCertPool()
	pool.AddCert(leaf)

	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, pool
}
