// Theme before first paint, shared with the landing's choice: the visitor's, else the system's.
// And the view: with drawings unless this browser chose the simple one.
// A file and not an inline script, so the page can forbid every inline script (csp.json).
;(function () {
  var t = null
  var v = null
  try {
    t = localStorage.getItem('grizz-tema')
    v = localStorage.getItem('grizz-vista')
  } catch {}
  if (t !== 'claro' && t !== 'oscuro') t = matchMedia('(prefers-color-scheme: dark)').matches ? 'oscuro' : 'claro'
  document.documentElement.dataset.tema = t
  document.documentElement.dataset.vista = v === 'simple' ? v : 'dibujos'
})()
