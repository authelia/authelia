// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"golang.org/x/net/html"

	"github.com/authelia/authelia/v4/internal/utils"
)

const (
	emailPollInterval = time.Millisecond * 100
	emailPollTimeout  = time.Second * 5

	emailSubjectConfirmIdentity = "[Authelia] Confirm your identity"
	emailRecipientPollInterval  = time.Millisecond * 500
)

// EmailMessagesResponse represents the response from the mail server messages endpoint.
type EmailMessagesResponse struct {
	Total         int            `json:"total"`
	Unread        int            `json:"unread"`
	Count         int            `json:"count"`
	MessagesCount int            `json:"messages_count"`
	Start         int            `json:"start"`
	Tags          []string       `json:"tags"`
	Messages      []EmailMessage `json:"messages"`
}

// EmailMessage represents a single message from the mail server.
type EmailMessage struct {
	ID          string    `json:"ID"`
	MessageID   string    `json:"MessageID"`
	Read        bool      `json:"Read"`
	From        Address   `json:"From"`
	To          []Address `json:"To"`
	Cc          []Address `json:"Cc"`
	Bcc         []Address `json:"Bcc"`
	ReplyTo     []Address `json:"ReplyTo"`
	Subject     string    `json:"Subject"`
	Created     time.Time `json:"Created"`
	Tags        []string  `json:"Tags"`
	Size        int       `json:"Size"`
	Attachments int       `json:"Attachments"`
	Snippet     string    `json:"Snippet"`
}

// Address represents an email address of an EmailMessage.
type Address struct {
	Name    string `json:"Name"`
	Address string `json:"Address"`
}

// GetContentReader returns a reader for the HTML content of this message.
func (m *EmailMessage) GetContentReader() (reader io.ReadCloser, err error) {
	client := NewHTTPClient()

	req, err := http.NewRequest(fasthttp.MethodGet, fmt.Sprintf("%s/view/%s.html", MailBaseURL, m.ID), nil)
	if err != nil {
		return nil, err
	}

	req.Header.Add(fasthttp.HeaderAccept, "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}

	return resp.Body, nil
}

// GetContent returns the HTML content of this message.
func (m *EmailMessage) GetContent() (content []byte, err error) {
	reader, err := m.GetContentReader()

	defer func() {
		_ = reader.Close()
	}()

	content, _ = io.ReadAll(reader)

	return content, nil
}

func getHTMLNodeAttr(n *html.Node, key string) (value string, ok bool) {
	for _, attr := range n.Attr {
		if attr.Key == key {
			return attr.Val, true
		}
	}

	return "", false
}

func getHTMLNodeHasID(n *html.Node, id string) bool {
	if n.Type == html.ElementNode {
		value, ok := getHTMLNodeAttr(n, "id")
		if ok && value == id {
			return true
		}
	}

	return false
}

func getHTMLNodeWithID(n *html.Node, id string) (found *html.Node) {
	if getHTMLNodeHasID(n, id) {
		return n
	}

	for c := n.FirstChild; c != nil; c = c.NextSibling {
		found = getHTMLNodeWithID(c, id)
		if found != nil {
			return found
		}
	}

	return nil
}

func doGetEmailNodeID(t *testing.T, subject, id string) (node *html.Node) {
	t.Helper()

	msg := doGetLastEmailMessageWithSubject(t, subject)

	reader, err := msg.GetContentReader()
	require.NoError(t, err)

	defer reader.Close()

	node, err = html.Parse(reader)
	require.NoError(t, err)

	return getHTMLNodeWithID(node, id)
}

func doGetOneTimeCodeFromLastMail(t *testing.T) string {
	t.Helper()

	element := doGetEmailNodeID(t, emailSubjectConfirmIdentity, "one-time-code")

	require.NotNil(t, element)
	require.NotNil(t, element.FirstChild)
	require.NotNil(t, element.LastChild)
	require.Equal(t, element.FirstChild, element.LastChild)

	return element.FirstChild.Data
}

//nolint:unused
func doGetOneTimeCodeLinkRevokeFromLastMail(t *testing.T) string {
	t.Helper()

	element := doGetEmailNodeID(t, "[Authelia] Confirm your identity", "link-revoke")

	require.NotNil(t, element)

	return doGetNodeAttribute(t, element, "href")
}

func doGetResetPasswordJWTLinkFromLastEmail(t *testing.T) string {
	t.Helper()

	element := doGetEmailNodeID(t, "[Authelia] Reset your password", "link")

	require.NotNil(t, element)

	return doGetNodeAttribute(t, element, "href")
}

//nolint:unused
func doGetResetPasswordJWTLinkRevokeFromLastEmail(t *testing.T) string {
	t.Helper()

	element := doGetEmailNodeID(t, "[Authelia] Reset your password", "link-revoke")

	require.NotNil(t, element)

	return doGetNodeAttribute(t, element, "href")
}

func doGetNodeAttribute(t *testing.T, node *html.Node, key string) string {
	t.Helper()

	for _, attr := range node.Attr {
		if attr.Key != key {
			continue
		}

		return attr.Val
	}

	require.Fail(t, fmt.Sprintf("Attribute '%s' Not Found On Node", key))

	return ""
}

func doGetLastEmailMessageWithSubject(t *testing.T, subject string) (message EmailMessage) {
	t.Helper()

	err := utils.CheckUntil(emailPollInterval, emailPollTimeout, func() (bool, error) {
		messages, err := doGetEmailMessages()
		if err != nil {
			return false, nil
		}

		for i := len(messages) - 1; i >= 0; i-- {
			if subject == messages[i].Subject && !messages[i].Read {
				message = messages[i]

				return true, nil
			}
		}

		return false, nil
	})

	require.NoError(t, err, "Didn't find the message with subject '%s'.", subject)

	return message
}

func doGetEmailMessages() (messages []EmailMessage, err error) {
	var emr EmailMessagesResponse

	res, err := doHTTPGetQuery(fmt.Sprintf("%s/api/v1/messages", MailBaseURL))
	if err != nil {
		return nil, err
	}

	if err = json.Unmarshal(res, &emr); err != nil {
		return nil, err
	}

	return emr.Messages, nil
}

func doAwaitOneTimeCodeForRecipient(ctx context.Context, recipient string, timeout time.Duration) (code string, err error) {
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}

		if code, err = findOneTimeCodeForRecipient(recipient); err == nil && code != "" {
			return code, nil
		}

		time.Sleep(emailRecipientPollInterval)
	}

	if err == nil {
		err = fmt.Errorf("no unread '%s' email was sent to '%s' within %s", emailSubjectConfirmIdentity, recipient, timeout)
	}

	return "", err
}

