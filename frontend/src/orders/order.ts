import { newKey, post, type Failure } from '../api/operation'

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
  const key = newKey()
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

export type Result =
  | { kind: 'paid', total: number }
  | Failure

export async function purchase(order: Order): Promise<Result> {
  return post('/api/v1/orders', {
    idempotency_key: order.key,
    adventurer_id: order.hero.id,
    item_id: order.item.id,
    quantity: order.quantity
  }, 'Проверьте данные заказа.', body => {
    if (body.status === 'paid' && typeof body.total_gp === 'number' && Number.isSafeInteger(body.total_gp) && body.total_gp >= 0) {
      return { kind: 'paid' as const, total: body.total_gp }
    }
  })
}
