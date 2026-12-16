export type Item = {
  id: string
  name: string
  category: 'potion' | 'scroll' | 'gear'
  price_gp: number
  stock: number
}

export type Buyer = { id: string, name: string, gold_pieces: number }

export type Order = {
  hero: Buyer
  item: Item
  quantity: number
  key: string
}

export function newOrder(hero: Buyer, item: Item, quantity: number): Order {
  // getRandomValues is also available on local HTTP development hosts.
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  const key = Array.from(bytes, n => n.toString(16).padStart(2, '0')).join('')
  return { hero, item, quantity, key }
}

const images = import.meta.glob<string>('../assets/items/*.webp', {
  eager: true, import: 'default'
})
const icons: Record<string, string> = {
  'potion-1': 'healing-potion', 'scroll-1': 'fire-scroll',
  'gear-1': 'torch', 'gear-2': 'rope', 'gear-3': 'lantern'
}
export function picture(item: Item) {
  return images['../assets/items/' + icons[item.id] + '.webp']
}

export function estimate(price: number, input: string) {
  const quantity = Number(input)
  const base = price * quantity
  if (!/^\d+$/.test(input) || quantity < 1 || !Number.isSafeInteger(quantity) ||
      !Number.isSafeInteger(base)) return null
  const discount = quantity >= 3
  return { quantity, base, discount, total: discount ? base - Math.floor(base / 10) : base }
}

const errors = {
  cannot_read_magic: 'Только волшебник может купить свиток.',
  not_enough_gold: 'У героя недостаточно золота.',
  out_of_stock: 'На складе не хватает товара.',
  item_not_found: 'Такого товара больше нет в меню.',
  adventurer_not_found: 'Герой больше недоступен.',
  invalid_request: 'Проверьте данные заказа.',
  idempotency_conflict: 'Этим ключом уже подтверждена другая операция.'
}

export type Result =
  | { kind: 'paid', total: number }
  | { kind: 'rejected', message: string, refresh: boolean }
  | { kind: 'unknown' }

export async function purchase(order: Order): Promise<Result> {
  try {
    const response = await fetch('/api/v1/orders', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      signal: AbortSignal.timeout(15000),
      body: JSON.stringify({
        idempotency_key: order.key,
        adventurer_id: order.hero.id,
        item_id: order.item.id,
        quantity: order.quantity
      })
    })
    const body = await response.json()
    if (response.ok && body.status === 'paid' && Number.isSafeInteger(body.total_gp) && body.total_gp >= 0) {
      return { kind: 'paid', total: body.total_gp }
    }
    const code = body.code as keyof typeof errors
    if (response.status >= 400 && response.status < 500 && Object.hasOwn(errors, code)) {
      return { kind: 'rejected', message: errors[code],
        refresh: ['out_of_stock', 'item_not_found', 'adventurer_not_found', 'not_enough_gold'].includes(code) }
    }
  } catch {
    // A timeout or unreadable response can follow a committed payment.
  }
  return { kind: 'unknown' }
}
