const { chromium, sign, shot, cfg } = require('./browser-fixture.cjs')
const assert = require('node:assert/strict')
const crypto = require('node:crypto')

async function checkFooter(tab, dashboard) {
  const footer = tab.locator('footer')
  const repo = footer.locator('a.source-repo')
  await repo.waitFor()
  assert.equal(await repo.getAttribute('href'), 'https://github.com/socenpauriba/SynoTransfer')
  assert.equal(await repo.locator('img').getAttribute('src'), '/assets/github.svg')
  assert.equal(await footer.locator('a[href="/source"]').count(), 0)
  assert.equal(await footer.locator(':scope > a').count(), 2)
  assert.equal(await footer.locator('a[href="/license"]').count(), 1)
  const credits = footer.locator('.project-credits')
  assert.equal(await credits.count(), Number(dashboard))
  if (dashboard) {
    assert.equal(
      await credits.getByText('Pau Riba', { exact: true }).getAttribute('href'),
      'https://pauriba.cat/',
    )
    assert.equal(
      await credits.getByText('Nuvol.cat', { exact: true }).getAttribute('href'),
      'https://nuvol.cat/',
    )
  }
  for (const link of await footer.locator('a[href^="https://"]').all()) {
    assert.equal(await link.getAttribute('target'), '_blank')
    assert.match(await link.getAttribute('rel'), /\bnoreferrer\b/)
  }
}

