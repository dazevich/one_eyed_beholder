import { useLayoutEffect, useRef, useState } from 'react'
import eye from './assets/icons/eye.webp'
import defaultPortrait from './assets/default-portrait.webp'
import { Shop } from './orders/Shop'
import type { Item } from './orders/order'
import { getRootContainer } from './overlay'

const classes: Record<string, string> = { fighter: 'Воин', wizard: 'Волшебник', rogue: 'Плут' }

export type Hero = {
  id: string
  name: string
  character_class: 'fighter' | 'wizard' | 'rogue'
  gold_pieces: number
  portrait_url?: string
}

export type Data = { heroes: Hero[], items: Item[] }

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
      {heroes.map(hero => <button key={hero.id} type="button" className="hero tavern-card" data-class={hero.character_class}
        aria-pressed={hero.id === current?.id} onClick={() => onPick(hero.id)}>
        <Portrait hero={hero} />
        <span><b>{hero.name}</b>{classes[hero.character_class] ?? hero.character_class}</span>
        <strong className="tavern-coins" aria-label={hero.gold_pieces + ' золотых'}>
          {hero.gold_pieces}
        </strong>
      </button>)}
    </div>
    {current && <button type="button" className="tavern-dark" onClick={onCancel}>Отмена</button>}
  </main>
}

export function Menu({ initial, ready, fetchData }: {
  initial: Data
  ready: boolean
  fetchData: () => Promise<Data>
}) {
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
    if (!ready) return
    const container = getRootContainer()
    if (picking) {
      const active = container.querySelector<HTMLButtonElement>('.hero[aria-pressed="true"]')
      const target = active ?? container.querySelector<HTMLButtonElement>('.hero')
      target?.focus()
    } else {
      changeButton.current?.focus()
    }
  }, [picking, ready])

  return <>
    {picking && <HeroPicker heroes={heroes} current={hero}
      onPick={id => { select(id); setChanging(false) }}
      onCancel={() => setChanging(false)} />}
    <div className="counter" data-class={hero?.character_class} hidden={picking}>
      <header className="tavern-header">
        <img width="56" src={eye} alt="" />
        <strong>У Одноглазого Бехолдера</strong>
        {hero ? <div className="identity">
          <Portrait hero={hero} size={52} />
          <span><b>{hero.name}</b>{classes[hero.character_class] ?? hero.character_class}</span>
          <span className="tavern-coins" aria-label={hero.gold_pieces + ' золотых'}>{hero.gold_pieces}</span>
          <button type="button" ref={changeButton} className="tavern-light"
            onClick={() => setChanging(true)}>Сменить героя</button>
        </div> : <span>Нет доступных героев</span>}
      </header>
      <Shop hero={hero} items={items} refresh={refresh} updateBalance={updateBalance} />
    </div>
  </>
}
