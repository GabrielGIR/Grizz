import { useEffect, useState } from 'react'

/** The value, once it has stopped changing for a moment: so typing does not ask the server at every key. */
export function useCalmo<T>(valor: T, ms = 180): T {
  const [calmo, setCalmo] = useState(valor)
  const clave = JSON.stringify(valor)
  useEffect(() => {
    const t = setTimeout(() => setCalmo(JSON.parse(clave)), ms)
    return () => clearTimeout(t)
  }, [clave, ms])
  return calmo
}
