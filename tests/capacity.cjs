const { chromium, sign, shot, cfg } = require('./browser-fixture.cjs')
const assert = require('node:assert/strict')
const crypto = require('node:crypto')
const fs = require('node:fs')

async function run() {
  const mib = 2 ** 20
  assert.equal(cfg.capacity, 4 * mib, 'Use a separate empty sandbox with a 4 MiB spool')
  const browser = await chromium.launch({
    channel: process.env.ST_BROWSER_CHANNEL || undefined,
    headless: true,
  })
  let unblock
  try {
    const owner = await browser.newPage()
    const client = await browser.newPage({ viewport: { width: 414, height: 910 }, acceptDownloads: true })
    const errors = []
    for (const p of [owner, client]) p.on('pageerror', (err) => errors.push(err.name))
    await owner.goto(cfg.panelURL)
    await sign(owner, 'admin')
    await owner.goto(cfg.panelURL + '/#admin/storage')
    const form = owner.locator('.admin-form')
    await form.locator('[name=maxBatch]').fill('14')
    await Promise.all([
      owner.waitForResponse(
        (r) => r.request().method() === 'POST' && r.url().endsWith('/api/admin') && r.status() === 200,
      ),
      form.locator('button[type=submit]').click(),
    ])
    await owner.goto(cfg.panelURL + '/#new/request')
    const request = owner.locator('#compose')
    await request.locator('[name=title]').fill('Material per al muntatge')
    assert.equal(await request.locator('[name=maxBatch]').inputValue(), '14')
    await request.locator('button[type=submit]').click()
    await client.goto(await owner.locator('.link-field input').inputValue())
    const files = ['Seqüència A.mov', 'Seqüència B.mov', 'Seqüència C.mov', 'Seqüència D.mov'].map(
      (name, i) => ({
        name,
        mimeType: 'application/octet-stream',
        buffer: crypto.randomBytes(2 * mib + i + 1),
      }),
    )
    const hold = new Promise((done) => {
      unblock = done
    })
    let writes = 0,
      delayed = 0
    client.on('response', (r) => {
      if (r.status() === 507 && r.url().endsWith('/proof')) delayed++
    })
    await client.route('**/uploads/*', async (r) => {
      if (r.request().method() === 'PATCH') {
        writes++
        if (writes === 1) await hold
      }
      await r.continue()
    })
    await client.locator('[data-files]').setInputFiles(files)
    await client.locator('#contribute [type=submit]').click()
    const waiting = client.locator('.job').filter({ hasText: 'Esperant espai' })
    await waiting.nth(1).waitFor()
    const metrics = async () =>
      owner.evaluate(
        async () => await (await fetch('/api/admin/metrics', { headers: { 'X-ST': '1' } })).json(),
      )
    const initial = await metrics()
    assert.ok(initial.reserved > 2 * mib && initial.reserved < 4 * mib)
    assert.equal(initial.files, 4)
    assert.equal(writes, 1)
    const delayedFile = await waiting.first().locator('strong').innerText()
    await waiting.first().locator('[data-do=pause]').click()
    await client.locator('[data-do=resumeAll]').waitFor()
    await shot(client, 'esperant-espai')
    unblock()
    await client.locator('.job.done').nth(1).waitFor()
    assert.ok((await client.locator('.job.attention').textContent()).includes(delayedFile))
    await client.locator('[data-do=resumeAll]').click()
    await client.locator('.job.done').nth(3).waitFor({ timeout: 45000 })
    const resultPromise = client.waitForEvent('download')
    await client.locator('[data-do=receipts]').click()
    const receipts = JSON.parse(fs.readFileSync(await (await resultPromise).path()))
    assert.equal(writes, 4)
    assert.ok(delayed >= 2)
    assert.equal((await metrics()).reserved, 0)
    assert.equal(receipts.length, 4)
    for (const f of files)
      assert.equal(
        receipts.find((r) => r.name === f.name).sha256,
        crypto.createHash('sha256').update(f.buffer).digest('hex'),
      )
    assert.deepEqual(errors, [])
    console.log(
      'OK Chrome, four files > 8 MiB through 4 MiB, pause while waiting, four verified writes, no duplicate',
    )
  } finally {
    unblock?.()
    await browser.close()
  }
}
run().catch((e) => {
  console.error(
    e.name,
    e.message.split('\n')[0].replace(/https?:\/\/[^ ]+/g, '[URL]'),
    e.stack?.split('\n').find((row) => row.includes('capacity.cjs:')),
  )
  process.exit(1)
})
