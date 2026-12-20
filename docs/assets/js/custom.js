// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

// Put your custom JS code here
import * as bootstrap from "bootstrap";
import { initClientDirectory } from "./clients-filter.js";
import { initSiteVariables } from "./site-variables.js";
import { initGetStarted } from "./get-started/page.js";
import { configureTabs } from "./tabs.js";

window.bootstrap = bootstrap;

configureTabs("env");
configureTabs("session");
configureTabs("config");

initSiteVariables(bootstrap.Offcanvas);

// Step pills: mark the pill whose section heading was passed last.
const stepNavs = document.querySelectorAll(".au-steps");
if (stepNavs.length > 0 && "IntersectionObserver" in window) {
  const steps = [...document.querySelectorAll(".au-steps .au-step")];
  const targets = steps.map((a) => document.getElementById(a.hash.slice(1))).filter(Boolean);
  const update = () => {
    let current = null;
    for (const t of targets) if (t.getBoundingClientRect().top <= 120) current = t;
    for (const a of steps) a.classList.toggle("is-active", current !== null && a.hash === `#${current.id}`);
  };
  const observer = new IntersectionObserver(update, { rootMargin: "-120px 0px 0px 0px" });
  for (const t of targets) observer.observe(t);
  update();
}

initClientDirectory();

initGetStarted();
