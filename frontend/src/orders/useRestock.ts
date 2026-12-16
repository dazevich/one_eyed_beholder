import { useCallback, useEffect, useRef, useState } from 'react'
import { fetchRestockStatus, type RestockEvent, type RestockStatus } from './restock'

type Options = {
  busy: boolean
  refresh: () => Promise<boolean>
  onRefreshFailed: () => void
}

export function useRestock({ busy, refresh, onRefreshFailed }: Options) {
  const [restock, setRestock] = useState<RestockStatus | null>(null)
  const [remainingSec, setRemainingSec] = useState<number | null>(null)
  const [restockNotice, setRestockNotice] = useState<RestockEvent | null>(null)

  const busyRef = useRef(busy)
  const refreshRef = useRef(refresh)
  const onRefreshFailedRef = useRef(onRefreshFailed)
  busyRef.current = busy
  refreshRef.current = refresh
  onRefreshFailedRef.current = onRefreshFailed

  useEffect(() => {
    const controller = new AbortController()
    let retryTimer = 0

    const init = async () => {
      const status = await fetchRestockStatus(controller.signal)
      if (controller.signal.aborted) return
      if (!status) {
        retryTimer = window.setTimeout(init, 5000)
        return
      }
      if (status.enabled) setRestock(status)
    }

    init()
    return () => {
      controller.abort()
      window.clearTimeout(retryTimer)
    }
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

    const controller = new AbortController()
    let pollTimer = 0
    const schedulePoll = (delayMs: number) => {
      pollTimer = window.setTimeout(async () => {
        if (controller.signal.aborted) return
        if (busyRef.current) {
          schedulePoll(1000)
          return
        }
        const next = await fetchRestockStatus(controller.signal)
        if (controller.signal.aborted) return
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
          if (busyRef.current) {
            schedulePoll(1000)
            return
          }
          const updated = await refreshRef.current()
          if (controller.signal.aborted) return
          if (updated) {
            setRestockNotice(last)
          } else {
            onRefreshFailedRef.current()
          }
        }
        setRestock(next)
      }, delayMs)
    }

    schedulePoll(Math.max(400, targetMs - Date.now() + 400))

    return () => {
      controller.abort()
      window.clearInterval(tickId)
      window.clearTimeout(pollTimer)
    }
  }, [restock])

  useEffect(() => {
    if (!restockNotice) return
    const timer = window.setTimeout(() => setRestockNotice(null), 8000)
    return () => window.clearTimeout(timer)
  }, [restockNotice])

  const dismissRestockNotice = useCallback(() => setRestockNotice(null), [])
  const markNotFull = useCallback(() => {
    setRestock(current => current?.full ? { ...current, full: false } : current)
  }, [])

  return { restock, remainingSec, restockNotice, dismissRestockNotice, markNotFull }
}
