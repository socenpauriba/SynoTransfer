// Run only on a sandbox with capture enabled. No real messages or NAS calls.
const { chromium, sign, cfg } = require('./browser-fixture.cjs')
const assert = require('node:assert/strict')
const axe = require.resolve('axe-core/axe.min.js')
const found = new Map()
let tested = 0

async function inspect(page, section, compact = false) {
  await page.evaluate(() => document.fonts.ready)
  const reports = await page.evaluate(async () => {
    const results = await axe.run(document, {
      runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'] },
      resultTypes: ['violations'],
    })
    return results.violations.map((r) => [
      r.id,
      r.nodes[0].target.join(' ').replace(/[a-f0-9]{32}/g, 'ID'),
      r.nodes[0].failureSummary.split('\n')[1]?.trim().slice(0, 125),
    ])
  })
  for (const [id, target, msg] of reports) found.set([id, target].join(' · '), [section, msg])
  const sizes = compact ? [320, 390, 768, 1024, 1440] : [360, 1440]
  for (const width of sizes) {
    await page.setViewportSize({ width, height: 890 })
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
    if (overflow > 1) found.set('overflow ' + section + ' ' + width, [section, overflow])
  }
  tested++
}
async function run() {
  const browser = await chromium.launch({
    channel: process.env.ST_BROWSER_CHANNEL || undefined,
    headless: true,
  })
  try {
    const owner = await browser.newPage({ viewport: { width: 1440, height: 890 } })
    await owner.addInitScript({ path: axe })
    await owner.goto(cfg.panelURL)
    await owner.locator('#login').waitFor()
    await inspect(owner, 'login', true)
    await sign(owner, 'admin')
    await inspect(owner, 'panel', true)
    await owner.locator('.rail [data-create]').click()
    await owner.locator('dialog').waitFor()
    await inspect(owner, 'create')
    await owner.keyboard.press('Escape')
    await owner.locator('dialog').waitFor({ state: 'detached' })
    assert.ok(await owner.locator('.rail [data-create]').evaluate((el) => el === document.activeElement))
    for (const [key, what] of Object.entries({
      admin: '[name=brand_name]',
      'admin/policies': '.policy',
      'admin/team': '[data-enroll]',
      'admin/storage': '[name=roots]',
      'admin/mail': '[name=provider]',
      'admin/pendingFiles': '#settings',
      activity: '#events',
      account: '#prefs',
      nas: '.browser-name',
      'new/send': '#picker',
      'new/share': '[name=mode]',
      'new/request': '[data-dest]',
    })) {
      await owner.goto(cfg.panelURL + '/#' + key)
      await owner.locator(what).first().waitFor()
      if (key === 'admin/storage') {
        await owner.locator('[name=autoSources]').check()
        await owner.locator('[name=excludedSources]').waitFor()
      }
      await inspect(owner, key, true)
    }
    await owner.locator('[name=title]').fill('Documentació del projecte')
    await owner.locator('[data-brand]').click()
    await inspect(owner, 'branding')
    await owner.keyboard.press('Escape')
    await owner.locator('#compose [type=submit]').click()
    const url = await owner.locator('.link-field input').inputValue()
    await inspect(owner, 'details', true)
    const guest = await browser.newPage()
    await guest.addInitScript({ path: axe })
    await guest.goto(url)
    await guest.locator('#contribute').waitFor()
    await inspect(guest, 'public', true)
    await guest
      .locator('[data-files]')
      .setInputFiles({ name: 'x'.repeat(156) + '.txt', mimeType: 'text/plain', buffer: Buffer.from('1') })
    await guest.locator('#contribute [type=submit]').click()
    await guest.locator('.job.done').waitFor()
    await inspect(guest, 'receipt', true)
    await owner.locator('#incoming [data-phase=saved]').waitFor({ timeout: 13500 })
    await inspect(owner, 'incoming', true)
    await owner.locator('#incoming a[href^="#links/"]').click()
    await owner.locator('.delivery-view [data-received="all"]').waitFor()
    await inspect(owner, 'private-delivery', true)
    await owner.goto(cfg.panelURL + '/#new/send')
    await owner.locator('#compose [name=title]').fill('Pressupost')
    await owner.locator('[name=protection]').selectOption('password')
    await owner.locator('[name=password]').fill('temporary-test-only')
    await owner.locator('[name=language]').selectOption('en')
    await owner
      .locator('[data-files]')
      .setInputFiles({ name: 'pressupost.txt', mimeType: 'text/plain', buffer: Buffer.from('test') })
    await owner.locator('#compose [type=submit]').click()
    const send = await owner.locator('.link-field input').inputValue()
    await guest.goto(send)
    await guest.locator('#access').waitFor()
    await inspect(guest, 'password')
    await guest.locator('#access [name=password]').fill('temporary-test-only')
    await guest.locator('#access .primary').click()
    await guest.locator('.download-line').waitFor()
    await inspect(guest, 'download', true)
    for (const [key, examples] of found) console.log(key, ...examples)
    console.log('Checked', tested, 'screens', found.size, 'issues')
    assert.equal(found.size, 0)
  } finally {
    await browser.close()
  }
}
run().catch((e) => {
  console.error(e.name, e.message.split('\n')[0].replace(/https?:\/\/[^ ]+/g, '[URL]'))
  process.exit(1)
})
