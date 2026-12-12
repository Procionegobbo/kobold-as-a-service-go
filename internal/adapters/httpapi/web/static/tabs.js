// Code example tabs: progressive enhancement, without JS every panel but
// the first stays hidden and the page still works.
document.querySelectorAll('[data-code-tabs]').forEach((container) => {
  const buttons = container.querySelectorAll('[data-tab-button]');
  const panels = container.querySelectorAll('[data-tab-panel]');
  const activate = (key) => {
    panels.forEach((p) => { p.hidden = p.dataset.tabPanel !== key; });
    buttons.forEach((b) => b.setAttribute('aria-selected', String(b.dataset.tabButton === key)));
  };
  buttons.forEach((b) => b.addEventListener('click', () => activate(b.dataset.tabButton)));
  activate(buttons[0].dataset.tabButton);
});
