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

async function configureSourceDiscovery(p) {
  const discover = p.locator('[name=autoSources]')
  const exclude = p.locator('[name=excludedSources]')
  assert.ok(await p.locator('[name=autoShares]').isChecked())
  assert.ok(!(await discover.isChecked()))
  assert.ok(await exclude.isHidden())
  await discover.check()
  await exclude.fill('/Clients/Intern')
  await discover.uncheck()
  assert.ok(await exclude.isHidden())
  await discover.check()
  assert.equal(await exclude.inputValue(), '/Clients/Intern')
  const saved = p.waitForResponse(
    (r) => r.url().endsWith('/api/admin') && r.request().method() === 'POST',
  )
  await p.locator('#settings [type=submit]').click()
  assert.ok((await saved).ok())
  await p.getByText('S’han desat els canvis.', { exact: true }).waitFor()
  await p.reload()
  await exclude.waitFor()
  assert.ok(await discover.isChecked())
  assert.equal(await exclude.inputValue(), '/Clients/Intern')
  await shot(p, 'deteccio-carpetes')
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
      ['admin/team', '[data-enroll]'],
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
      if (key === 'admin/storage') await configureSourceDiscovery(p)
      if (key === 'admin/policies') {
        assert.ok(await p.locator('[name=requestPermanent]').isChecked())
        assert.ok(!(await p.locator('[name=sendPermanent]').isChecked()))
        assert.ok(!(await p.locator('[name=sharePermanent]').isChecked()))
        await p.locator('[name=sendPermanent]').check()
        await p.locator('[name=sharePermanent]').check()
        await p.locator('#settings [type=submit]').click()
        await p.getByText('S’han desat els canvis.', { exact: true }).waitFor()
        await shot(p, 'politiques-caducitat')
      }
      if (key === 'admin/team') {
        await shot(p, 'equip')
        const waiting = await p.locator('[data-enroll]').count()
        await p.locator('[data-enroll]').first().click()
        const valid = /^([A-Z2-7]{4}-){3}[A-Z2-7]{4}$/.test(await p.locator('dialog .link-field input').inputValue())
        assert.ok(valid, 'Invalid setup code format')
        await shot(p, 'codi-alta')
        await p.keyboard.press('Escape')
        await p.locator('dialog').waitFor({ state: 'detached' })
        await p
          .locator('[data-enroll]')
          .nth(waiting - 1)
          .waitFor()
      }
      if (key === 'nas') {
        await p.locator('.browser-name').filter({ hasText: 'Clients' }).waitFor()
        await p.locator('.browser-name').first().click()
        await p.locator('.browser-name').filter({ hasText: 'Projecte' }).waitFor()
        await shot(p, 'explorador')
      }
      console.log('screen', key)
    }
    await p.goto(cfg.panelURL + '/#new/send')
    await p.locator('#compose [name=title]').fill('Dossier de producció')
    assert.ok(!(await p.locator('[name=permanent]').isChecked()))
    await p.locator('[name=permanent]').check()
    assert.ok(await p.locator('[name=days]').isDisabled())
    assert.ok(await p.locator('[data-permanent-info]').isVisible())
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
    const lifetime = p.locator('.facts').getByText('Sense caducitat', { exact: true })
    await lifetime.waitFor()
    await p.locator('[data-extend]').click()
    const edit = p.locator('dialog')
    assert.ok(await edit.locator('[name=permanent]').isChecked())
    await edit.locator('[name=permanent]').uncheck()
    await edit.locator('[name=days]').fill('3')
    await edit.locator('.primary').click()
    await lifetime.waitFor({ state: 'hidden' })
    await p.locator('[data-extend]').click()
    assert.equal(await edit.locator('[name=days]').inputValue(), '3')
    await edit.locator('[name=permanent]').check()
    await shot(p, 'canvia-caducitat')
    await edit.locator('.primary').click()
    await lifetime.waitFor()
    assert.equal(await p.locator('.link-field input').inputValue(), u)
    // On one host, exercise a recipient tab next to a signed-in dashboard.
    const client = cfg.singleDomain
      ? await c.newPage()
      : await browser.newPage({ viewport: { width: 1380, height: 820 } })
    listen(client)
    await client.goto(u)
    await client.locator('.download-list').waitFor()
    assert.equal(await client.locator('.expiry').innerText(), 'Sense caducitat')
    await checkFooter(client, false)
    if (cfg.singleDomain) {
      const link = new URL(u)
      assert.equal(link.origin, cfg.panelURL)
      assert.match(link.pathname, /^\/l\/[0-9a-f]{32}$/)
      const cookieNames = async (path) => (await c.cookies(cfg.panelURL + path)).map((item) => item.name).sort()
      assert.deepEqual(await cookieNames('/team/api/me'), ['st_device', 'st_team'])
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
    await p.locator('#compose [name=permanent]').check()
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
    assert.equal(await client.locator('.expiry').innerText(), 'No expiry')
    assert.equal(await client.locator('.wordmark').innerText(), 'SynoTransfer')
    await client.locator('[name=answer0]').fill('Session 095')
    await client
      .locator('[data-files]')
      .setInputFiles([
        { name: 'one.txt', mimeType: 'text/plain', buffer: Buffer.from('one') },
        { name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from('two') },
      ])
    await client.locator('#contribute [type=submit]').click()
    await client.locator('.job.done').nth(1).waitFor({ timeout: 20000 })
    await p.locator('#incoming [data-phase=saved]').nth(1).waitFor()
    assert.ok((await p.locator('#incoming').innerText()).includes('Session 095'))
    await p.setViewportSize({ width: 360, height: 800 })
    await shot(p, 'recepcio-mobil')
    await p.locator('#incoming a[href^="#links/"]').click()
    await p.locator('.delivery-view').waitFor()
    const delivery = p.url()
    assert.match(delivery, /#links\/[a-f0-9]{32}\/[a-f0-9]{32}$/)
    const adminUrl = cfg.panelURL + (cfg.singleDomain ? '/team' : '') + '/api/admin'
    let summary
    for (let attempt = 0; attempt < 30; attempt++) {
      const { mail } = await (await c.request.get(adminUrl)).json()
      const received = mail.filter((m) => m.kind === 'received')
      assert.ok(received.length <= 1)
      if (received[0]?.status === 'captured') {
        summary = await (await c.request.get(adminUrl + '/mail/' + received[0].id)).json()
        break
      }
      await p.waitForTimeout(200)
    }
    assert.ok(summary?.text.includes(delivery) && summary.html.includes(delivery))
    assert.ok(summary.text.includes('2 de 2') && !summary.text.includes(r))
    const signedOut = await browser.newPage()
    await signedOut.goto(delivery)
    await signedOut.locator('#login').waitFor()
    assert.equal(await signedOut.locator('#incoming').count(), 0)
    await signedOut.close()
    await p.reload()
    await p.locator('[data-received="all"]').waitFor()
    assert.equal(await p.locator('.received').count(), 1)
    assert.ok(await p.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
    await shot(p, 'lliurament-privat-mobil')
    const file = p.waitForEvent('download')
    await p.locator('[data-phase=saved]').filter({ hasText: 'one.txt' }).locator('[data-received]').click()
    assert.equal(require('node:fs').readFileSync(await (await file).path(), 'utf8'), 'one')
    const zip = p.waitForEvent('download')
    await p.locator('[data-received="all"]').click()
    const bytes = require('node:fs').readFileSync(await (await zip).path())
    assert.equal(bytes.readUInt32LE(0), 0x04034b50)
    assert.ok(bytes.includes('one.txt') && bytes.includes('notes.txt'))
    await p.setViewportSize({ width: 1380, height: 890 })
    await shot(p, 'lliurament-privat')
    await p.locator('.delivery-view > .backlink').click()
    await p.locator('[data-edit]').click()
    assert.ok(await p.locator('dialog [name=notify]').isChecked())
    await p.locator('dialog [name=notify]').uncheck()
    await p.locator('dialog .primary').click()
    await p.locator('dialog').waitFor({ state: 'detached' })
    console.log('private batch, individual download, ZIP, mobile, notification settings OK')
    console.log('request, password, form, delivery, live panel, inherited branding, English OK')
    await p.goto(cfg.panelURL + '/#new/share')
    await p.locator('[name=title]').fill('Pressupost')
    await p.locator('[data-choose]').first().click()
    await p.locator('.browser-name').first().click()
    await p.locator('.browser-line').filter({ hasText: 'Originals' }).locator('[type=checkbox]').check()
    await p.locator('.selection-bar button').click()
    await p.locator('[name=mode]').selectOption('manual')
    assert.ok(await p.locator('[name=includeNew]').isChecked())
    await p.locator('#compose [name=permanent]').check()
    await p.locator('#compose button[type=submit]').click()
    await p.locator('.link-field input').waitFor()
    const sh = await p.locator('.link-field input').inputValue()
    await client.goto(sh)
    await client.locator('.download-line').first().waitFor()
    assert.equal(await client.locator('.expiry').innerText(), 'Sense caducitat')
    console.log('original, default include-new, manual share OK')
    await p.goto(cfg.panelURL + '/#new/share')
    await p.locator('[name=title]').fill('Catàleg')
    await p.locator('[data-choose]').first().click()
    await p.locator('.browser-line').filter({ hasText: 'Clients' }).locator('[type=checkbox]').check()
    await p.locator('.selection-bar button').click()
    await p.locator('#compose button[type=submit]').click()
    const catalog = await p.locator('.link-field input').inputValue()
    await client.goto(catalog)
    await client.locator('.download-line').first().waitFor()
    assert.deepEqual(await client.locator('.download-line strong').allTextContents(), ['Clients/cataleg.txt'])
    await p.goto(cfg.panelURL + '/#new/request')
    await p.locator('[data-dest]').click()
    await p.locator('.browser-name').first().waitFor()
    assert.equal(await p.locator('.browser-name').filter({ hasText: 'Clients' }).count(), 0)
    console.log('read-only NAS source, administrative exclusion and separate destinations OK')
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
