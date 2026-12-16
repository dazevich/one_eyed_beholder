import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { Notice } from '../Notice'
import { estimate, newOrder, picture, purchase, type Buyer, type Item, type Order, type Result } from './order'
import { fetchRestockStatus, formatCountdown, formatRestockItems, type RestockEvent, type RestockStatus } from './restock'
import { Loot, credit, type Deposit } from '../loot/Loot'
import './shop.css'

const categories = { potion: 'Зелье', scroll: 'Свиток', gear: 'Снаряжение' }

function Gold({ amount }: { amount: number }) {
  return <strong className="tavern-coins" aria-label={amount + ' золотых'}>{amount}</strong>
}

type Props = {
  hero?: Buyer
  items: Item[]
  updateBalance: (id: string, balance: number) => void
  refresh: () => Promise<boolean>
}

export function Shop({ hero, items, refresh, updateBalance }: Props) {
  const [loot, setLoot] = useState<{ purchase?: { heroId: string, amount?: number } }>()
  const [pending, setPending] = useState<Deposit>()
  const [credited, setCredited] = useState<{ deposit: Deposit, balance: number }>()
  const [itemId, choose] = useState('')
  const [input, setInput] = useState('1')
  const [outcome, setOutcome] = useState<{
    order: Order, result: Exclude<Result, { kind: 'rejected' }>
  }>()
  const [failure, setFailure] = useState<{ message: string, lootHeroId?: string }>()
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
  const unresolved = result?.kind === 'unknown' || !!pending
  const paid = result?.kind === 'paid'
  const retry = result?.kind === 'unknown' ? outcome?.order : undefined
  const buyer = retry?.hero ?? hero
  const [returning, setReturning] = useState(false)
  const [restock, setRestock] = useState<RestockStatus | null>(null)
  const [remainingSec, setRemainingSec] = useState<number | null>(null)
  const [restockNotice, setRestockNotice] = useState<RestockEvent | null>(null)
  const busyRef = useRef(false)
  const refreshRef = useRef(refresh)
  busyRef.current = busy || unresolved
  refreshRef.current = refresh

  useEffect(() => {
    const controller = new AbortController()
    fetchRestockStatus(controller.signal).then(status => {
      if (controller.signal.aborted || !status?.enabled) return
      setRestock(status)
    })
    return () => controller.abort()
  }, [])

  useEffect(() => {
    if (!restock?.enabled || !restock.next_restock_at) {
      setRemainingSec(null)
      return
    }
    const targetMs = Date.parse(restock.next_restock_at)
    if (Number.isNaN(targetMs)) {
      setRemainingSec(null)
      return
    }

    const updateRemaining = () => {
      setRemainingSec(Math.max(0, Math.ceil((targetMs - Date.now()) / 1000)))
    }
    let tickId: number | undefined
    if (!restock.full) {
      updateRemaining()
      tickId = window.setInterval(updateRemaining, 1000)
    } else {
      setRemainingSec(null)
    }

    let cancelled = false
    let pollTimer = 0
    const schedulePoll = (delayMs: number) => {
      pollTimer = window.setTimeout(async () => {
        if (cancelled) return
        if (busyRef.current) {
          schedulePoll(1000)
          return
        }
        const next = await fetchRestockStatus()
        if (cancelled) return
        if (!next || !next.enabled) {
          schedulePoll(3000)
          return
        }
        if (next.next_restock_at === restock.next_restock_at) {
          schedulePoll(1500)
          return
        }
        const last = next.last_restock
        if (last && last.at !== restock.last_restock?.at && last.items.length > 0) {
          await refreshRef.current()
          if (cancelled) return
          setRestockNotice(last)
        }
        setRestock(next)
      }, delayMs)
    }

    schedulePoll(Math.max(400, targetMs - Date.now() + 400))

    return () => {
      cancelled = true
      window.clearInterval(tickId)
      window.clearTimeout(pollTimer)
    }
  }, [restock])

  useEffect(() => {
    if (!restockNotice) return
    const timer = window.setTimeout(() => setRestockNotice(null), 8000)
    return () => window.clearTimeout(timer)
  }, [restockNotice])

  useLayoutEffect(() => {
    if (loot || item) {
      panel.current?.focus({ preventScroll: true })
      panel.current?.scrollTo(0, 0)
    }
  }, [item?.id, paid, loot, credited])

  function start(next = '') {
    setLoot(undefined)
    setCredited(undefined)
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
    if (!updated) setFailure({ message: 'Не удалось обновить баланс и остатки.' })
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
        setFailure({ message: 'Оплата могла пройти. Повторите исходный запрос, чтобы получить результат без повторного списания.' })
        return
      }
      if (result.kind === 'paid') {
        setRestock(current => current?.full ? { ...current, full: false } : current)
      }
      const updated = (result.kind === 'paid' || result.refresh) ? await refresh() : true
      setStale(!updated)
      setOutcome(result.kind === 'paid' ? { order, result } : undefined)
      if (!updated) {
        const message = result.kind === 'paid' ? 'Покупка оплачена. Чек сохранён.' : result.message
        setFailure({ message: message + ' Не удалось обновить баланс и остатки.' })
      } else if (result.kind === 'rejected') {
        setFailure({
          message: result.message,
          lootHeroId: result.code === 'not_enough_gold' ? order.hero.id : undefined
        })
      }
    } finally {
      lock.current = false
      setBusy(false)
    }
  }

  async function submitLoot(deposit: Deposit) {
    if (lock.current) return
    lock.current = true
    setBusy(true)
    setFailure(undefined)
    try {
      const result = await credit(deposit)
      if (result.kind === 'unknown') {
        setPending(deposit)
        setFailure({ message: 'Золото могло поступить на счёт. Повторите запрос, чтобы проверить результат без повторного начисления.' })
        return
      }
      setPending(undefined)
      if (result.kind === 'credited') {
        updateBalance(deposit.hero.id, result.balance)
        if (draft && loot?.purchase?.heroId === deposit.hero.id && hero?.id === deposit.hero.id) {
          showPurchase()
        } else {
          setCredited({ deposit, balance: result.balance })
        }
      } else {
        setFailure({ message: result.message })
        if (result.refresh && await refresh()) start()
      }
    } finally {
      lock.current = false
      setBusy(false)
    }
  }

  function acceptLoot(buyer: Buyer) {
    const missing = quote ? quote.total - buyer.gold_pieces : 0
    setFailure(undefined)
    setLoot({ purchase: { heroId: buyer.id, amount: missing > 0 ? missing : undefined } })
  }

  function showPurchase() {
    setLoot(undefined)
    setCredited(undefined)
  }

  function dismiss() {
    setFailure(undefined)
    requestAnimationFrame(() => {
      const target = panel.current?.querySelector<HTMLButtonElement>('button.tavern-primary:enabled')
      if (target) target.focus({ preventScroll: true })
      else document.getElementById('catalog-title')?.focus()
    })
  }

  const blocked = busy || unresolved || stale
  const operations = <div className="operations" role="group" aria-label="Операция">
    <button className={loot ? 'tavern-dark' : 'tavern-light'} aria-pressed={!loot}
      disabled={blocked || !hero} onClick={showPurchase}>Покупка</button>
    <button className={loot ? 'tavern-light' : 'tavern-dark'} aria-pressed={!!loot}
      disabled={blocked || !hero} onClick={() => { if (!loot) setLoot({}) }}>Приём лута</button>
  </div>

  return <main className="shop" data-open={!!loot || !!item} data-returning={returning}>
    {failure && !busy && <Notice
      title={unresolved ? 'Ответ не получен' : stale ? 'Данные не обновлены'
        : loot ? 'Лут не принят' : 'Покупка отклонена'}
      message={failure.message}
      onDismiss={dismiss}
      action={pending ? { label: 'Повторить запрос', run: () => submitLoot(pending) }
        : retry ? { label: 'Повторить запрос', run: () => send(retry) }
        : stale ? { label: 'Обновить данные', run: reload }
        : hero && failure.lootHeroId === hero.id
          ? { label: 'Принять лут', run: () => acceptLoot(hero) }
          : undefined}
    />}
    {(loot || item) && operations}
    <section className="catalog tavern-menu" aria-labelledby="catalog-title">
      <div className="catalog-heading">
        <h1 id="catalog-title" tabIndex={-1}>Меню таверны</h1>
        {operations}
      </div>
      <div className="goods">
        {items.map(product => <button key={product.id} className="product tavern-card"
          disabled={!hero || blocked}
          aria-pressed={!loot && product.id === item?.id}
          onClick={event => { lastCard.current = event.currentTarget; start(product.id) }}>
          {picture(product) && <img src={picture(product)} alt="" />}
          <b>{product.name}</b>
          <i>{categories[product.category]}</i>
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
      {stale && !item && <p>Баланс и остатки могут быть устаревшими.</p>}
    </section>
    {loot && hero && <section className="checkout tavern-order" ref={panel} tabIndex={-1}
      aria-label="Приём лута" aria-busy={busy} data-paid={!!credited}>
      <h2>{credited ? 'Лут принят' : 'Приём лута'}</h2>
      {credited ? <>
        <div role="status">
          <div className="line"><b>{credited.deposit.hero.name}</b></div>
          <p className="row">Начислено <Gold amount={credited.deposit.amount} /></p>
          <p className="total">Баланс <Gold amount={credited.balance} /></p>
        </div>
        <button className="tavern-primary" onClick={() => { setLoot({}); setCredited(undefined) }}>Сдать ещё</button>
      </> : <Loot key={hero.id} hero={hero} retry={pending} busy={busy} onSubmit={submitLoot}
        initialAmount={loot.purchase?.heroId === hero.id ? loot.purchase.amount : undefined} />}
      {!pending && (draft && !paid
        ? <button className="tavern-dark" disabled={busy} onClick={showPurchase}>Вернуться к покупке</button>
        : <button className="tavern-dark" disabled={busy} onClick={() => start()}>К меню</button>)}
    </section>}
    {!loot && item && <section className="checkout tavern-order" ref={panel} tabIndex={-1}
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
    {restockNotice && (
      <aside className="restock-toast tavern-order" role="status" aria-live="polite" aria-label="Пополнение склада">
        <div>
          <strong>Прибыл обоз!</strong>
          <p>{formatRestockItems(restockNotice.items)}</p>
        </div>
        <button type="button" className="tavern-dark" aria-label="Закрыть уведомление"
          onClick={() => setRestockNotice(null)}>×</button>
      </aside>
    )}
  </main>
}
