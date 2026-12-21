// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

// Based on: https://github.com/gohugoio/hugoDocs/blob/master/_vendor/github.com/gohugoio/gohugoioTheme/assets/js/tabs.js

const storageName = (name) => `tab-preference-${name}`;

const toggle = (name, root, storage, event, allTabs, allPanes) => {
  let targetKey;

  if (event.target) {
    event.preventDefault();
    targetKey = event.currentTarget.getAttribute(`data-toggle-${name}-tab`);
  } else {
    targetKey = event;
  }

  const selectedTabs = root.querySelectorAll(`[data-toggle-${name}-tab=${targetKey}]`);
  const selectedPanes = root.querySelectorAll(`[data-${name}-pane=${targetKey}]`);

  if (selectedTabs.length === 0) {
    return;
  }

  if (storage) {
    storage.setItem(storageName(name), targetKey);
  }

  const blockOf = (el) => el.getAttribute(`data-${name}-block`);
  const blocks = new Set([...selectedTabs].map(blockOf));

  for (const tab of allTabs) {
    if (!blocks.has(blockOf(tab))) continue;
    tab.classList.remove("active");
    tab.setAttribute("aria-selected", "false");
    tab.setAttribute("tabindex", "-1");
  }

  for (const pane of allPanes) {
    if (blocks.has(blockOf(pane))) pane.classList.remove("active");
  }

  for (let i = 0; i < selectedTabs.length; i++) {
    selectedTabs[i].classList.add("active");
    selectedTabs[i].setAttribute("aria-selected", "true");
    selectedTabs[i].removeAttribute("tabindex");
    selectedPanes[i].classList.add("show", "active");
  }
};

/**
 * Wires up a group of code tabs: clicking a tab selects the same tab in every block of the group on the page, and the
 * choice is kept in localStorage so it applies on other pages and in other open browser tabs. Tabs and panes that carry
 * data-<name>-block only change in blocks that have the chosen tab; without it the whole group switches together.
 */
export function configureTabs(name, root = document, storage = window.localStorage, win = window) {
  const allTabs = root.querySelectorAll(`[data-toggle-${name}-tab]`);
  const allPanes = root.querySelectorAll(`[data-${name}-pane]`);

  if (allTabs.length === 0 && allPanes.length === 0) {
    return;
  }

  if (storage) {
    const value = storage.getItem(storageName(name));
    if (value) {
      toggle(name, root, storage, value, allTabs, allPanes);
    }

    win.addEventListener("storage", (ev) => {
      if (ev.key !== storageName(name)) {
        return;
      }

      if (ev.newValue && ev.newValue !== "") {
        toggle(name, root, storage, ev.newValue, allTabs, allPanes);
      }
    });
  }

  const clickListener = (ev) => toggle(name, root, storage, ev, allTabs, allPanes);

  for (let i = 0; i < allTabs.length; i++) {
    allTabs[i].addEventListener("click", clickListener);
  }
}
