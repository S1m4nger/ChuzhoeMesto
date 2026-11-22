import assert from 'node:assert/strict'
import { chromium } from 'playwright'

const baseURL = process.env.WEB_ORIGIN || 'http://localhost:5173'
const browser = await chromium.launch({
  executablePath: process.env.CHROMIUM_PATH || '/usr/bin/chromium',
  headless: true,
})
try {
  const context = await browser.newContext({ viewport: { width: 390, height: 844 } })
  const page = await context.newPage()
  const errors = []
  page.on('pageerror', error => errors.push(error.message))
  await page.goto(`${baseURL}/register`)
  await page.getByLabel('Как к вам обращаться').fill('Тестовый заявитель')
  await page.getByLabel('Электронная почта').fill(`browser-${Date.now()}@example.invalid`)
  await page.getByLabel('Пароль', { exact: true }).fill('Synthetic-browser-password-2026!')
  await page.getByRole('button', { name: 'Зарегистрироваться', exact: true }).click()
  await page.getByRole('heading', { name: 'Мои черновики' }).waitFor()
  await page.getByRole('heading', { name: 'Пока нет черновиков' }).waitFor()

  // Regression: leave an in-flight list request to create a draft.
  let releaseList
  const delayedList = new Promise(resolve => { releaseList = resolve })
  await page.route('**/api/v1/cases?*', async route => {
    await delayedList
    await route.continue()
  })
  await page.getByRole('link', { name: 'Мои черновики', exact: true }).click()
  await page.getByRole('link', { name: 'Создать черновик', exact: true }).click()
  await page.getByLabel('Госномер, указанный вами').fill('А000АА00')
  await page.getByLabel('Адрес наблюдения').fill('Тестовый город, Примерная улица, 1')
  await page.getByLabel('Что вы наблюдали', { exact: false }).fill('Синтетический черновик для проверки.')
  await page.getByRole('button', { name: 'Сохранить черновик', exact: true }).click()
  await page.getByText('Черновик сохранён в вашем личном кабинете.', { exact: true }).waitFor()
  await page.locator('dd.plate').waitFor()
  assert.equal(await page.locator('dd.plate').textContent(), 'А000АА00')
  releaseList()
  await page.unrouteAll({ behavior: 'wait' })
  await page.reload()
  await page.locator('dd.plate').waitFor()
  assert.equal(await page.locator('dd.plate').textContent(), 'А000АА00')
  assert.equal(await page.evaluate(() => Object.keys(localStorage).length), 0)
  assert.ok((await context.cookies()).some(cookie => cookie.httpOnly && cookie.sameSite === 'Lax'))
  await page.getByRole('button', { name: 'Выйти', exact: true }).click()
  await page.getByRole('heading', { name: 'Войти в кабинет' }).waitFor()
  await page.goto(`${baseURL}/cases`)
  await page.getByRole('heading', { name: 'Войти в кабинет' }).waitFor()
  assert.deepEqual(errors, [])
  console.log('PASS: mobile browser registration → delayed navigation → create → reload → logout; no JS errors')
} finally {
  await browser.close()
}
