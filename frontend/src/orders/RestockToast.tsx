import { formatRestockItems, type RestockEvent } from './restock'

type Props = {
  notice: RestockEvent
  onDismiss: () => void
}

export function RestockToast({ notice, onDismiss }: Props) {
  return (
    <aside className="restock-toast tavern-order" role="status" aria-live="polite" aria-label="Пополнение склада">
      <div>
        <strong>Прибыл обоз!</strong>
        <p>{formatRestockItems(notice.items)}</p>
      </div>
      <button type="button" className="tavern-dark" aria-label="Закрыть уведомление"
        onClick={onDismiss}>×</button>
    </aside>
  )
}
