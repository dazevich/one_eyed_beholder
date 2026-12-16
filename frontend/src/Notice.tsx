import { useLayoutEffect, useRef } from 'react'
import eye from './assets/icons/eye.webp'

type Props = {
  title: string
  message: string
  onDismiss?: () => void
  action?: { label: string, run: () => void }
}

export function Notice({ title, message, action, onDismiss }: Props) {
  const ref = useRef<HTMLDialogElement>(null)
  useLayoutEffect(() => {
    const dialog = ref.current!
    dialog.showModal()
    return () => dialog.close()
  }, [])

  return <dialog ref={ref} className="notice tavern-order"
    aria-labelledby="notice-title" aria-describedby="notice-message"
    onCancel={event => { event.preventDefault(); onDismiss?.() }}>
    <img src={eye} width="60" height="60" alt="" />
    <h2 id="notice-title">{title}</h2>
    <p id="notice-message">{message}</p>
    {action && <button type="button" className="tavern-primary" onClick={action.run}>{action.label}</button>}
    {onDismiss && <button type="button" className={action ? 'tavern-dark' : 'tavern-primary'}
      onClick={onDismiss}>{action ? 'Закрыть' : 'Понятно'}</button>}
  </dialog>
}
