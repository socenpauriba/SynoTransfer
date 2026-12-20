// Keep name, length, first block and tail identical. Change one byte
// in the untransmitted middle and assert that it never reaches the network.
const { chromium, sign, cfg } = require('./browser-fixture.cjs')
const assert = require('node:assert/strict')
const crypto = require('node:crypto')
const chunk = 4 * 1024 * 1024
async function run() {
  const browser = await chromium.launch({
    channel: process.env.ST_BROWSER_CHANNEL || undefined,
    headless: true,
  })
  try {
    const owner = await browser.newPage()
    await owner.goto(cfg.panelURL)
    await sign(owner, 'publisher')
    await owner.goto(cfg.panelURL + '/#new/request')
    await owner.locator('[name=title]').fill('Represa de la sessió')
    await owner.locator('#compose button[type=submit]').click()
    const url = await owner.locator('.link-field input').inputValue()
    const guest = await browser.newContext()
    const first = await guest.newPage()
    const correct = crypto.randomBytes(2 * chunk + 451)
    const wrong = Buffer.from(correct)
    wrong[chunk + 75] ^= 2
    const input = (buffer) => ({ name: 'rodatge.bin', mimeType: 'application/octet-stream', buffer })
    const sent = []
    let gotSecond
    const intercepted = new Promise((resolve) => (gotSecond = resolve))
    await first.route('**/uploads/*', (r) => {
      const req = r.request()
      if (req.method() !== 'PATCH') return r.continue()
      const offset = Number(req.headers()['upload-offset'])
      if (offset === chunk) {
        gotSecond()
        return r.abort('failed')
      }
      sent.push(offset)
      return r.continue()
    })
    await first.goto(url)
    await first.locator('[data-files]').setInputFiles(input(correct))
    await first.locator('#contribute [type=submit]').click()
    await Promise.race([
      intercepted,
      new Promise((_, reject) => setTimeout(() => reject(new Error('missing second block')), 12000).unref()),
    ])
    await first.locator('[data-do=pause]').click()
    await first.locator('[data-do=resume]').waitFor()
    await first.close()
    const again = await guest.newPage()
    again.on('request', (req) => {
      if (req.method() === 'PATCH') sent.push(Number(req.headers()['upload-offset']))
    })
    await again.goto(url)
    const reselect = async (file) => {
      const event = again.waitForEvent('filechooser')
      await again.locator('[data-do=choose]').click()
      await (await event).setFiles(input(file))
    }
    await reselect(wrong)
    await again.locator('.job.failed .reason').waitFor({ timeout: 8000 })
    assert.deepEqual(sent, [0])
    await reselect(correct)
    await again.locator('.job.done').waitFor({ timeout: 20000 })
    const result = await again.locator('.job.done code').last().textContent()
    assert.equal(result, crypto.createHash('sha256').update(correct).digest('hex'))
    assert.deepEqual(sent, [0, chunk, chunk * 2])
    console.log('OK Chrome · pause, reopen, reject similar wrong file, resume from committed offset')
  } finally {
    await browser.close()
  }
}
run().catch((e) => {
  console.error(
    e.name,
    e.message.split('\n')[0].replace(/https?:\/\/[^ ]+/g, '[URL]'),
    e.stack?.split('\n').find((row) => row.includes('resume.cjs:')),
  )
  process.exit(1)
})
