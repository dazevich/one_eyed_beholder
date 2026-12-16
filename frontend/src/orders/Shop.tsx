import { useCallback, useLayoutEffect, useRef, useState } from 'react'
import { Notice } from '../Notice'
import { acquireBusyOverlay } from '../overlay'
import { Catalog, Gold, ItemImage } from './Catalog'
import { RestockToast } from './RestockToast'
import { estimate, newOrder, purchase, type Buyer, type Item, type Order, type Result } from './order'
import { useRestock } from './useRestock'
import { Loot, credit, type Deposit } from '../loot/Loot'
import { playResult } from '../sound'
import './shop.css'

type FailureNotice = {
  title: string
  message: string
  lootHeroId?: string
  unauthorized?: boolean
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
    order: Order, result: Extract<Result, { kind: 'paid' | 'unknown' }>
  }>()
  const [failure, setFailure] = useState<FailureNotice>()
  const [busy, setBusy] = useState(false)
  const [stale, setStale] = useState(false)
  const [returning, setReturning] = useState(false)

  useLayoutEffect(() => {
    if (!busy) return
    return acquireBusyOverlay()
  }, [busy])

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
  const open = !!loot || !!item

  const handleRestockRefreshFailed = useCallback(() => setStale(true), [])
  const { restock, remainingSec, restockNotice, dismissRestockNotice, markNotFull } = useRestock({
    busy: busy || unresolved,
    refresh,
    onRefreshFailed: handleRestockRefreshFailed
  })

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
    if (lock.current) return
    lock.current = true
    setBusy(true)
    setFailure(undefined)
    try {
      const updated = await refresh()
      setStale(!updated)
      if (!updated) {
        setFailure({ title: 'Данные не обновлены', message: 'Не удалось обновить баланс и остатки.' })
      }
    } finally {
      lock.current = false
      setBusy(false)
    }
  }

  async function send(order: Order) {
    if (lock.current) return
    lock.current = true
    setFailure(undefined)
    setBusy(true)
    try {
      const result = await purchase(order)
      if (result.kind === 'unauthorized') {
        setFailure({
          title: 'Требуется вход',
          message: 'Сессия истекла. Обновите страницу, чтобы войти заново.',
          unauthorized: true
        })
        return
      }
      if (result.kind === 'unknown') {
        setOutcome({ order, result })
        setFailure({
          title: 'Ответ не получен',
          message: 'Оплата могла пройти. Повторите исходный запрос, чтобы получить результат без повторного списания.'
        })
        return
      }
      if (result.kind === 'paid') {
        markNotFull()
      }
      const updated = (result.kind === 'paid' || result.refresh) ? await refresh() : true
      setStale(!updated)
      playResult(result.kind)
      setOutcome(result.kind === 'paid' ? { order, result } : undefined)
      if (!updated) {
        const message = result.kind === 'paid' ? 'Покупка оплачена. Чек сохранён.' : result.message
        setFailure({
          title: 'Данные не обновлены',
          message: message + ' Не удалось обновить баланс и остатки.'
        })
      } else if (result.kind === 'rejected') {
        setFailure({
          title: 'Покупка отклонена',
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
      if (result.kind === 'unauthorized') {
        setFailure({
          title: 'Требуется вход',
          message: 'Сессия истекла. Обновите страницу, чтобы войти заново.',
          unauthorized: true
        })
        return
      }
      if (result.kind === 'unknown') {
        setPending(deposit)
        setFailure({
          title: 'Ответ не получен',
          message: 'Золото могло поступить на счёт. Повторите запрос, чтобы проверить результат без повторного начисления.'
        })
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
        playResult('rejected')
        setFailure({ title: 'Лут не принят', message: result.message })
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
    <button type="button" className={loot ? 'tavern-dark' : 'tavern-light'} aria-pressed={!loot}
      disabled={blocked || !hero} onClick={showPurchase}>Покупка</button>
    <button type="button" className={loot ? 'tavern-light' : 'tavern-dark'} aria-pressed={!!loot}
      disabled={blocked || !hero} onClick={() => { if (!loot) setLoot({}) }}>Приём лута</button>
  </div>

  const noticeAction = failure?.unauthorized
    ? { label: 'Войти снова', run: () => window.location.reload() }
    : pending ? { label: 'Повторить запрос', run: () => submitLoot(pending) }
    : retry ? { label: 'Повторить запрос', run: () => send(retry) }
    : stale ? { label: 'Обновить данные', run: reload }
    : hero && failure?.lootHeroId === hero.id
      ? { label: 'Принять лут', run: () => acceptLoot(hero) }
      : undefined

  return <main className="shop" data-open={open} data-returning={returning}>
    {failure && !busy && <Notice
      title={failure.title}
      message={failure.message}
      onDismiss={dismiss}
      action={noticeAction}
    />}
    {open && operations}
    <Catalog
      items={items}
      selectedId={!loot ? item?.id : undefined}
      disabled={!hero || blocked}
      stale={stale}
      showStaleNote={!item}
      operations={!open ? operations : undefined}
      restock={restock}
      remainingSec={remainingSec}
      onSelect={(id, button) => { lastCard.current = button; start(id) }}
    />
    {loot && hero && <section className="checkout tavern-order" ref={panel} tabIndex={-1}
      aria-label="Приём лута" aria-busy={busy} data-paid={!!credited}>
      <h2>{credited ? 'Лут принят' : 'Приём лута'}</h2>
      {credited ? <>
        <div role="status">
          <div className="line"><b>{credited.deposit.hero.name}</b></div>
          <p className="row">Начислено <Gold amount={credited.deposit.amount} /></p>
          <p className="total">Баланс <Gold amount={credited.balance} /></p>
        </div>
        <button type="button" className="tavern-primary"
          onClick={() => { setLoot({}); setCredited(undefined) }}>Сдать ещё</button>
      </> : <Loot key={hero.id} hero={hero} retry={pending} busy={busy} onSubmit={submitLoot}
        initialAmount={loot.purchase?.heroId === hero.id ? loot.purchase.amount : undefined} />}
      {!pending && (draft && !paid
        ? <button type="button" className="tavern-dark" disabled={busy} onClick={showPurchase}>Вернуться к покупке</button>
        : <button type="button" className="tavern-dark" disabled={busy} onClick={() => start()}>К меню</button>)}
    </section>}
    {!loot && item && <section className="checkout tavern-order" ref={panel} tabIndex={-1}
      aria-label="Покупка" aria-busy={busy} data-paid={paid}>
      <h2>{result?.kind === 'paid' ? 'Чек' : 'Покупка'}</h2>
      <div className="line">
        <ItemImage src={item.image_url} />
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
        <button type="submit" className="tavern-primary" disabled={!quote || busy || stale}>
          {retry ? 'Повторить запрос' : 'Подтвердить покупку'}
        </button>
      </form>}
      {stale && <>
        <p>Баланс и остатки могут быть устаревшими.</p>
        <button type="button" className="tavern-primary" onClick={reload}>Обновить данные</button>
      </>}
      {!unresolved && !stale && <button type="button" className="tavern-dark" disabled={busy}
        onClick={() => start()}>К меню</button>}
    </section>}
    {restockNotice && <RestockToast notice={restockNotice} onDismiss={dismissRestockNotice} />}
  </main>
}
