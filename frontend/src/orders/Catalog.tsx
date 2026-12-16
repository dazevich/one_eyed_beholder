import { useState, type ReactNode } from 'react'
import type { Item } from './order'
import { formatCountdown, type RestockStatus } from './restock'

const categories: Record<string, string> = { potion: 'Зелье', scroll: 'Свиток', gear: 'Снаряжение' }

export function Gold({ amount }: { amount: number }) {
  return <strong className="tavern-coins" aria-label={amount + ' золотых'}>{amount}</strong>
}

export function ItemImage({ src }: { src?: string }) {
  const [failedSrc, setFailedSrc] = useState<string>()
  if (!src || failedSrc === src) return null
  return <img src={src} alt="" onError={() => setFailedSrc(src)} />
}

type Props = {
  items: Item[]
  selectedId?: string
  disabled: boolean
  stale: boolean
  showStaleNote: boolean
  operations?: ReactNode
  restock: RestockStatus | null
  remainingSec: number | null
  onSelect: (id: string, button: HTMLButtonElement) => void
}

export function Catalog({
  items, selectedId, disabled, stale, showStaleNote, operations, restock, remainingSec, onSelect
}: Props) {
  return <section className="catalog tavern-menu" aria-labelledby="catalog-title">
    <div className="catalog-heading">
      <h1 id="catalog-title" tabIndex={-1}>Меню таверны</h1>
      {operations}
    </div>
    <div className="goods">
      {items.map(product => <button key={product.id} type="button" className="product tavern-card"
        disabled={disabled}
        aria-pressed={product.id === selectedId}
        onClick={event => onSelect(product.id, event.currentTarget)}>
        <ItemImage src={product.image_url} />
        <b>{product.name}</b>
        <i>{categories[product.category] ?? product.category}</i>
        <span className="details"><Gold amount={product.price_gp} />
          <small>Осталось {product.stock}</small></span>
      </button>)}
    </div>
    {!items.length && <p>Склад пуст</p>}
    {restock?.enabled && (restock.full ?
      <p className="restock-timer" role="status"><b>Склад полон</b></p>
      : remainingSec !== null &&
      <p className="restock-timer" role="timer">
        <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor"
          strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
          <path d="M5 3h14M5 21h14M7 3v3c0 3 3 4 5 6s5 3 5 6v3M17 3v3c0 3-3 4-5 6s-5 3-5 6v3" />
          <path d="M10 18h4l-2-2z" fill="currentColor" />
        </svg>
        {remainingSec > 0
          ? <><span>Следующая поставка через</span> <b>{formatCountdown(remainingSec)}</b></>
          : 'Ожидается поставка…'}
      </p>
    )}
    {stale && showStaleNote && <p>Баланс и остатки могут быть устаревшими.</p>}
  </section>
}
