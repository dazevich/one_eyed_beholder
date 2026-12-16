import { useLayoutEffect, useRef, useState } from 'react'
import { flushSync } from 'react-dom'
import { createRoot } from 'react-dom/client'
import './assets/tavern.css'
import './menu.css'
import coins from './assets/icons/coins.webp'
import tavern from './assets/backgrounds/tavern.jpg'
import header from './assets/ui/header.webp'
import paper from './assets/ui/menu.webp'
import card from './assets/ui/card.webp'
import door from './assets/backgrounds/door.webp'
import eye from './assets/icons/eye.webp'
import defaultPortrait from './assets/default-portrait.webp'
import light from './assets/ui/light.webp'
import dark from './assets/ui/dark.webp'
import bookmark from './assets/ui/bookmark.webp'
import { Notice } from './Notice'
import { Shop } from './orders/Shop'
import { picture, type Item } from './orders/order'
import orderPaper from './assets/ui/order.webp'
import primary from './assets/ui/primary.webp'

const classes = { fighter: 'Воин', wizard: 'Волшебник', rogue: 'Плут' }
type Hero = { id: string, name: string, character_class: keyof typeof classes, gold_pieces: number, portrait_url?: string }
type Data = { heroes: Hero[], items: Item[] }

function Portrait({ hero, size }: { hero: Hero, size?: number }) {
  return <img width={size} height={size} src={hero.portrait_url || defaultPortrait} alt=""
    onError={({ currentTarget }) => {
      if (currentTarget.getAttribute('src') !== defaultPortrait) currentTarget.src = defaultPortrait
    }} />
}

function HeroPicker({ heroes, current, onPick, onCancel }: {
  heroes: Hero[]
  current?: Hero
  onPick: (id: string) => void
  onCancel: () => void
}) {
  return <main className="picker tavern-menu" aria-labelledby="picker-title"
               onKeyDown={event => { if (event.key === 'Escape' && current) onCancel() }}>
    <h1 className="tavern-header" id="picker-title">
      <img src={eye} alt="" />Выберите героя
    </h1>
    <div className="roster">
      {heroes.map(hero => <button key={hero.id} type="button" className="hero tavern-card"
        aria-pressed={hero.id === current?.id} onClick={() => onPick(hero.id)}>
        <Portrait hero={hero} />
        <span><b>{hero.name}</b>{classes[hero.character_class]}</span>
        <strong className="tavern-coins" aria-label={hero.gold_pieces + ' золотых'}>
          {hero.gold_pieces}
        </strong>
      </button>)}
    </div>
    {current && <button className="tavern-dark" onClick={onCancel}>Отмена</button>}
  </main>
}

function Menu(initial: Data) {
  const [{ heroes, items }, setData] = useState(initial)
  function updateBalance(id: string, balance: number) {
    setData(data => ({
      ...data,
      heroes: data.heroes.map(hero => hero.id === id ? { ...hero, gold_pieces: balance } : hero)
    }))
  }

  async function refresh() {
    try {
      setData(await fetchData())
      return true
    } catch {
      return false
    }
  }

  const [selected, select] = useState('')
  const [changing, setChanging] = useState(false)
  const hero = heroes.find(h => h.id === selected)
  const picking = heroes.length > 0 && (!hero || changing)
  const changeButton = useRef<HTMLButtonElement>(null)

  useLayoutEffect(() => {
    if (picking) {
      const active = container.querySelector<HTMLButtonElement>('.hero[aria-pressed="true"]')
      const target = active ?? container.querySelector<HTMLButtonElement>('.hero')
      target?.focus()
    } else {
      changeButton.current?.focus()
    }
  }, [picking])

  return <>
    {picking && <HeroPicker heroes={heroes} current={hero}
      onPick={id => { select(id); setChanging(false) }}
      onCancel={() => setChanging(false)} />}
    <div className="counter" hidden={picking}>
      <header className="tavern-header">
        <img width="56" src={eye} alt="" />
        <strong>У Одноглазого Бехолдера</strong>
        {hero ? <div className="identity">
          <Portrait hero={hero} size={52} />
          <span><b>{hero.name}</b>{classes[hero.character_class]}</span>
          <span className="tavern-coins" aria-label={hero.gold_pieces + ' золотых'}>{hero.gold_pieces}</span>
          <button ref={changeButton} className="tavern-light" onClick={() => setChanging(true)}>Сменить героя</button>
        </div> : <span>Нет доступных героев</span>}
      </header>
      <Shop hero={hero} items={items} refresh={refresh} updateBalance={updateBalance} />
    </div>
  </>
}

const container = document.getElementById('root')!
const root = createRoot(container)
const overlay = document.getElementById('loading')!

async function getList<T>(path: string): Promise<T[]> {
  const response = await fetch('/api/v1/' + path, { signal: AbortSignal.timeout(15000) })
  if (!response.ok) throw new Error(path)
  const list = await response.json()
  if (!Array.isArray(list)) throw new Error(path)
  return list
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
  container.inert = true
  overlay.hidden = false
  const minimum = initial ? entranceDelay() : Promise.resolve()
  const result = await Promise.all([fetchData(), decode(tavern)])
    .then(([data]) => data).catch(() => null)
  if (result && initial) {
    await Promise.allSettled([header, paper, card, coins, orderPaper, primary, light, dark, bookmark,
      ...result.items.map(picture).filter(Boolean)
    ].map(decode))
  }
  await minimum
  flushSync(() => root.render(result ? <Menu {...result} /> :
    <Notice title="Таверна недоступна" message="Не удалось загрузить данные. Проверьте соединение и попробуйте ещё раз."
      action={{ label: 'Повторить', run: () => load() }} />
  ))
  if (initial && result) {
    overlay.classList.add('opening')
    await Promise.allSettled(overlay.getAnimations({ subtree: true })
      .filter(animation => animation instanceof CSSTransition)
      .map(animation => animation.finished))
  }
  overlay.hidden = true
  overlay.className = ''
  container.inert = false
}

load(true)
