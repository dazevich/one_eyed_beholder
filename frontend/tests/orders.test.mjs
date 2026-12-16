import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { chromium } from 'playwright-core'

let browser
before(async () => { browser = await chromium.launch({ channel: 'chrome' }) })
after(async () => browser?.close())

async function open(t, width = 1280, gold = 25, sound = false) {
  const mobile = width < 860
  const page = await browser.newPage({
    viewport: { width, height: mobile ? 812 : 900 }, isMobile: mobile, hasTouch: mobile
  })
  t.after(() => page.close())
  page.setDefaultTimeout(4500)
  const state = {
    heroes: [
      { id: 'hero-1', name: 'Безымянный', character_class: 'fighter', gold_pieces: gold },
      { id: 'visitor', portrait_url: '/api/v1/portraits/elara.webp', name: 'Элара', character_class: 'wizard', gold_pieces: 30 }
    ],
    items: [
      { id: 'potion-1', name: 'Зелье лечения', category: 'potion', price_gp: 7, stock: 5, image_url: '/api/v1/items/healing-potion.webp' },
      { id: 'scroll-1', name: 'Свиток огненного шара', category: 'scroll', price_gp: 12, stock: 3, image_url: '/api/v1/items/fire-scroll.webp' },
      { id: 'gear-1', name: 'Факел', category: 'gear', price_gp: 7, stock: 2, image_url: '/api/v1/items/torch.webp' },
      { id: 'gear-2', name: 'Верёвка (50 футов)', category: 'gear', price_gp: 4, stock: 6, image_url: '/api/v1/items/rope.webp' }
    ],
    requests: []
  }
  await page.route('http://tavern.test/**', route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/v1/adventurers') return route.fulfill({ json: state.heroes })
    if (path === '/api/v1/portraits/elara.webp') {
      return route.fulfill({ path: '../backend/internal/httpapi/portraits/elara.webp' })
    }
    if (path.startsWith('/api/v1/items/')) {
      return route.fulfill({ path: '../backend/internal/httpapi/items/' + path.slice('/api/v1/items/'.length) })
    }
    if (path === '/missing.webp') return route.fulfill({ status: 404 })
    if (path === '/api/v1/menu') return state.failMenu ?
      route.fulfill({ status: 500 }) : route.fulfill({ json: state.items })
    if (path === '/api/v1/restock') return state.restock ?
      route.fulfill({ json: state.restock() }) : route.fulfill({ json: { enabled: false, interval_sec: 0 } })
    if (path.endsWith('/loot')) {
      assert.equal(route.request().method(), 'POST')
      state.requests.push({ path, ...route.request().postDataJSON() })
      return state.loot(route)
    }
    if (path === '/api/v1/orders') {
      state.requests.push(route.request().postDataJSON())
      return state.order(route)
    }
    return route.fulfill({ path: 'dist' + (path === '/' ? '/index.html' : path) })
  })
  if (sound) await page.addInitScript(() => {
    const start = AudioBufferSourceNode.prototype.start
    const buffers = new Set()
    window.played = []
    AudioBufferSourceNode.prototype.start = function (...args) {
      start.apply(this, args)
      buffers.add(this.buffer)
      window.played.push({ loop: this.loop, distinct: buffers.size })
    }
  })
  await page.goto('http://tavern.test/')
  const button = name => page.getByRole('button', { name })
  const press = name => mobile ? button(name).tap() : button(name).click()
  const check = async label => {
    assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    if (process.env.SHOTS) await page.screenshot({ path: process.env.SHOTS + '/' + label + width + '.png' })
  }
  await check('entrance')
  await press(sound ? 'Включить звук' : 'Продолжить без звука')
  await press(/Безымянный/)
  return { page, state, button, press, check }
}

