import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { chromium } from 'playwright-core'

let browser
before(async () => { browser = await chromium.launch({ channel: 'chrome' }) })
after(async () => browser?.close())

async function open(t, width = 1280) {
  const mobile = width < 860
  const page = await browser.newPage({
    viewport: { width, height: mobile ? 812 : 900 }, isMobile: mobile, hasTouch: mobile
  })
  t.after(() => page.close())
  page.setDefaultTimeout(4500)
  const state = {
    heroes: [
      { id: 'hero-1', name: 'Безымянный', character_class: 'fighter', gold_pieces: 25 },
      { id: 'visitor', portrait_url: '/api/v1/portraits/elara.webp', name: 'Элара', character_class: 'wizard', gold_pieces: 30 }
    ],
    items: [
      { id: 'potion-1', name: 'Зелье лечения', category: 'potion', price_gp: 7, stock: 5 },
      { id: 'scroll-1', name: 'Свиток огненного шара', category: 'scroll', price_gp: 12, stock: 3 },
      { id: 'gear-1', name: 'Факел', category: 'gear', price_gp: 7, stock: 2 },
      { id: 'gear-2', name: 'Верёвка (50 футов)', category: 'gear', price_gp: 4, stock: 6 }
    ],
    requests: []
  }
  await page.route('http://tavern.test/**', route => {
    const path = new URL(route.request().url()).pathname
    if (path === '/api/v1/adventurers') return route.fulfill({ json: state.heroes })
    if (path === '/api/v1/portraits/elara.webp') {
      return route.fulfill({ path: '../backend/internal/httpapi/portraits/elara.webp' })
    }
    if (path === '/missing.webp') return route.fulfill({ status: 404 })
    if (path === '/api/v1/menu') return state.failMenu ?
      route.fulfill({ status: 500 }) : route.fulfill({ json: state.items })
    if (path === '/api/v1/orders') {
      state.requests.push(route.request().postDataJSON())
      return state.order(route)
    }
    return route.fulfill({ path: 'dist' + (path === '/' ? '/index.html' : path) })
  })
  await page.goto('http://tavern.test/')
  const button = name => page.getByRole('button', { name })
  const press = name => mobile ? button(name).tap() : button(name).click()
  const check = async label => {
    assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    if (process.env.SHOTS) await page.screenshot({ path: process.env.SHOTS + '/' + label + width + '.png' })
  }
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
  await press(/Элара/)
  await page.locator('.identity img[src="' + fallback + '"]').waitFor()
  await portrait.evaluate(img => img.decode())
})
