export type RestockedItem = {
  item_id: string
  name: string
  added: number
  stock: number
}

export type RestockEvent = {
  id: number
  at: string
  items: RestockedItem[]
}

export type RestockStatus = {
  enabled: boolean
  interval_sec: number
  next_restock_at?: string
  full: boolean
  last_restock?: RestockEvent
}

export async function fetchRestockStatus(signal?: AbortSignal): Promise<RestockStatus | null> {
  try {
    const timeout = AbortSignal.timeout(10000)
    const response = await fetch('/api/v1/restock', {
      signal: signal ? AbortSignal.any([signal, timeout]) : timeout
    })
    if (!response.ok) return null
    const data: unknown = await response.json()
    if (!data || typeof data !== 'object' || Array.isArray(data)) return null
    const record = data as Record<string, unknown>
    if (typeof record.enabled !== 'boolean') return null
    const last = record.last_restock
    const validLast = last && typeof last === 'object' && !Array.isArray(last) &&
      typeof (last as Record<string, unknown>).at === 'string' &&
      Array.isArray((last as Record<string, unknown>).items)
      ? (last as RestockEvent)
      : undefined
    return {
      enabled: record.enabled,
      interval_sec: typeof record.interval_sec === 'number' ? record.interval_sec : 0,
      next_restock_at: typeof record.next_restock_at === 'string' ? record.next_restock_at : undefined,
      full: Boolean(record.full),
      last_restock: validLast
    }
  } catch {
    return null
  }
}

export function formatCountdown(seconds: number): string {
  const clamped = Math.max(0, Math.floor(seconds))
  const mins = Math.floor(clamped / 60)
  const secs = clamped % 60
  return String(mins).padStart(2, '0') + ':' + String(secs).padStart(2, '0')
}

export function formatRestockItems(items: RestockedItem[]): string {
  return items.map(item => `${item.name} +${item.added}`).join(', ')
}
