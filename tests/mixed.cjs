const { chromium, sign, shot, cfg } = require('./browser-fixture.cjs')
const assert = require('node:assert/strict')
const crypto = require('node:crypto')
const fs = require('node:fs')
const post = async (page, endpoint, data) => {
  const res = await page.request.post(cfg.panelURL + endpoint, {
    data,
    headers: { Origin: cfg.panelURL, 'X-ST': '1' },
  })
  assert.equal(res.status(), 200)
  return res.json()
}
async function run() {
  const browser = await chromium.launch({
    channel: process.env.ST_BROWSER_CHANNEL || undefined,
    headless: true,
  })
  const failures = []
  try {
    const owner = await browser.newPage({ viewport: { width: 1380, height: 1000 } })
    const admin = await browser.newPage()
    const client = await browser.newPage({ viewport: { width: 1450, height: 1010 }, acceptDownloads: true })
    for (const p of [owner, admin, client]) {
      p.setDefaultTimeout(15500)
      p.on('pageerror', (err) => failures.push(err.name))
    }
    await owner.goto(cfg.panelURL)
    await sign(owner, 'editor')
    await owner.goto(cfg.panelURL + '/#new/request')
    await owner.locator('#compose [name=title]').fill('Material del rodatge')
    await owner.locator('#compose button[type=submit]').click()
    const link = await owner.locator('.link-field input').inputValue()
    await client.goto(link)
    const sizes = [321000, 231089, 135200]
    const names = ['01 · Guió.pdf', '02 · Cartell.tif', '03 · Fotogrames.zip']
    const inputs = names.map((name, i) => ({
      name,
      mimeType: 'application/octet-stream',
      buffer: crypto.randomBytes(sizes[i]),
    }))
    let release
    const pause = new Promise((done) => {
      release = done
    })
    const attempts = [0, 0, 0]
    await client.route('**/uploads/*', async (r) => {
      if (r.request().method() !== 'PATCH') return r.continue()
      const n = sizes.indexOf(r.request().postDataBuffer().length)
      attempts[n]++
      if (n === 1 && attempts[n] === 1) return r.fulfill({ status: 460, json: { error: 'checksum' } })
      if (n === 2) await pause
      return r.continue()
    })
    await client.locator('[name=name]').fill('Estudi Far')
    await client.locator('[data-files]').setInputFiles(inputs)
    await client.locator('#contribute [type=submit]').click()
    await client.locator('.job.done').waitFor()
    await owner.locator('#incoming [data-phase=saved]').waitFor()
    assert.equal(await owner.locator('#incoming [data-phase=uploading]').count(), 2)
    assert.equal(await owner.locator('#incoming progress').getAttribute('value'), String(sizes[0]))
    assert.equal(await owner.locator('[data-stat=submissions]').textContent(), '1')
    assert.equal(await owner.locator('#incoming [data-path]').count(), 1)
    await shot(owner, 'recepcio-equip')
    await post(owner, '/api/disconnect', {})
    release()
    await client.locator('.job.failed').waitFor()
    await client.locator('.job.attention').waitFor()
    const originalReceipt = await client.locator('.job.done code').first().textContent()
    const field = client.locator('.job.done details')
    await field.locator('summary').click()
    assert.equal(await field.getAttribute('open'), '')
    await field.locator('summary').click()
    await client.evaluate(() => window.scrollTo(0, 0))
    await shot(client, 'estat-fitxers')
    await client.setViewportSize({ width: 390, height: 844 })
    await client.locator('[data-job=failed]').click()
    await client.locator('[data-job=failed][aria-pressed=true]').waitFor()
    assert.equal(await client.locator('.job').count(), 1)
    assert.ok((await client.locator('.job').innerText()).includes(names[1]))
    await shot(client, 'estat-mobil')
    await client.locator('[data-job=all]').click()
    await client.setViewportSize({ width: 1380, height: 950 })
    await owner.goto(cfg.panelURL)
    await sign(owner, 'editor')
    await client.locator('[data-do=retryAll]').click()
    await client.locator('.job.done').nth(1).waitFor()
    await client.reload()
    await client.locator('.job.attention').waitFor()
    assert.deepEqual(attempts, [1, 2, 1])
    await admin.goto(cfg.panelURL)
    await sign(admin, 'admin')
    await admin.goto(cfg.panelURL + '/#admin/pendingFiles')
    const item = client.locator('.job.attention')
    assert.ok((await item.textContent()).includes(names[2]))
    const match = admin.locator('.pending-row').filter({ hasText: names[2] }).first()
    await match.waitFor()
    assert.ok((await match.innerText()).includes('/Studio/Bústia'))
    await shot(admin, 'pendents')
    await match.locator('button').click()
    assert.ok((await admin.locator('dialog').innerText()).includes('/Studio/Bústia'))
    assert.ok((await admin.locator('dialog').innerText()).includes(names[2]))
    await admin.locator('[data-confirm]').click()
    await client.reload()
    await client.locator('.job.done').nth(2).waitFor({ timeout: 24000 })
    const download = client.waitForEvent('download')
    await client.locator('[data-do=receipts]').click()
    const result = await download
    const receipts = JSON.parse(fs.readFileSync(await result.path()))
    assert.equal(receipts.length, 3)
    assert.equal(receipts.find((f) => f.name === names[0]).receipt, originalReceipt)
    for (const f of inputs) {
      assert.equal(
        receipts.find((r) => r.name === f.name).sha256,
        crypto.createHash('sha256').update(f.buffer).digest('hex'),
      )
    }
    assert.deepEqual(attempts, [1, 2, 1])
    assert.deepEqual(failures, [])
    console.log('OK Chrome · mixed statuses, mobile filter, selective retry, reload, approval, JSON receipts')
  } finally {
    await browser.close()
  }
}
run().catch((e) => {
  console.error(
    e.name,
    e.message.split('\n')[0].replace(/https?:\/\/[^ ]+/g, '[URL]'),
    e.stack?.split('\n').find((row) => row.includes('mixed.cjs:')),
  )
  process.exit(1)
})
