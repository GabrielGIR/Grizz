import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import type { KeyboardEvent } from 'react'
import { consultaVariantes, useVariantes } from '../api/consultas'
import type { S } from '../api/cliente'
import { cantidad } from '../formato'
import { useCalmo } from './calmo'
import { mensaje } from './Estado'

/** A variant in words: the product and its values. "Casco integral · Negro · M" */
export const describir = (v: S['VarianteVenta']) => [v.producto, ...v.valores.map((x) => x.valor)].join(' · ')

/**
 * Finds a variant by name, SKU or barcode, to buy, adjust or move it. Unlike the counter's search, one without
 * stock or without a price can be chosen too. A scanner's Enter picks the exact code.
 */
export function BuscarVariante({ negocio, sucursal, elegir, etiqueta = 'Producto' }: { negocio: string; sucursal: string; elegir: (v: S['VarianteVenta']) => void; etiqueta?: string }) {
  const [texto, setTexto] = useState('')
  const buscar = useCalmo(texto.trim(), 150)
  const q = useVariantes(negocio, sucursal, buscar)
  const cliente = useQueryClient()
  const visibles = buscar ? (q.data ?? []) : []

  function tomar(v: S['VarianteVenta']) {
    elegir(v)
    setTexto('')
  }

  async function alEnter(e: KeyboardEvent) {
    if (e.key !== 'Enter') return
    e.preventDefault()
    const t = texto.trim()
    if (!t) return
    const vs = await cliente.fetchQuery(consultaVariantes(negocio, sucursal, t)).catch(() => [])
    const v = vs.find((v) => v.codigo_barras === t || v.sku?.toLowerCase() === t.toLowerCase()) ?? (vs.length === 1 ? vs[0] : undefined)
    if (v) tomar(v)
  }

  return (
    <div className="buscar-variante">
      <label className="fila-campo">
        <span className="campo-etiqueta">{etiqueta}</span>
        <input
          type="search"
          className="campo"
          placeholder="Nombre, SKU o código de barras"
          autoComplete="off"
          value={texto}
          onChange={(e) => setTexto(e.target.value)}
          onKeyDown={(e) => void alEnter(e)}
        />
      </label>
      {q.isError && <p className="error">{mensaje(q.error)}</p>}
      {buscar && !q.isFetching && visibles.length === 0 && <p className="nota">Nada coincide con «{buscar}».</p>}
      {visibles.length > 0 && (
        <ul className="resultados" data-actualizando={q.isPlaceholderData || undefined}>
          {visibles.map((v) => (
            <li key={v.id}>
              <button type="button" onClick={() => tomar(v)}>
                <span className="resultado-nombre">{describir(v)}</span>
                <span className="resultado-meta">
                  {v.sku && `${v.sku} · `}
                  {cantidad(v.stock)} en stock
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
