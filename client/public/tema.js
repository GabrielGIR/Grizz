// Theme before first paint, shared with the landing's choice: the visitor's, else the system's.
// A file and not an inline script, so the page can forbid every inline script (csp.json).
;(function () {
  var t = null
  try {
    t = localStorage.getItem('grizz-tema')
  } catch {}
  if (t !== 'claro' && t !== 'oscuro') t = matchMedia('(prefers-color-scheme: dark)').matches ? 'oscuro' : 'claro'
  document.documentElement.dataset.tema = t
})()
