import { useState } from 'react'
import { MAX_INT32, newKey, post } from '../api/operation'
import type { Buyer } from '../orders/order'

export type Deposit = { hero: Buyer, amount: number, key: string }

export function credit({ hero, amount, key }: Deposit) {
  return post('/api/v1/adventurers/' + encodeURIComponent(hero.id) + '/loot', {
    idempotency_key: key, gold_earned: amount
  }, 'Проверьте сумму лута.', body => {
    const balance = body.gold_pieces
    if (body.adventurer_id === hero.id && typeof balance === 'number' &&
        Number.isSafeInteger(balance) && balance >= 0) {
      return { kind: 'credited' as const, balance }
    }
  })
}

type Props = {
  hero: Buyer
  initialAmount?: number
  retry?: Deposit
  busy: boolean
  onSubmit: (deposit: Deposit) => void
}

export function Loot({ hero, initialAmount, retry, busy, onSubmit }: Props) {
  const [input, setInput] = useState(initialAmount?.toString() ?? '')
  const [edited, setEdited] = useState(false)
  const amount = Number(input)
  const limit = MAX_INT32 - hero.gold_pieces
  const valid = /^\d+$/.test(input) && Number.isSafeInteger(amount) && amount >= 1 && amount <= limit
  const error = !retry && edited && !valid
  const recipient = retry?.hero ?? hero

  return <form onSubmit={event => {
    event.preventDefault()
    if (busy) return
    if (retry) onSubmit(retry)
    else if (valid) onSubmit({ hero, amount, key: newKey() })
  }}>
    <div className="line"><b>{recipient.name}</b></div>
    <div className="quantity">
      <label htmlFor="loot-amount">Сумма лута (gp)</label>
      <input id="loot-amount" inputMode="numeric" autoComplete="off" placeholder="0"
        value={retry?.amount ?? input} disabled={busy || !!retry}
        aria-invalid={error} aria-describedby={error ? 'loot-error' : undefined}
        onChange={event => { setInput(event.target.value); setEdited(true) }} />
    </div>
    {error && <p id="loot-error" role="alert">
      {limit <= 0 ? 'Кошелёк полон.' : amount > limit ? 'Можно начислить до ' + limit + ' gp.' :
        'Введите целую сумму от 1 gp.'}
    </p>}
    {retry ? <p>Проверьте результат начисления для героя {recipient.name}.</p> :
      valid && <p className="total" aria-live="polite">Будет на счету
        <span className="tavern-coins">{hero.gold_pieces + amount}</span>
      </p>}
    <button type="submit" className="tavern-primary" disabled={busy || (!retry && !valid)}>
      {retry ? 'Повторить запрос' : 'Сдать лут'}
    </button>
  </form>
}