for (const width of [1280, 390, 320]) {
  test('SCN-ORDER-DISCOUNT, ' + width, async t => {
    const { page, state, press, check } = await open(t, width)
    state.order = route => {
      state.heroes[0].gold_pieces = 6
      state.items[0].stock = 2
      return route.fulfill({ json: { status: 'paid', total_gp: 19 } })
    }
    await check('catalog')
    await press(/Зелье лечения/)
    assert(await page.locator('.catalog').isHidden())
    await press('Увеличить количество')
    assert.match(await page.locator('.total').innerText(), /14/)
    await press('Увеличить количество')
    assert.match(await page.locator('.total').innerText(), /19/)
    await check('order')
    await press('Подтвердить покупку')
    await page.getByRole('status').filter({ hasText: 'Оплачено' }).waitFor()
    assert.equal(state.requests.length, 1)
    assert.deepEqual(state.requests[0], {
      adventurer_id: 'hero-1', item_id: 'potion-1', quantity: 3,
      idempotency_key: state.requests[0].idempotency_key
    })
    assert(state.requests[0].idempotency_key)
    assert.match(await page.locator('.total').innerText(), /19/)
    assert.equal(await page.locator('header .tavern-coins').innerText(), '6')
    await check('receipt')
    await press('К меню')
    assert.match(await page.locator('.product').first().innerText(), /Осталось 2/)
  })
}

test('SCN-ORDER-FIGHTER-SCROLL and invalid input', async t => {
  const { page, state, button, press } = await open(t, 390)
  state.order = route => route.fulfill({ status: 403, json: { code: 'cannot_read_magic' } })
  await press(/Свиток огненного/)
  const field = page.getByLabel('Количество', { exact: true })
  for (const bad of ['', '0', '-1', '1.5', '2e3']) {
    await field.fill(bad)
    assert(await button('Подтвердить покупку').isDisabled())
    assert(await page.getByRole('alert').isVisible())
  }
  assert.equal(state.requests.length, 0)
  await field.fill('2')
  await press('Подтвердить покупку')
  await page.getByText('Только волшебник может купить свиток.').waitFor()
  assert.equal(state.requests[0].item_id, 'scroll-1')
  assert.equal(await page.getByText('Чек').count(), 0)
  assert.equal(await page.locator('header .tavern-coins').innerText(), '25')
  await press('Понятно')
  assert.equal(await field.inputValue(), '2')
  await press('Сменить героя')
  await press(/Элара/)
  assert.equal(await field.inputValue(), '2')
  await press('К меню')
  assert.match(await button(/Свиток огненного/).innerText(), /Осталось 3/)
})

test('SCN-PENDING and replay after switching heroes, then retry only failed reads', async t => {
  const { page, state, press } = await open(t)
  let release
  state.order = route => new Promise(resolve => { release = () => resolve(route.abort()) })
  await press(/Факел/)
  await press('Подтвердить покупку')
  await page.locator('#loading').waitFor()
  assert(await page.locator('form .tavern-primary').isDisabled())
  assert.equal(state.requests.length, 1)
  await release()
  await page.getByRole('dialog').getByText('Повторить запрос').waitFor()
  await press('Закрыть')
  await press('Сменить героя')
  await press(/Элара/)
  state.failMenu = true
  state.order = route => route.fulfill({ json: { status: 'paid', total_gp: 8 } })
  await press('Повторить запрос')
  await page.getByRole('dialog').getByText('Обновить данные').waitFor()
  assert.deepEqual(state.requests[1], state.requests[0])
  assert.match(await page.locator('.total').innerText(), /8/)
  state.failMenu = false
  await page.getByRole('dialog').getByText('Обновить данные').click()
  await page.getByText('Обновить данные').waitFor({ state: 'hidden' })
  assert.equal(state.requests.length, 2)
  assert.match(await page.locator('header').innerText(), /Элара/)
  assert.match(await page.locator('.line').innerText(), /Безымянный/)
})

test('SCN-ORDER-STOCK-FIRST refreshes catalog and a new order gets a new key', async t => {
  const { page, state, press } = await open(t)
  state.order = route => {
    state.items = state.items.filter(item => item.id !== 'scroll-1')
    return route.fulfill({ status: 409, json: { code: 'out_of_stock' } })
  }
  await press(/Свиток огненного/)
  await press('Подтвердить покупку')
  await page.getByText('На складе не хватает товара.').waitFor()
  await press('Понятно')
  assert.equal(await page.getByText('Свиток огненного шара').count(), 0)
  await press(/Факел/)
  await press('Подтвердить покупку')
  await page.getByText('На складе не хватает товара.').waitFor()
  assert.notEqual(state.requests[0].idempotency_key, state.requests[1].idempotency_key)
})

