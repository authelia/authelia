// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"
	"net/url"
)

type testRequestCtx struct {
	Request  *http.Request
	Response *Response
}

func newTestRequest() *http.Request {
	return WithRequestState(&http.Request{
		Method:     http.MethodGet,
		URL:        &url.URL{Path: "/"},
		RequestURI: "/",
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
		Header:     http.Header{},
		Body:       http.NoBody,
		RemoteAddr: "0.0.0.0:0",
	})
}

func newTestRequestCtx() *testRequestCtx {
	return &testRequestCtx{Request: newTestRequest(), Response: NewResponse()}
}

func (ctx *testRequestCtx) serve(handler http.Handler) {
	handler.ServeHTTP(ctx.Response, ctx.Request)
}
