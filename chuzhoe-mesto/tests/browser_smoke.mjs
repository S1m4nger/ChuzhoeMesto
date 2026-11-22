import assert from 'node:assert/strict'
import { chromium, devices } from 'playwright'

const baseURL = process.env.WEB_ORIGIN || 'http://localhost:5173'
const browser = await chromium.launch({
  executablePath: process.env.CHROMIUM_PATH || '/usr/bin/chromium',
  headless: true,
})
try {
  const context = await browser.newContext({ ...devices['iPhone 13'] })
  const page = await context.newPage()
  const errors = []
  const externalRequests = []
  page.on('pageerror', error => errors.push(error.message))
  page.on('request', request => {
    if (new URL(request.url()).origin !== new URL(baseURL).origin) externalRequests.push(request.url())
  })
  await page.goto(`${baseURL}/register`)
  await page.getByLabel('Как к вам обращаться').fill('Тестовый заявитель')
  await page.getByLabel('Электронная почта').fill(`browser-${Date.now()}@example.invalid`)
  await page.getByLabel('Пароль', { exact: true }).fill('Synthetic-browser-password-2026!')
  await page.getByRole('button', { name: 'Зарегистрироваться', exact: true }).click()
  await page.getByRole('heading', { name: 'Мои черновики' }).waitFor()
  await page.getByRole('heading', { name: 'Пока нет черновиков' }).waitFor()

  const photo = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAIAAAD91JpzAAAAInRFWHRDb21tZW50AHN5bnRoZXRpYy1wcml2YXRlLW1ldGFkYXRhRC4HhgAAABFJREFUeJxj+M/AwPAfjIAYAB3wA/3T0H0mAAAAAElFTkSuQmCC', 'base64')
  const photoFile = { name: 'synthetic.png', mimeType: 'image/png', buffer: photo }
  for (const device of [{}, devices['Pixel 7']]) {
    const extra = await browser.newContext({ ...device, storageState: await context.storageState() })
    const extraPage = await extra.newPage()
    await extraPage.goto(`${baseURL}/new`)
    const wide = extraPage.getByRole('region', { name: 'Общий план', exact: true })
    if (device.userAgent) {
      await wide.getByRole('button', { name: 'Добавить фото' }).click()
      await wide.getByRole('button', { name: 'Сделать фото общего плана' }).waitFor()
      await wide.getByRole('button', { name: 'Выбрать из галереи' }).waitFor()
    } else {
      await wide.getByLabel('Фото общего плана', { exact: true }).waitFor()
      assert.equal(await wide.locator('input[capture]').count(), 0)
    }
    await extra.close()
  }

  const pickFromGallery = async (scope, imageFile = photoFile) => {
    await scope.getByRole('button', { name: 'Добавить фото', exact: true }).click()
    assert.equal(await scope.locator('input[capture]').getAttribute('capture'), 'environment')
    const opened = page.waitForEvent('filechooser')
    await scope.getByRole('button', { name: 'Выбрать из галереи' }).click()
    await (await opened).setFiles(imageFile)
  }

  // Regression: leave an in-flight list request to create a draft.
  let releaseList
  const delayedList = new Promise(resolve => { releaseList = resolve })
  await page.route('**/api/v1/cases?*', async route => {
    await delayedList
    await route.continue()
  })
  await page.getByRole('link', { name: 'Мои черновики', exact: true }).click()
  await page.getByRole('link', { name: 'Создать черновик', exact: true }).click()
  await page.route('https://nominatim.openstreetmap.org/reverse?**', route => route.fulfill({
    status: 200,
    contentType: 'application/json',
    body: JSON.stringify({ display_name: 'Синтетический адрес, Тестовый город' }),
  }))
  await page.evaluate(() => {
    Object.defineProperty(navigator, 'geolocation', {
      configurable: true,
      value: { getCurrentPosition: success => success({ coords: { latitude: 55.75, longitude: 37.61 } }) },
    })
  })
  await page.getByRole('button', { name: 'Определить адрес по местоположению', exact: true }).click()
  await page.getByRole('group', { name: 'Предложенный адрес' }).getByText('Синтетический адрес, Тестовый город').waitFor()
  await page.getByRole('group', { name: 'Предложенный адрес' }).getByRole('button', { name: 'Подставить найденный адрес' }).click()
  assert.equal(await page.getByLabel('Адрес наблюдения').inputValue(), 'Синтетический адрес, Тестовый город')
  await page.getByRole('button', { name: 'Убрать координаты' }).click()
  await page.getByLabel('Адрес наблюдения').fill('')
  await page.evaluate(() => {
    Object.defineProperty(navigator, 'geolocation', {
      configurable: true,
      value: { getCurrentPosition: (_success, failure) => failure({ code: 1, message: 'Synthetic denial' }) },
    })
  })
  await page.getByRole('button', { name: 'Определить адрес по местоположению', exact: true }).click()
  await page.getByText(/Не удалось получить местоположение\. Укажите адрес вручную/).waitFor()
  await page.getByLabel('Госномер, указанный вами').fill('А123ВС96')
  await page.getByLabel('Адрес наблюдения').fill('Тестовый город, Примерная улица, 1')
  await page.getByLabel('Что вы наблюдали', { exact: false }).fill('Синтетический черновик для проверки.')
  const plateImageData = await page.evaluate(() => {
    const canvas = document.createElement('canvas')
    canvas.width = 1600
    canvas.height = 420
    const context = canvas.getContext('2d')
    if (!context) throw new Error('Canvas is unavailable')
    context.fillStyle = '#fff'
    context.fillRect(0, 0, canvas.width, canvas.height)
    context.strokeStyle = '#111'
    context.lineWidth = 16
    context.strokeRect(12, 12, canvas.width - 24, canvas.height - 24)
    context.fillStyle = '#111'
    context.font = 'bold 270px Arial'
    context.textAlign = 'center'
    context.textBaseline = 'middle'
    context.fillText('А123ВС96', 800, 210)
    return canvas.toDataURL('image/png').split(',')[1]
  })
  const plateFile = { name: 'synthetic-plate.png', mimeType: 'image/png', buffer: Buffer.from(plateImageData, 'base64') }
  await page.getByRole('button', { name: 'Сохранить черновик', exact: true }).click()
  await page.getByRole('alert').filter({ hasText: 'Добавьте общий план и фото госномера.' }).waitFor()
  await pickFromGallery(page.getByRole('region', { name: 'Общий план', exact: true }))
  const plateCard = page.getByRole('region', { name: 'Госномер крупным планом', exact: true })
  await pickFromGallery(plateCard, plateFile)
  const recognizeButton = plateCard.locator('.plate-ocr button').first()
  await recognizeButton.click()
  const recognition = await Promise.race([
    plateCard.getByText(/Распознано:/).waitFor({ timeout: 60_000 }).then(() => 'recognized'),
    plateCard.getByText(/OCR прочитал:|Не удалось уверенно прочитать номер|Распознавание недоступно/).waitFor({ timeout: 60_000 }).then(() => 'unavailable'),
  ]).catch(async error => {
    throw new Error(`${error}; OCR status: ${await recognizeButton.textContent()}`)
  })
  const ocrResult = await plateCard.locator('.plate-ocr [role="status"]').last().textContent()
  assert.equal(recognition, 'recognized', `local OCR should return a plate candidate for a clear synthetic plate: ${ocrResult}`)
  assert.match(ocrResult ?? '', /Распознано: А123ВС96/, `OCR candidate should match the manual value: ${ocrResult}`)
  assert.ok(/Совпадает с номером в заявке|Низкая уверенность/.test(ocrResult ?? ''), `OCR should show comparison or uncertainty: ${ocrResult}`)
  assert.ok(externalRequests.every(url => url.startsWith('https://nominatim.openstreetmap.org/')), 'only the disclosed reverse-geocoding request may leave the app')
  await page.getByRole('button', { name: 'Сохранить черновик', exact: true }).click()
  await page.getByText('Черновик сохранён в вашем личном кабинете.', { exact: true }).waitFor()
  await page.locator('dd.plate').waitFor()
  assert.equal(await page.locator('dd.plate').textContent(), 'А123ВС96')
  releaseList()
  await page.unrouteAll({ behavior: 'wait' })
  await page.getByRole('button', { name: 'Редактировать черновик', exact: true }).click()
  await page.getByLabel('Госномер, указанный вами').fill('А001АА00')
  await page.getByLabel('Адрес наблюдения').fill('Тестовый город, Примерная улица, 2')
  await page.getByRole('button', { name: 'Сохранить изменения', exact: true }).click()
  await page.locator('dd.plate').filter({ hasText: 'А001АА00' }).waitFor()
  await page.getByRole('link', { name: 'Посмотреть фото', exact: true }).click()
  assert.equal(await page.evaluate(() => document.activeElement?.id), 'evidence-heading')

  const widePreview = page.getByRole('img', { name: 'Общий план, загружено вами', exact: true })
  const platePreview = page.getByRole('img', { name: 'Госномер крупным планом, загружено вами', exact: true })
  await widePreview.waitFor()
  await platePreview.waitFor()
  await widePreview.evaluate(image => image.decode())
  await platePreview.evaluate(image => image.decode())
  assert.ok(await widePreview.evaluate(image => image.complete && image.naturalWidth > 0))
  assert.ok(await platePreview.evaluate(image => image.complete && image.naturalWidth > 0))
  await page.getByRole('button', { name: 'Удалить общий план', exact: true }).click()
  await page.getByRole('button', { name: 'Подтвердить удаление', exact: true }).click()
  const wideCard = page.getByRole('article').filter({ has: page.getByRole('heading', { name: 'Общий план', exact: true }) })
  await pickFromGallery(wideCard)
  await wideCard.getByRole('button', { name: 'Загрузить общий план', exact: true }).click()
  await widePreview.waitFor()
  await page.reload()
  await page.locator('dd.plate').waitFor()
  assert.equal(await page.locator('dd.plate').textContent(), 'А001АА00')
  await widePreview.waitFor()
  await platePreview.waitFor()
  await page.getByRole('button', { name: 'Проверить обращение', exact: true }).click()
  await page.getByText(/Заведомо ложный донос о преступлении/).waitFor()
  const checkbox = page.getByRole('checkbox', { name: 'Я проверил(а) материалы и указываю только то, что наблюдал(а) лично', exact: true })
  const confirm = page.getByRole('button', { name: 'Подтвердить и подготовить пакет', exact: true })
  await checkbox.waitFor()
  assert.ok(await confirm.isDisabled())
  await checkbox.check()
  await confirm.click()
  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Скачать ZIP', exact: true }).click()
  assert.match((await download).suggestedFilename(), /\.zip$/)
  const officialIntake = page.getByRole('link', { name: 'Открыть приём обращений МВД', exact: true })
  assert.ok(await officialIntake.isVisible())
  assert.equal(await officialIntake.getAttribute('href'), 'https://мвд.рф/request_main')
  await page.getByRole('button', { name: 'Отметить, что обращение отправлено', exact: true }).click()
  await page.getByRole('button', { name: 'Сохранить отметку', exact: true }).click()
  await page.getByRole('button', { name: 'Отметить, что ответ получен', exact: true }).click()
  await page.getByRole('button', { name: 'Сохранить отметку', exact: true }).click()
  await page.getByText('Получение ответа отмечено', { exact: true }).first().waitFor()
  assert.equal(await page.evaluate(() => Object.keys(localStorage).length), 0)
  assert.ok((await context.cookies()).some(cookie => cookie.httpOnly && cookie.sameSite === 'Lax'))
  await page.getByRole('button', { name: 'Выйти', exact: true }).click()
  await page.getByRole('heading', { name: 'Войти в кабинет' }).waitFor()
  await page.goto(`${baseURL}/cases`)
  await page.getByRole('heading', { name: 'Войти в кабинет' }).waitFor()
  assert.deepEqual(errors, [])
  console.log('PASS: mobile browser registration → denied GPS/manual address → delayed navigation → create/edit → private photos → delete/reupload → reload → review → ZIP → manual statuses → logout; no JS errors')
} finally {
  await browser.close()
}