test('Sold out item disappears, zero balance and receipt remain visible', async t => {
  const { page, state, press } = await open(t, 390)
  state.order = route => {
    state.items = []
    state.heroes[0].gold_pieces = 0
    return route.fulfill({ json: { status: 'paid', total_gp: 7 } })
  }
  await press(/Факел/)
  await press('Подтвердить покупку')
  await page.getByText('Чек').waitFor()
  assert.equal(await page.locator('header .tavern-coins').innerText(), '0')
  await press('К меню')
  await page.getByText('Склад пуст').waitFor()
})

test('Mobile rejection preserves the draft and allows correction without reselecting', async t => {
  const { page, state, press, check } = await open(t, 320)
  const field = page.getByLabel('Количество', { exact: true })
  state.order = route => route.fulfill({ status: 400, json: { code: 'not_enough_gold' } })
  await press(/Зелье лечения/)
  const animation = selector => page.locator(selector).evaluate(el => getComputedStyle(el).animationName)
  assert.equal(await animation('.checkout'), 'forward')
  await field.fill('5')
  await press('Подтвердить покупку')
  const dialog = page.getByRole('dialog', { name: 'Покупка отклонена' })
  await dialog.waitFor()
  await dialog.evaluate(el => Promise.all(el.getAnimations().map(a => a.finished)))
  await check('notice')
  assert.equal(await field.inputValue(), '5')
  await page.keyboard.press('Escape')
  await dialog.waitFor({ state: 'hidden' })
  assert.equal(await field.inputValue(), '5')
  await press('Уменьшить количество')
  await press('Уменьшить количество')
  state.order = route => route.fulfill({ json: { status: 'paid', total_gp: 19 } })
  await press('Подтвердить покупку')
  await page.getByText('Чек').waitFor()
  assert.equal(await animation('.checkout'), 'reveal')
  assert.equal(state.requests[1].quantity, 3)
  assert.notEqual(state.requests[0].idempotency_key, state.requests[1].idempotency_key)
  await press('К меню')
  assert.equal(await animation('.catalog'), 'back')
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await press(/Факел/)
  assert.equal(await animation('.checkout'), 'appear')
})

test('Портрет из API и замена при отсутствии или ошибке загрузки', async t => {
  const { page, state, press, button } = await open(t)
  const portrait = page.locator('.identity img')
  const fallback = await portrait.getAttribute('src')
  assert.match(fallback, /default-portrait/)
  await press('Сменить героя')
  assert.equal(await button(/Элара/).locator('img').getAttribute('src'), state.heroes[1].portrait_url)
  await press(/Элара/)
  await portrait.evaluate(img => img.decode())
  assert.equal(await portrait.getAttribute('src'), state.heroes[1].portrait_url)
  state.heroes[1].portrait_url = '/missing.webp'
  await page.reload()
  await page.getByRole('button', { name: 'Продолжить без звука' }).click()
  await press(/Элара/)
  await page.locator('.identity img[src="' + fallback + '"]').waitFor()
  await portrait.evaluate(img => img.decode())
})

test('Картинка товара из API и скрытие при отсутствии или ошибке загрузки', async t => {
  const { page, state, press, button } = await open(t)
  const potionImg = button(/Зелье лечения/).locator('img')
  assert.equal(await potionImg.getAttribute('src'), state.items[0].image_url)
  await potionImg.evaluate(img => img.decode())
  await press(/Зелье лечения/)
  const checkoutImg = page.locator('.checkout .line img')
  assert.equal(await checkoutImg.getAttribute('src'), state.items[0].image_url)
  await checkoutImg.evaluate(img => img.decode())
  delete state.items[0].image_url
  state.items[1].image_url = '/missing.webp'
  await page.reload()
  await page.getByRole('button', { name: 'Продолжить без звука' }).click()
  await press(/Безымянный/)
  assert.equal(await button(/Зелье лечения/).locator('img').count(), 0)
  await button(/Свиток огненного/).locator('img').waitFor({ state: 'detached' })
})

