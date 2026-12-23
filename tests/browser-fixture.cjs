const { chromium } = require('playwright')
const fs = require('node:fs'),
  crypto = require('node:crypto')
const folder = process.argv[2] || '.local/sandbox'
const cfg = JSON.parse(fs.readFileSync(folder + '/config.local.json'))
cfg.singleDomain = !cfg.panelURL
cfg.panelURL ||= cfg.publicURL
if (
  cfg.mode !== 'sandbox' ||
  ![cfg.publicURL, cfg.panelURL].every((s) => /^http:\/\/127\.0\.0\.1:\d+$/.test(s))
)
  throw new Error('Loopback sandbox required')
const dir = process.env.ST_CAPTURE_DIR
if (dir) fs.mkdirSync(dir, { recursive: true, mode: 0o700 })
const totp = (secret) => {
  let bits = Array.from(secret, (c) =>
    'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(c).toString(2).padStart(5, '0'),
  ).join('')
  const binary = Buffer.from(bits.match(/.{8}/g).map((s) => parseInt(s, 2)))
  const time = Buffer.alloc(8)
  time.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)))
  const h = crypto.createHmac('sha1', binary).update(time).digest()
  return String((h.readUInt32BE(h[19] & 15) & 0x7fffffff) % 1000000).padStart(6, '0')
}
async function shot(p, n) {
  await p.evaluate(() => document.fonts.ready)
  if (await p.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1))
    throw new Error('Horizontal overflow in ' + n)
  if (!dir) return
  await p.mouse.move(1, 1)
  await p.screenshot({
    path: dir + '/' + n + '.png',
    animations: 'disabled',
    mask: [p.locator('.link-field input:visible')],
    maskColor: '#e7ece9',
  })
  console.log('saved', n)
}
async function sign(p, name) {
  await p.locator('[name=user]').fill(name)
  await p.locator('[name=password]').fill(fs.readFileSync(folder + '/' + name + '.key', 'utf8').trim())
  await p.locator('#login [type=submit]').click()
  await p.locator('input[name=code], input[name=enrollment]').waitFor()
  if (await p.locator('input[name=enrollment]').count()) {
    const code = fs.readFileSync(folder + '/' + name + '.enroll.key', 'utf8').trim()
    await shot(p, 'alta-' + name)
    await p.locator('input[name=enrollment]').fill(code)
    await p.locator('#login [type=submit]').click()
    await p.locator('input[name=code]').waitFor()
  }
  const secretFile = folder + '/' + name + '.totp.key'
  if (await p.locator('.enroll code').count())
    fs.writeFileSync(secretFile, await p.locator('.enroll code').textContent(), { mode: 0o600 })
  const secret = fs.readFileSync(secretFile, 'utf8').trim()
  for (let i = 0; i < 2; ++i) {
    await p.locator('input[name=code]').fill(totp(secret))
    const wait = p.waitForResponse((r) => r.url().endsWith('/api/factor'))
    await p.locator('#login [type=submit]').click()
    if ((await wait).status() === 409) {
      await p.waitForTimeout(1000 * (31 - (Math.floor(Date.now() / 1000) % 30)))
      continue
    }
    break
  }
  await p.locator('#workspace h1').waitFor({ timeout: 8000 })
}
module.exports = { chromium, sign, shot, cfg, folder }
