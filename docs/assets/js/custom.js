// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

// Based on: https://github.com/gohugoio/hugoDocs/blob/master/_vendor/github.com/gohugoio/gohugoioTheme/assets/js/tabs.js
// Put your custom JS code here
import * as bootstrap from "bootstrap";
import { initClientDirectory } from "./clients-filter.js";
import { initSiteVariables } from "./site-variables.js";
import { initGetStarted } from "./get-started/page.js";

window.bootstrap = bootstrap;

/**
 * Scripts which manages Code Toggle tabs.
 */

const customTabsStorageName = (name) => {
  return `tab-preference-${name}`;
};

const customTabsToggle = (name, event, allTabs, allPanes) => {
  let targetKey;

  if (event.target) {
    event.preventDefault();
    targetKey = event.currentTarget.getAttribute(`data-toggle-${name}-tab`);
  } else {
    targetKey = event;
  }

  if (window.localStorage) {
    window.localStorage.setItem(customTabsStorageName(name), targetKey);
  }

  let i;

  for (i = 0; i < allTabs.length; i++) {
    allTabs[i].classList.remove("active");
    allPanes[i].classList.remove("active");
  }

  const selectedTabs = document.querySelectorAll(`[data-toggle-${name}-tab=${targetKey}]`);
  const selectedPanes = document.querySelectorAll(`[data-${name}-pane=${targetKey}]`);

  for (i = 0; i < selectedTabs.length; i++) {
    selectedTabs[i].classList.add("active");
    selectedPanes[i].classList.add("show", "active");
  }
};

const customTabsToggleListener = (name, allTabs, allPanes) => {
  return (ev) => {
    customTabsToggle(name, ev, allTabs, allPanes);
  };
};

const customTabsStorageListener = (name) => {
  return (ev) => {
    if (ev.key !== customTabsStorageName(name)) {
      return;
    }

    if (ev.newValue && ev.newValue !== "") {
      customTabsToggle(name, ev.newValue);
    }
  };
};

const customTabsConfigure = (name) => {
  // Find all of the related tabs on the page.
  const allTabs = document.querySelectorAll(`[data-toggle-${name}-tab]`);
  const allPanes = document.querySelectorAll(`[data-${name}-pane]`);

  // If no tabs or panes exist skip everything.
  if (allTabs.length === 0 && allPanes.length === 0) {
    return;
  }

  // If the browser supports localStorage, setup localStorage elements.
  if (window.localStorage) {
    // If the preference value exists, make sure those tabs are selected.
    const value = window.localStorage.getItem(customTabsStorageName(name));
    if (value) {
      customTabsToggle(name, value, allTabs, allPanes);
    }

    // Make sure we listen for storage events for changes to the specific storage key.
    window.addEventListener("storage", customTabsStorageListener(name));
  }

  // Create the listener used for click events.
  const clickListener = customTabsToggleListener(name, allTabs, allPanes);

  // Make sure each tab has the click event listener.
  for (let i = 0; i < allTabs.length; i++) {
    allTabs[i].addEventListener("click", clickListener);
  }
};

// Register the 'env' tab group listeners etc. on page load.
customTabsConfigure("env");
customTabsConfigure("session");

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