for (const width of [1280, 320]) {
  test('SCN-LOOT-SUCCESS and SCN-INPUT-NON-INTEGER, ' + width, async t => {
    const { page, state, button, press, check } = await open(t, width, 10)
    if (width === 320) {
      state.items = []
      await page.reload()
      await page.getByRole('button', { name: 'Продолжить без звука' }).click()
      await press(/Безымянный/)
      await page.getByText('Склад пуст').waitFor()
    }
    const stock = await page.locator('.goods').innerText()
    state.loot = route => route.fulfill({ json: { adventurer_id: 'hero-1', gold_pieces: 18 } })
    await press('Приём лута')
    assert(await page.locator('.catalog').isHidden())
    const field = page.getByLabel('Сумма лута (gp)')
    for (const bad of ['0', '', '-1', '1.5', '1,5', '2e3', '2147483647']) {
      await field.fill(bad)
      assert(await page.locator('form .tavern-primary').isDisabled())
      assert(await page.getByRole('alert').isVisible())
      await field.press('Enter')
    }
    assert.equal(state.requests.length, 0)
    await field.fill('8')
    await check('loot')
    await press('Сдать лут')
    await page.getByText('Лут принят').waitFor()
    assert.equal(state.requests.length, 1)
    assert(state.requests[0].idempotency_key)
    assert.deepEqual(state.requests[0], {
      path: '/api/v1/adventurers/hero-1/loot', gold_earned: 8,
      idempotency_key: state.requests[0].idempotency_key
    })
    assert.equal(await page.locator('header .tavern-coins').innerText(), '18')
    await check('credited')
    await press('Сдать ещё')
    assert.equal(await field.inputValue(), '')
    await field.fill('8')
    state.loot = route => route.fulfill({ status: 409, json: { code: 'idempotency_conflict' } })
    await press('Сдать лут')
    await page.getByRole('dialog', { name: 'Лут не принят' }).waitFor()
    assert.notEqual(state.requests[0].idempotency_key, state.requests[1].idempotency_key)
    await press('Понятно')
    await press('К меню')
    assert.equal(await page.locator('.goods').innerText(), stock)
    assert.equal(await page.locator('header .tavern-coins').innerText(), '18')
  })
}

test('SCN-LOOT-REPLAY keeps the original hero, amount and key', async t => {
  const { page, state, button, press } = await open(t, 390, 10)
  let release
  state.loot = route => new Promise(resolve => { release = () => resolve(route.abort()) })
  await press('Приём лута')
  await page.getByLabel('Сумма лута (gp)').fill('8')
  await press('Сдать лут')
  await page.locator('#loading').waitFor()
  assert(await page.locator('form .tavern-primary').isDisabled())
  await release()
  await press('Закрыть')
  assert(await button('Покупка').isDisabled())
  await press('Сменить героя')
  await press(/Элара/)
  state.loot = route => route.fulfill({ json: { adventurer_id: 'hero-1', gold_pieces: 18 } })
  await press('Повторить запрос')
  await page.getByText('Лут принят').waitFor()
  assert.deepEqual(state.requests[1], state.requests[0])
  assert.equal(await page.locator('header .tavern-coins').innerText(), '30')
  await press('Сменить героя')
  await press(/Безымянный/)
  assert.equal(await page.locator('header .tavern-coins').innerText(), '18')
})

test('Недостаточно золота → приём лута → автоматический возврат к заказу', async t => {
  const { page, state, press, check } = await open(t, 320, 15)
  state.heroes[0].gold_pieces = 10
  state.order = route => route.fulfill({ status: 400, json: { code: 'not_enough_gold' } })
  await press(/Зелье лечения/)
  await page.getByLabel('Количество', { exact: true }).fill('3')
  await press('Подтвердить покупку')
  await press('Принять лут')
  assert.equal(state.requests.length, 1)
  assert.equal(await page.getByLabel('Сумма лута (gp)').inputValue(), '9')
  state.loot = route => {
    state.heroes[0].gold_pieces = 19
    return route.fulfill({ json: { adventurer_id: 'hero-1', gold_pieces: 19 } })
  }
  await press('Сдать лут')
  await page.getByRole('button', { name: 'Подтвердить покупку' }).waitFor()
  assert.equal(await page.locator('header .tavern-coins').innerText(), '19')
  assert.equal(state.requests[1].gold_earned, 9)
  await check('return-to-order')
  assert.equal(state.requests.length, 2)
  assert.equal(await page.locator('#quantity').inputValue(), '3')
  assert.match(await page.locator('.checkout .line').innerText(), /Зелье лечения/)
  assert.match(await page.locator('.checkout').innerText(), /Останется\s*0/)
  state.order = route => {
    state.heroes[0].gold_pieces = 0
    state.items[0].stock = 2
    return route.fulfill({ json: { status: 'paid', total_gp: 19 } })
  }
  await press('Подтвердить покупку')
  await page.getByText('Чек').waitFor()
  assert.notEqual(state.requests[0].idempotency_key, state.requests[2].idempotency_key)
  assert.equal(await page.locator('header .tavern-coins').innerText(), '0')
})

