// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

//go:build externalsuites

package suites

import (
	"sync/atomic"
)

const (
	tableScrollWrapperClass = "table-responsive"

	tableOverflowJS = `() => {
	const doc = document.documentElement;

	const scroller = (el) => {
		for (let node = el.parentElement; node; node = node.parentElement) {
			const overflowX = getComputedStyle(node).overflowX;

			if (overflowX === 'auto' || overflowX === 'scroll' || overflowX === 'hidden') {
				return node;
			}
		}

		return null;
	};

	return {
		clientWidth: doc.clientWidth,
		tables: [...document.querySelectorAll('table')].map((table) => {
			const box = scroller(table);

			return {
				scrolls: box !== null,
				right: Math.round((box || table).getBoundingClientRect().right),
				width: Math.round(table.getBoundingClientRect().width),
			};
		}),
	};
}`

	documentOverflowJS = `() => {
	const doc = document.documentElement;

	return doc.scrollWidth - doc.clientWidth;
}`
)

var (
	globalDevServer atomic.Pointer[DevServer]
)

var HugoDocsDevServer = DevServerConfig{
	Name:       "hugo-docs",
	ProjectDir: "docs",
	Port:       1313,
	Script:     "ci",
}

var ReactEmailTemplatesDevServer = DevServerConfig{
	Name:       "email-templates",
	ProjectDir: "internal/templates/src",
	Port:       3000,
	Script:     "dev",
}
