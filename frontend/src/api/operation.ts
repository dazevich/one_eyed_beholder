export const MAX_INT32 = 2_147_483_647

export function newKey() {
  // getRandomValues is also available on local HTTP development hosts.
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  return Array.from(bytes, n => n.toString(16).padStart(2, '0')).join('')
}

const errors = {
  cannot_read_magic: 'Только волшебник может купить свиток.',
  not_enough_gold: 'У героя недостаточно золота.',
  out_of_stock: 'На складе не хватает товара.',
  item_not_found: 'Такого товара больше нет в меню.',
  adventurer_not_found: 'Герой больше недоступен.',
  idempotency_conflict: 'Этим ключом уже подтверждена другая операция.'
}

export type Failure =
  | { kind: 'rejected', code: keyof typeof errors | 'invalid_request', message: string, refresh: boolean }
  | { kind: 'unauthorized' }
  | { kind: 'unknown' }

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
}

export async function post<T>(path: string, data: object, invalid: string,
  parse: (body: Record<string, unknown>) => T | undefined): Promise<T | Failure> {
  try {
    const response = await fetch(path, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      signal: AbortSignal.timeout(15000),
      body: JSON.stringify(data)
    })
    if (response.status === 401) return { kind: 'unauthorized' }
    const body: unknown = await response.json()
    if (!isRecord(body)) return { kind: 'unknown' }
    if (response.ok) {
      const result = parse(body)
      if (result !== undefined) return result
    } else if (response.status >= 400 && response.status < 500) {
      const code = body.code
      if (code === 'unauthorized') return { kind: 'unauthorized' }
      if (code === 'invalid_request') return { kind: 'rejected', code, message: invalid, refresh: false }
      if (typeof code === 'string' && Object.hasOwn(errors, code)) {
        return { kind: 'rejected', code: code as keyof typeof errors, message: errors[code as keyof typeof errors],
          refresh: ['out_of_stock', 'item_not_found', 'adventurer_not_found', 'not_enough_gold'].includes(code) }
      }
    }
  } catch {
    // A timeout or unreadable response can follow a committed operation.
  }
  return { kind: 'unknown' }
}
