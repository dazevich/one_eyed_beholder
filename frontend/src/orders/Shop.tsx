import { useLayoutEffect, useRef, useState } from 'react'
import { Notice } from '../Notice'
import { estimate, newOrder, picture, purchase, type Buyer, type Item, type Order, type Result } from './order'
import './shop.css'

const categories = { potion: 'Зелье', scroll: 'Свиток', gear: 'Снаряжение' }

function Gold({ amount }: { amount: number }) {
  return <strong className="tavern-coins" aria-label={amount + ' золотых'}>{amount}</strong>
}

type Props = {
  hero?: Buyer
  items: Item[]
  refresh: () => Promise<boolean>
}

export function Shop({ hero, items, refresh }: Props) {
  const [itemId, choose] = useState('')
  const [input, setInput] = useState('1')
  const [outcome, setOutcome] = useState<{
    order: Order, result: Exclude<Result, { kind: 'rejected' }>
  }>()
  const [failure, setFailure] = useState<string>()
  const [busy, setBusy] = useState(false)
  useLayoutEffect(() => {
    const root = document.getElementById('root')!
    const loading = document.getElementById('loading')!
    if (!busy) return
    root.inert = true
    loading.hidden = false
    return () => {
      root.inert = false
      loading.hidden = true
    }
  }, [busy])
  const [stale, setStale] = useState(false)
  const lock = useRef(false)
  const panel = useRef<HTMLElement>(null)
  const lastCard = useRef<HTMLButtonElement | null>(null)
  const draft = items.find(item => item.id === itemId)
  const item = outcome?.order.item ?? draft
  const result = outcome?.result
  const quote = item && estimate(item.price_gp, input)
  const unresolved = result?.kind === 'unknown'
  const paid = result?.kind === 'paid'
  const retry = unresolved ? outcome?.order : undefined
  const buyer = retry?.hero ?? hero
  const [returning, setReturning] = useState(false)

  useLayoutEffect(() => {
    if (item && matchMedia('(max-width: 860px)').matches) {
      panel.current?.focus({ preventScroll: true })
      window.scrollTo(0, 0)
    }
  }, [item?.id, paid])

  function start(next = '') {
    setOutcome(undefined)
    setInput('1')
    setReturning(!next)
    choose(next)
    if (!next) requestAnimationFrame(() => {
      if (lastCard.current?.isConnected) lastCard.current.focus()
      else document.getElementById('catalog-title')?.focus()
    })
  }

  async function reload() {
    setBusy(true)
    setFailure(undefined)
    const updated = await refresh()
    setStale(!updated)
    if (!updated) setFailure('Не удалось обновить баланс и остатки.')
    setBusy(false)
  }

  async function send(order: Order) {
    if (lock.current) return
    lock.current = true
    setFailure(undefined)
    setBusy(true)
    try {
      const result = await purchase(order)
      if (result.kind === 'unknown') {
        setOutcome({ order, result })
        setFailure('Оплата могла пройти. Повторите исходный запрос, чтобы получить результат без повторного списания.')
        return
      }
      const updated = (result.kind === 'paid' || result.refresh) ? await refresh() : true
      setStale(!updated)
      setOutcome(result.kind === 'paid' ? { order, result } : undefined)
      if (!updated) {
        const message = result.kind === 'paid' ? 'Покупка оплачена. Чек сохранён.' : result.message
        setFailure(message + ' Не удалось обновить баланс и остатки.')
      } else if (result.kind === 'rejected') {
        setFailure(result.message)
      }
    } finally {
      lock.current = false
      setBusy(false)
    }
  }

  function dismiss() {
    setFailure(undefined)
    requestAnimationFrame(() => {
      const target = panel.current?.querySelector<HTMLButtonElement>('button.tavern-primary:enabled')
      if (target) target.focus({ preventScroll: true })
      else document.getElementById('catalog-title')?.focus()
    })
  }

  return <main className="shop" data-open={!!item} data-returning={returning}>
    {failure && !busy && <Notice
      title={retry ? 'Ответ не получен' : stale ? 'Данные не обновлены' : 'Покупка отклонена'}
      message={failure}
      onDismiss={dismiss}
      action={retry ? { label: 'Повторить запрос', run: () => send(retry) }
        : stale ? { label: 'Обновить данные', run: reload } : undefined}
    />}
    <section className="catalog tavern-menu" aria-labelledby="catalog-title">
      <h1 id="catalog-title" tabIndex={-1}>Меню таверны</h1>
      <div className="goods">
        {items.map(product => <button key={product.id} className="product tavern-card"
          disabled={!hero || busy || unresolved || stale}
          aria-pressed={product.id === item?.id}
          onClick={event => { lastCard.current = event.currentTarget; start(product.id) }}>
          {picture(product) && <img src={picture(product)} alt="" />}
          <b>{product.name}</b>
          <i>{categories[product.category]}</i>
          <span className="details"><Gold amount={product.price_gp} />
            <small>Осталось {product.stock}</small></span>
        </button>)}
      </div>
      {!items.length && <p>Склад пуст</p>}
      {stale && !item && <p>Баланс и остатки могут быть устаревшими.</p>}
      <button className="tavern-dark" disabled={busy || unresolved || (stale && !!item)} onClick={reload}>Обновить меню</button>
    </section>
    {item && <section className="checkout tavern-order" ref={panel} tabIndex={-1}
      aria-label="Покупка" aria-busy={busy} data-paid={paid}>
      <h2>{result?.kind === 'paid' ? 'Чек' : 'Покупка'}</h2>
      <div className="line">
        {picture(item) && <img src={picture(item)} alt="" />}
        <div><b>{item.name}</b>
          {outcome ? <p>{outcome.order.hero.name} · {outcome.order.quantity} шт.</p> :
            <p><Gold amount={item.price_gp} /> за шт. · Осталось {item.stock}</p>}
        </div>
      </div>
      {paid ? <div role="status">
        <p className="total">Оплачено <Gold amount={result.total} /></p>
        {!stale && !busy && hero && hero.id === outcome?.order.hero.id &&
          <p className="row">Баланс <Gold amount={hero.gold_pieces} /></p>}
      </div> : buyer && <form onSubmit={event => {
        event.preventDefault()
        if (quote && !busy && !stale) send(retry ?? newOrder(buyer, item, quote.quantity))
      }}>
        <div className="quantity">
          <label htmlFor="quantity">Количество</label>
          <div className="stepper">
            <button type="button" className="tavern-dark" aria-label="Уменьшить количество"
              disabled={busy || unresolved || !quote || quote.quantity <= 1}
              onClick={() => setInput(String(Number(input) - 1))}>−</button>
            <input id="quantity" inputMode="numeric" value={input} disabled={busy || unresolved}
              aria-invalid={!quote} aria-describedby={!quote ? 'quantity-error' : undefined}
              onChange={event => setInput(event.target.value)} />
            <button type="button" className="tavern-dark" aria-label="Увеличить количество" disabled={busy || unresolved}
              onClick={() => setInput(String((quote?.quantity ?? 0) + 1))}>+</button>
          </div>
        </div>
        {!quote ? <p id="quantity-error" role="alert">Введите целое количество от 1.</p> :
          <div aria-live="polite">
            <p className="row">Сумма <Gold amount={quote.base} /></p>
            <p className="row">{quote.discount ? 'Скидка' : 'Скидка от 3 шт.'} <b>10%</b></p>
            <p className="total">К оплате <Gold amount={quote.total} /></p>
            {buyer.gold_pieces >= quote.total ?
              <p className="row">Останется <Gold amount={buyer.gold_pieces - quote.total} /></p> :
              <p className="row">Не хватает <Gold amount={quote.total - buyer.gold_pieces} /></p>}
          </div>}
        <button className="tavern-primary" disabled={!quote || busy || stale}>
          {retry ? 'Повторить запрос' : 'Подтвердить покупку'}
        </button>
      </form>}
      {stale && <>
        <p>Баланс и остатки могут быть устаревшими.</p>
        <button className="tavern-primary" onClick={reload}>Обновить данные</button>
      </>}
      {!unresolved && !stale && <button className="tavern-dark" disabled={busy}
        onClick={() => start()}>К меню</button>}
    </section>}
  </main>
}
