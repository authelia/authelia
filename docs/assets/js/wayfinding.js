// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

// The distance from the top of the viewport at which a heading becomes the current one. This must be greater than the
// scroll-margin-top of the headings so that following a link to a heading makes it the current one.
const CURRENT_OFFSET = 120;

/**
 * Scrolls only the container, never the page, so that the element is centered within it if it's not already visible.
 */
function reveal(container, element) {
    const outer = container.getBoundingClientRect();
    const inner = element.getBoundingClientRect();

    if (inner.top >= outer.top && inner.bottom <= outer.bottom) {
        return;
    }

    container.scrollTop += inner.top - outer.top - (outer.height - inner.height) / 2;
}

function initSidebar() {
    const selector = ".section-nav li.active > a";

    const sidebar = document.querySelector(".docs-sidebar .section-nav");
    const active = sidebar?.querySelector("li.active > a");

    if (active) {
        reveal(sidebar, active);
    }

    // The offcanvas has no layout until it's shown.
    const offcanvas = document.getElementById("offcanvasNavSection");

    offcanvas?.addEventListener("shown.bs.offcanvas", () => {
        const body = offcanvas.querySelector(".offcanvas-body");
        const link = offcanvas.querySelector(selector);

        if (body && link) {
            reveal(body, link);
        }
    });
}

function initTableOfContents() {
    // This is used in place of the Bootstrap ScrollSpy as that clears the current link while no heading is near the top of
    // the viewport, which is most of the time in long sections.
    const toc = document.querySelector(".docs-toc");

    if (!toc) {
        return;
    }

    const entries = [...toc.querySelectorAll("#toc a")]
        .map((link) => ({ link, heading: document.getElementById(decodeURIComponent(link.hash.slice(1))) }))
        .filter(({ heading }) => heading);

    if (entries.length === 0) {
        return;
    }

    let current = null;
    let pending = false;

    const update = () => {
        pending = false;

        const root = document.documentElement;
        const atEnd = window.scrollY > 0 && window.scrollY + window.innerHeight >= root.scrollHeight - 2;
        const next = atEnd
            ? entries.at(-1)
            : entries.findLast(({ heading }) => heading.getBoundingClientRect().top <= CURRENT_OFFSET);

        if (next?.link === current) {
            return;
        }

        current?.classList.remove("active");
        current?.removeAttribute("aria-current");
        current = next?.link;

        if (current) {
            current.classList.add("active");
            current.setAttribute("aria-current", "true");
            reveal(toc, current);
        }
    };

    const schedule = () => {
        if (!pending) {
            pending = true;
            window.requestAnimationFrame(update);
        }
    };

    window.addEventListener("scroll", schedule, { passive: true });
    window.addEventListener("resize", schedule, { passive: true });

    update();
}

export function initWayfinding() {
    initSidebar();
    initTableOfContents();
}