async function run() {
  const browser = await chromium.launch({
    channel: process.env.ST_BROWSER_CHANNEL || undefined,
    headless: true,
  })
  const failures = []
  try {
    const c = await browser.newContext({ viewport: { width: 1440, height: 910 }, acceptDownloads: true })
    const p = await c.newPage()
    const listen = (tab) => {
      tab.setDefaultTimeout(7500)
      tab.on('pageerror', (e) => failures.push(e.message.slice(0, 100)))
      tab.on('response', (r) => {
        if (r.status() >= 400 && ![401].includes(r.status()))
          console.log('HTTP', r.status(), new URL(r.url()).pathname.replace(/[a-f0-9]{32}/g, 'ID'))
      })
    }
    listen(p)
    await p.goto(cfg.panelURL)
    await checkFooter(p, false)
    await sign(p, 'admin')
    await checkFooter(p, true)
    for (const [key, what] of [
      ['admin', '[name=brand_name]'],
      ['admin/policies', '.policy'],
      ['admin/storage', '[name=roots]'],
      ['admin/mail', '[name=provider]'],
      ['admin/pendingFiles', '.admin-form'],
      ['activity', '#events'],
      ['account', '#prefs'],
      ['nas', '.browser-name'],
    ]) {
      await p.goto(cfg.panelURL + '/#' + key)
      await p.locator(what).first().waitFor()
      if (key === 'admin') await shot(p, 'marca')
      if (key === 'nas') {
        await p.locator('.browser-name').first().click()
        await p.locator('.browser-name').filter({ hasText: 'Projecte' }).waitFor()
        await shot(p, 'explorador')
      }
      console.log('screen', key)
    }
    await p.goto(cfg.panelURL + '/#new/send')
    await p.locator('#compose [name=title]').fill('Dossier de producció')
    const sample = crypto.randomBytes(4194304 + 20064)
    await p
      .locator('[data-files]')
      .setInputFiles([{ name: 'Dossier.bin', mimeType: 'application/octet-stream', buffer: sample }])
    await p.locator('[name=message]').fill('Et passo el material de la sessió.')
    await p.locator('[data-brand]').click()
    await p.locator('[name=brand_name]').fill('Estudi Far')
    await p.locator('[name=brand_accent]').fill('#943e28')
    await p.locator('[name=brand_layout]').selectOption('compact')
    await p.locator('#brand-form button[type=submit]').click()
    await shot(p, 'enviament')
    await p.locator('#compose button[type=submit]').click()
    await p.locator('.link-field input').waitFor({ timeout: 20000 })
    const u = await p.locator('.link-field input').inputValue()
    // On one host, exercise a recipient tab next to a signed-in dashboard.
    const client = cfg.singleDomain
      ? await c.newPage()
      : await browser.newPage({ viewport: { width: 1380, height: 820 } })
    listen(client)
    await client.goto(u)
    await client.locator('.download-list').waitFor()
    await checkFooter(client, false)
    if (cfg.singleDomain) {
      const link = new URL(u)
      assert.equal(link.origin, cfg.panelURL)
      assert.match(link.pathname, /^\/l\/[0-9a-f]{32}$/)
      const cookieNames = async (path) => (await c.cookies(cfg.panelURL + path)).map((item) => item.name)
      assert.deepEqual(await cookieNames('/team/api/me'), ['st_team'])
      assert.deepEqual(await cookieNames('/api' + link.pathname + '/view'), ['st_guest'])
      assert.deepEqual(await cookieNames(link.pathname), [])
      assert.equal((await c.request.get(cfg.panelURL + '/team/api/me')).status(), 200)
      assert.equal((await c.request.get(cfg.panelURL + '/api/me')).status(), 404)
      const fresh = await browser.newContext()
      try {
        assert.equal((await fresh.request.get(cfg.panelURL + '/team/api/me')).status(), 401)
        const recipient = await fresh.newPage()
        await recipient.goto(u)
        await recipient.locator('.download-list').waitFor()
        assert.equal((await fresh.request.get(cfg.panelURL + '/team/api/me')).status(), 401)
      } finally {
        await fresh.close()
      }
    }
    assert.equal(await client.locator('.wordmark').innerText(), 'Estudi Far')
    await shot(client, 'marca-client')
    const dl = client.waitForEvent('download')
    await client.locator('.downloads .btn.primary').click()
    const down = await dl
    assert.ok(
      require('node:fs')
        .readFileSync(await down.path())
        .equals(sample),
    )
    console.log('send, download, bytes, specific branding OK')
    await p.goto(cfg.panelURL + '/#new/request')
    await p.locator('[name=title]').fill('Fotografies del rodatge')
    await p.locator('[data-dest]').click()
    await p.locator('.browser-name').first().click()
    await p.locator('.browser-name').filter({ hasText: 'Projecte' }).click()
    await p.locator('.selection-bar button').click()
    await p.locator('details.fold summary').click()
    await p.locator('[data-add]').click()
    await p.locator('[name=question]').fill('Referència de la sessió')
    await p.locator('[name=required]').check()
    await p.locator('[name=protection]').selectOption('password')
    await p.locator('[name=password]').fill('temporary-test-only')
    await p.locator('[name=language]').selectOption('en')
    await p.locator('details.fold summary').click()
    await p.evaluate(() => window.scrollTo(0, 0))
    await shot(p, 'demana')
    await p.locator('#compose button[type=submit]').click()
    await p.locator('.link-field input').waitFor()
    const r = await p.locator('.link-field input').inputValue()
    await client.goto(r)
    await client.locator('#access [name=password]').fill('temporary-test-only')
    await client.locator('#access .primary').click()
    await client.locator('#contribute').waitFor()
    assert.equal(await client.locator('html').getAttribute('lang'), 'en')
    assert.equal(await client.locator('.wordmark').innerText(), 'SynoTransfer')
    await client.locator('[name=answer0]').fill('Session 095')
    await client
      .locator('[data-files]')
      .setInputFiles({ name: 'one.txt', mimeType: 'text/plain', buffer: Buffer.from('one') })
    await client.locator('#contribute [type=submit]').click()
    await client.locator('.job.done').waitFor({ timeout: 20000 })
    await p.locator('#incoming [data-phase=saved]').waitFor()
    assert.ok((await p.locator('#incoming').innerText()).includes('Session 095'))
    await p.setViewportSize({ width: 360, height: 800 })
    await shot(p, 'recepcio-mobil')
    await p.setViewportSize({ width: 1380, height: 890 })
    console.log('request, password, form, delivery, live panel, inherited branding, English OK')
    await p.goto(cfg.panelURL + '/#new/share')
    await p.locator('[name=title]').fill('Pressupost')
    await p.locator('[data-choose]').first().click()
    await p.locator('.browser-name').first().click()
    await p.locator('.browser-line').filter({ hasText: 'Originals' }).locator('[type=checkbox]').check()
    await p.locator('.selection-bar button').click()
    await p.locator('[name=mode]').selectOption('manual')
    assert.ok(await p.locator('[name=includeNew]').isChecked())
    await p.locator('#compose button[type=submit]').click()
    await p.locator('.link-field input').waitFor()
    const sh = await p.locator('.link-field input').inputValue()
    await client.goto(sh)
    await client.locator('.download-line').first().waitFor()
    console.log('original, default include-new, manual share OK')
    assert.equal(failures.length, 0)
  } finally {
    console.log('client errors', failures)
    await browser.close()
  }
}
run().catch((e) => {
  console.error(e.name, e.message.split('\n')[0].replace(/https?:\/\/[^ ]+/g, '[URL]'))
  process.exit(1)
})
