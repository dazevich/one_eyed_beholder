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
    const response = await fetch('/api/v1/restock', {
      signal: signal ?? AbortSignal.timeout(10000)
    })
    if (!response.ok) return null
    const data = await response.json()
    if (!data || typeof data.enabled !== 'boolean') return null
    return data as RestockStatus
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