func findOneTimeCodeForRecipient(recipient string) (code string, err error) {
	messages, err := doGetEmailMessages()
	if err != nil {
		return "", err
	}

	for i := len(messages) - 1; i >= 0; i-- {
		message := messages[i]

		if message.Subject != emailSubjectConfirmIdentity || message.Read || !isEmailAddressedTo(message, recipient) {
			continue
		}

		return getOneTimeCodeFromMessage(message, recipient)
	}

	return "", nil
}

func getOneTimeCodeFromMessage(message EmailMessage, recipient string) (code string, err error) {
	reader, err := message.GetContentReader()
	if err != nil {
		return "", err
	}

	node, err := html.Parse(reader)

	_ = reader.Close()

	if err != nil {
		return "", err
	}

	if element := getHTMLNodeWithID(node, "one-time-code"); element != nil && element.FirstChild != nil {
		return strings.TrimSpace(element.FirstChild.Data), nil
	}

	return "", fmt.Errorf("the '%s' email sent to '%s' has no one-time code", message.Subject, recipient)
}

func doGetEmailMessageIDsForRecipient(subject, recipient string) (ids map[string]struct{}, err error) {
	messages, err := doGetEmailMessages()
	if err != nil {
		return nil, err
	}

	ids = map[string]struct{}{}

	for _, message := range messages {
		if message.Subject == subject && isEmailAddressedTo(message, recipient) {
			ids[message.ID] = struct{}{}
		}
	}

	return ids, nil
}

func doAwaitNewOneTimeCodeForRecipient(subject, recipient string, exclude map[string]struct{}, timeout time.Duration) (code string, err error) {
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		var messages []EmailMessage

		if messages, err = doGetEmailMessages(); err == nil {
			for _, message := range messages {
				if _, seen := exclude[message.ID]; seen || message.Subject != subject || !isEmailAddressedTo(message, recipient) {
					continue
				}

				return getOneTimeCodeFromMessage(message, recipient)
			}
		}

		time.Sleep(emailRecipientPollInterval)
	}

	if err == nil {
		err = fmt.Errorf("no new '%s' email was sent to '%s' within %s", subject, recipient, timeout)
	}

	return "", err
}

func isEmailAddressedTo(message EmailMessage, recipient string) bool {
	for _, address := range message.To {
		if strings.EqualFold(address.Address, recipient) {
			return true
		}
	}

	return false
}