test('Подстановка суммы доступна только герою из окна отказа', async t => {
  const { page, state, press } = await open(t, 1280, 0)
  state.order = route => route.fulfill({ status: 400, json: { code: 'not_enough_gold' } })
  const field = page.getByLabel('Сумма лута (gp)')
  await press(/Факел/)
  await press('Приём лута')
  assert.equal(await field.inputValue(), '')
  await press('Вернуться к покупке')
  await press('Подтвердить покупку')
  await press('Принять лут')
  assert.equal(await field.inputValue(), '7')
  await field.fill('12')
  assert.equal(await field.inputValue(), '12')
  await press('Сменить героя')
  await press(/Элара/)
  assert.equal(await field.inputValue(), '')
  assert.equal(state.requests.length, 1)
})

test('Обычный приём лута при открытом заказе сохраняет экран начисления', async t => {
  const { page, state, press } = await open(t, 1280, 0)
  await press(/Факел/)
  await press('Приём лута')
  await page.getByLabel('Сумма лута (gp)').fill('7')
  state.loot = route => route.fulfill({ json: { adventurer_id: 'hero-1', gold_pieces: 7 } })
  await press('Сдать лут')
  await page.getByText('Лут принят').waitFor()
  await press('Вернуться к покупке')
  assert.match(await page.locator('.checkout .line').innerText(), /Факел/)
  assert.equal(state.requests.length, 1)
})

test('Пополнение склада: таймер, автообновление каталога и уведомление', async t => {
  const { page, state, check } = await open(t, 390)
  let pollCount = 0
  const firstNext = new Date(Date.now() + 300).toISOString()
  const secondNext = new Date(Date.now() + 30000).toISOString()
  state.items = []
  state.restock = () => {
    pollCount++
    if (pollCount === 1) {
      return { enabled: true, interval_sec: 30, next_restock_at: firstNext }
    }
    state.items = [
      { id: 'gear-3', name: 'Старый фонарь', category: 'gear', price_gp: 5, stock: 3 }
    ]
    return {
      enabled: true,
      interval_sec: 30,
      next_restock_at: secondNext,
      last_restock: {
        id: 1,
        at: new Date().toISOString(),
        items: [{ item_id: 'gear-3', name: 'Старый фонарь', added: 3, stock: 3 }]
      }
    }
  }
  await page.reload()
  await page.getByRole('button', { name: 'Продолжить без звука' }).click()
  await page.getByRole('button', { name: /Безымянный/ }).tap()
  const toast = page.getByRole('status', { name: 'Пополнение склада' })
  await toast.waitFor()
  assert.match(await toast.innerText(), /Прибыл обоз!/)
  assert.match(await toast.innerText(), /Старый фонарь \+3/)
  await page.getByRole('button', { name: /Старый фонарь/ }).waitFor()
  await page.locator('.restock-timer').waitFor()
  await check('restock-toast')
  await page.getByRole('button', { name: 'Закрыть уведомление' }).tap()
  await toast.waitFor({ state: 'hidden' })
})

