import { flushSync } from 'react-dom'
import { createRoot } from 'react-dom/client'
import './assets/tavern.css'
import './menu.css'
import coins from './assets/icons/coins.webp'
import tavern from './assets/backgrounds/tavern.webp'
import header from './assets/ui/header.webp'
import paper from './assets/ui/menu.webp'
import card from './assets/ui/card.webp'
import door from './assets/backgrounds/door.webp'
import eye from './assets/icons/eye.webp'
import light from './assets/ui/light.webp'
import dark from './assets/ui/dark.webp'
import bookmark from './assets/ui/bookmark.webp'
import orderPaper from './assets/ui/order.webp'
import primary from './assets/ui/primary.webp'
import { Menu, type Data, type Hero } from './App'
import { ErrorBoundary } from './ErrorBoundary'
import { Notice } from './Notice'
import type { Item } from './orders/order'
import { beginAppLoad, endAppLoad, getRootContainer } from './overlay'
import { enableSound, enterTavern } from './sound'

function chooseSound() {
  const choice = document.getElementById('sound-choice')!
  return new Promise<void>(resolve => {
    function choose(enabled: boolean) {
      choice.remove()
      resolve(enabled ? enableSound() : undefined)
    }
    document.getElementById('sound-on')!.onclick = () => choose(true)
    document.getElementById('sound-off')!.onclick = () => choose(false)
  })
}

class UnauthorizedError extends Error {}

const root = createRoot(getRootContainer())

async function getList<T>(path: string): Promise<T[]> {
  const response = await fetch('/api/v1/' + path, { signal: AbortSignal.timeout(15000) })
  if (response.status === 401) throw new UnauthorizedError(path)
  if (!response.ok) throw new Error(path)
  const list: unknown = await response.json()
  if (!Array.isArray(list)) throw new Error(path)
  return list as T[]
}

async function decode(src: string) {
  const image = new Image()
  image.src = src
  await image.decode()
}

async function entranceDelay() {
  await Promise.allSettled([decode(door), decode(eye)])
  await new Promise(resolve => requestAnimationFrame(() => setTimeout(resolve, 500)))
}

async function fetchData(): Promise<Data> {
  const [heroes, items] = await Promise.all([getList<Hero>('adventurers'), getList<Item>('menu')])
  return { heroes, items: items.filter(item => item.stock > 0) }
}

async function load(initial = false) {
  if (!initial) flushSync(() => root.render(null))
  beginAppLoad()
  const minimum = initial ? Promise.all([entranceDelay(), chooseSound()]) : Promise.resolve()
  const bg = decode(tavern).catch(() => {})
  let outcome: { ok: true, data: Data } | { ok: false, unauthorized: boolean }
  try {
    const data = await fetchData()
    outcome = { ok: true, data }
  } catch (err) {
    outcome = { ok: false, unauthorized: err instanceof UnauthorizedError }
  }
  await bg
  if (outcome.ok && initial) {
    await Promise.allSettled([header, paper, card, coins, orderPaper, primary, light, dark, bookmark,
      ...outcome.data.items.map(item => item.image_url).filter((src): src is string => Boolean(src))
    ].map(decode))
  }
  await minimum
  if (outcome.ok) {
    flushSync(() => root.render(
      <ErrorBoundary><Menu initial={outcome.data} ready={false} fetchData={fetchData} /></ErrorBoundary>
    ))
    enterTavern()
    await endAppLoad(initial)
    root.render(
      <ErrorBoundary><Menu initial={outcome.data} ready={true} fetchData={fetchData} /></ErrorBoundary>
    )
  } else {
    await endAppLoad(false)
    root.render(
      <ErrorBoundary>
        {outcome.unauthorized
          ? <Notice title="Требуется вход" message="Сессия истекла. Обновите страницу, чтобы войти заново."
              action={{ label: 'Войти снова', run: () => window.location.reload() }} />
          : <Notice title="Таверна недоступна" message="Не удалось загрузить данные. Проверьте соединение и попробуйте ещё раз."
              action={{ label: 'Повторить', run: () => load() }} />}
      </ErrorBoundary>
    )
  }
}

load(true)
