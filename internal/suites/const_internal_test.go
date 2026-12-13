// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

//go:build !externalsuites

package suites

const (
	testConsoleDocument = `<!doctype html>
<html><body><script>
console.warn('a warning');
console.error('an error');
Promise.reject(new Error('a rejection'));
setTimeout(() => { throw new Error('an exception') }, 0);
</script><div id="reported"></div></body></html>`

	testNetworkDocument = `<!doctype html>
<html><body><script>
fetch('/ok').then((response) => response.text()).then(() => fetch('/drop', {method: 'PUT'})).catch(() => {}).then(() => {
	document.body.insertAdjacentHTML('beforeend', '<div id="reported"></div>');
});
</script></body></html>`

	testWaitDocument = `<!doctype html>
<html><body><div id="present">here</div>
<iframe srcdoc="<html><body><strong id='inner'>framed</strong></body></html>"></iframe></body></html>`
)

const (
	portalScreenshotWidth  = 450
	portalScreenshotHeight = 700
	portalScreenshotScale  = 3

	portalScreenshotDir = "docs/static/images"
	portalScreenshotEnv = "AUTHELIA_PORTAL_SCREENSHOTS"
)