test('Длинное меню прокручивается независимо от страницы', async t => {
  const { page, state, press, check } = await open(t)
  state.items = Array.from({ length: 16 }, (_, i) => ({
    ...state.items[i % 4], id: 'item-' + i
  }))
  state.restock = () => ({
    enabled: true, interval_sec: 300, next_restock_at: new Date(Date.now() + 300000).toISOString()
  })
  await page.reload()
  await page.getByRole('button', { name: 'Продолжить без звука' }).click()
  await press(/Безымянный/)
  const timer = page.getByRole('timer')
  await timer.waitFor()
  for (const [width, height] of [[1280, 800], [390, 812], [320, 568]]) {
    await page.setViewportSize({ width, height })
    await page.evaluate(() => Promise.all(document.getAnimations().map(a => a.finished)))
    assert(await page.locator('.product').evaluateAll(cards => cards.every(card => card.scrollHeight <= card.clientHeight)))
    assert(await timer.locator('b').evaluate(el => el.offsetHeight < 2 * parseFloat(getComputedStyle(el).fontSize)))
    const list = page.locator(height <= 600 ? '.catalog' : '.goods')
    assert.equal(await list.evaluate(el => getComputedStyle(el).scrollbarWidth), 'none')
    await list.evaluate(el => { el.scrollTop = el.scrollHeight })
    assert(await list.evaluate(el => el.scrollTop > 0))
    assert(await page.evaluate(() => document.documentElement.scrollHeight <= innerHeight && scrollY === 0))
    assert(await timer.evaluate(el => el.getBoundingClientRect().bottom <= innerHeight))
    await check('scrolled-' + height + '-')
  }
})

test('Полный склад заменяет таймер без уведомлений до покупки', async t => {
  const { page, state, press } = await open(t)
  for (const item of state.items) item.stock = 10
  let polls = 0
  state.restock = () => ({
    enabled: true, interval_sec: 30, full: true,
    next_restock_at: new Date(Date.now() + (polls++ ? 30000 : 100)).toISOString()
  })
  state.order = route => {
    state.items[0].stock--
    return route.fulfill({ json: { status: 'paid', total_gp: 7 } })
  }
  const nextCycle = page.waitForResponse(response => response.url().endsWith('/restock') && polls >= 2)
  await page.reload()
  await page.getByRole('button', { name: 'Продолжить без звука' }).click()
  await press(/Безымянный/)
  const full = page.getByText('Склад полон')
  await full.waitFor()
  assert.equal(await page.getByRole('timer').count(), 0)
  await nextCycle
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
  assert(await full.isVisible())
  assert.equal(await page.locator('.restock-toast').count(), 0)
  await press(/Зелье лечения/)
  await press('Подтвердить покупку')
  await page.getByText('Чек', { exact: true }).waitFor()
  await press('К меню')
  await page.getByRole('timer').waitFor()
  assert(await full.isHidden())
})

test('Шапка сохраняет героя справа на промежуточных ширинах', async t => {
  const { page } = await open(t, 847, 81)
  for (const width of [847, 681, 768, 860, 861, 960, 961, 1280, 1920]) {
    await page.setViewportSize({ width, height: 800 })
    const header = page.locator('header')
    const columns = await page.locator('.goods').evaluate(el => getComputedStyle(el).gridTemplateColumns.split(' ').length)
    assert.equal(columns, width > 860 ? 3 : 2)
    if (width > 860) {
      const menu = await page.locator('.catalog').boundingBox()
      const bar = await header.boundingBox()
      assert.equal(menu.width, bar.width)
      assert.equal(menu.x, bar.x)
      assert(Math.abs(bar.width - Math.min(1000, width * 0.94)) < 1)
    }
    if (process.env.SHOTS) await header.screenshot({ path: process.env.SHOTS + '/header-' + width + '.png', animations: 'disabled' })
    assert(await header.evaluate(el => {
      const title = el.querySelector('strong').getBoundingClientRect()
      const hero = el.querySelector('.identity').getBoundingClientRect()
      const name = el.querySelector('b').getBoundingClientRect()
      return title.right <= hero.left && hero.right <= el.getBoundingClientRect().right &&
        name.height < 30 && el.clientHeight <= 105
    }), 'width ' + width)
  }
})

