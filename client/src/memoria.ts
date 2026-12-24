// What is half typed stays in this tab, so leaving a screen or reloading loses nothing.
// Every key carries the person: on a shared computer nobody opens somebody else's draft, with its costs.

export function recordado<T>(clave: string): T | null {
  try {
    return JSON.parse(sessionStorage.getItem(clave) ?? 'null') as T | null
  } catch {
    return null
  }
}

export function recordar(clave: string, valor: unknown) {
  try {
    if (valor === null) sessionStorage.removeItem(clave)
    else sessionStorage.setItem(clave, JSON.stringify(valor))
  } catch {
    // Without storage it lasts until leaving the screen.
  }
}
