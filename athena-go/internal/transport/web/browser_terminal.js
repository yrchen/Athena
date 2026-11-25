const screen = document.getElementById('terminal-screen');
const form = document.getElementById('terminal-controls');
const keys = {ArrowUp:'up', ArrowDown:'down', ArrowRight:'open', Enter:'open', ArrowLeft:'back', PageUp:'prev', PageDown:'next', q:'quit', Q:'quit', c:'categories', C:'categories', a:'archive', A:'archive', n:'searchnext', N:'searchnext', p:'searchprev', P:'searchprev'};
screen.focus();
screen.addEventListener('keydown', event => {
  if ((event.key === "s" || event.key === "S") && !event.ctrlKey && !event.altKey && !event.metaKey) {
    event.preventDefault();
    form.elements.query.focus();
    return;
  }
  const key = keys[event.key];
  if (!key || event.ctrlKey || event.altKey || event.metaKey) return;
  event.preventDefault();
  const button = form.querySelector(`button[value="${key}"]`);
  if (button) form.requestSubmit(button);
});