test('Один экран при смене ширины и возврат к выбранному товару', async t => {
  const { page, press, button } = await open(t)
  await press(/Факел/)
  await press('Увеличить количество')
  for (const width of [1440, 861, 847, 390, 1280]) {
    await page.setViewportSize({ width, height: 768 })
    assert(await page.locator('.catalog').isHidden())
    assert.equal(await page.locator('#quantity').inputValue(), '2')
    await page.evaluate(() => Promise.all(document.getAnimations().map(a => a.finished)))
    const panel = await page.locator('.checkout').boundingBox()
    assert(Math.abs(panel.x + panel.width / 2 - width / 2) < 1)
  }
  await press('К меню')
  await page.waitForFunction(() => document.activeElement?.classList.contains('product'))
  assert(await button(/Факел/).evaluate(el => el === document.activeElement))
  assert(await page.locator('.checkout').isHidden())
})

test('401 unauthorized при покупке показывает вход без блокировки replay', async t => {
  const { page, state, button, press } = await open(t)
  state.order = route => route.fulfill({ status: 401, json: { code: 'unauthorized' } })
  await press(/Факел/)
  await press('Подтвердить покупку')
  const dialog = page.getByRole('dialog', { name: 'Требуется вход' })
  await dialog.waitFor()
  await press('Закрыть')
  assert(await button('Приём лута').isEnabled())
})

test('adventurer_not_found при приёме лута сохраняет заголовок «Лут не принят»', async t => {
  const { page, state, press } = await open(t)
  state.loot = route => route.fulfill({ status: 404, json: { code: 'adventurer_not_found' } })
  await press('Приём лута')
  await page.getByLabel('Сумма лута (gp)').fill('5')
  await press('Сдать лут')
  const dialog = page.getByRole('dialog', { name: 'Лут не принят' })
  await dialog.waitFor()
  assert.match(await dialog.innerText(), /Герой больше недоступен/)
})

test('Количество выше MaxInt32 отклоняется на клиенте', async t => {
  const { page, state, button, press } = await open(t)
  await press(/Факел/)
  const field = page.getByLabel('Количество', { exact: true })
  await field.fill('2147483648')
  assert(await button('Подтвердить покупку').isDisabled())
  assert(await page.getByRole('alert').isVisible())
  assert.equal(state.requests.length, 0)
})

test('Фокус на первом герое после открытия дверей и устойчивость к ошибке фона', async t => {
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } })
  t.after(() => page.close())
  page.setDefaultTimeout(4500)
  await page.route('http://tavern.test/**', route => {
    const path = new URL(route.request().url()).pathname
    if (path.includes('tavern-') && path.endsWith('.webp')) return route.fulfill({ status: 404 })
    if (path === '/api/v1/adventurers') {
      return route.fulfill({ json: [{ id: 'hero-1', name: 'Безымянный', character_class: 'fighter', gold_pieces: 25 }] })
    }
    if (path === '/api/v1/menu') return route.fulfill({ json: [] })
    if (path === '/api/v1/restock') return route.fulfill({ json: { enabled: false, interval_sec: 0 } })
    return route.fulfill({ path: 'dist' + (path === '/' ? '/index.html' : path) })
  })
  await page.goto('http://tavern.test/')
  await page.getByRole('button', { name: 'Включить звук' }).click()
  await page.getByRole('button', { name: /Безымянный/ }).waitFor()
  await page.waitForFunction(() => document.activeElement?.classList.contains('hero'))
})

test('Звук включается по выбору, отказ и оплата звучат по-разному', async t => {
  const { page, press, state } = await open(t, 390, 25, true)
  await page.waitForFunction(() => window.played.some(clip => clip.loop))
  const distinct = () => page.evaluate(() => window.played.at(-1).distinct)
  assert.equal(await distinct(), 3) // Doors, ambience and hero selection
  state.order = route => route.fulfill({ status: 400, json: { code: 'not_enough_gold' } })
  await press(/Факел/)
  await press('Подтвердить покупку')
  await page.getByRole('dialog', { name: 'Покупка отклонена' }).waitFor()
  assert.equal(await distinct(), 4)
  await press('Закрыть')
  state.order = route => route.fulfill({ json: { status: 'paid', total_gp: 7 } })
  await press('Подтвердить покупку')
  await page.getByText('Чек').waitFor()
  assert.equal(await distinct(), 5)
})

test('Без звука аудиофайлы не загружаются', async t => {
  const { page } = await open(t)
  assert.deepEqual(await page.evaluate(() => performance.getEntriesByType('resource')
    .map(entry => entry.name).filter(url => /\.(wav|m4a)$/.test(url))), [])
})
