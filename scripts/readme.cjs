// Run from the repository root with Playwright and Chromium installed.
// The two README covers use the same font, logo and illustration as the app.
const { chromium } = require('playwright')
const { pathToFileURL } = require('node:url')
const { resolve } = require('node:path')
const asset = (name) => pathToFileURL(resolve('web', name)).href
const titles = {
  en: ['Send and<br>request files', 'For teams using a Synology NAS.', 'Self-hosted'],
  ca: [
    'Envia i demana<br>fitxers',
    'Per a equips que fan servir un NAS Synology.',
    'Allotjament propi',
  ],
}

async function render() {
  const browser = await chromium.launch({ channel: process.env.CHROME_CHANNEL || undefined })
  try {
    const page = await browser.newPage({ offline: true, viewport: { width: 1200, height: 630 } })
    await page.goto(asset('panel.html'))
    for (const [lang, [title, subtitle, note]] of Object.entries(titles)) {
      await page.setContent(`<!doctype html><html lang="${lang}"><style>
        @font-face { font-family: DM; font-weight: 100 1000; src: url("${asset('dm-sans.woff2')}") }
        body { margin: 0; background: #e2f5e9; color: #0c4036; font-family: DM; }
        main { position: relative; width: 1200px; height: 630px; overflow: hidden }
        header, footer { position: absolute; left: 58px; display: flex; align-items: center }
        header { top: 54px; font-size: 41px; font-weight: 780; letter-spacing: -.061em; gap: 12px }
        header img { width: 52px }
        h1, p { position: absolute; margin: 0; left: 55px }
        h1 { top: 183px; font-size: 98px; line-height: .96; letter-spacing: -.073em; font-weight: 825 }
        :lang(ca) h1 { font-size: 84px; line-height: 1.03; top: 194px }
        p { top: 405px; font-size: 32px; font-weight: 510; letter-spacing: -.038em }
        :lang(ca) p { font-size: 26px }
        footer { bottom: 56px; gap: 14px; font-size: 22px; font-weight: 635; letter-spacing: -.03em }
        footer i { width: 6px; height: 6px; border-radius: 6px; background: #36a675 }
        aside { position: absolute; top: 67px; left: 703px; width: 454px; height: 500px; transform: rotate(9deg);
          background: #0b493a; border-radius: 30px }
        aside:before { content: ''; position: absolute; width: 162px; height: 52px; top: -25px; left: 0;
          background: #0b493a; border-radius: 24px 24px 0 0; transform: skew(24deg); transform-origin: bottom right }
        article { position: absolute; left: 669px; top: 59px; width: 438px; height: 493px; background: #fffef4;
          transform: rotate(-8deg); padding: 14px; border-radius: 25px; box-shadow: 0 15px 25px #0f443427 }
        article img { border-radius: 14px; width: 100%; height: 100%; object-fit: cover; display: block }
        .stamp { position: absolute; top: 404px; left: 999px; transform: rotate(10deg) }
      </style><main>
        <header><img src="${asset('mark.svg')}">SynoTransfer</header>
        <h1>${title}</h1><p>${subtitle}</p>
        <footer>${note}<i></i>AGPLv3</footer>
        <aside></aside><article><img src="${asset('flight.svg')}"></article>
        <svg class="stamp" width="158" height="158" viewBox="0 0 158 158" fill="none">
          <circle cx="79" cy="79" r="77" fill="#ffb26f"/>
          <circle cx="79" cy="79" r="67" stroke="#164f42" stroke-width="2.5" stroke-dasharray="3 6" stroke-linecap="round"/>
          <path d="M43 69h72L94 48m21 41H43l21 21" stroke="#0c4036" stroke-width="10" stroke-linecap="round" stroke-linejoin="round"/>
        </svg>
      </main></html>`)
      await page.evaluate(async () => {
        await Promise.all([...document.images].map((img) => img.decode()))
        await document.fonts.ready
        if (![...document.fonts].every((font) => font.status === 'loaded'))
          throw Error('Missing font')
      })
      await page.screenshot({ path: `docs/cover-${lang}.png` })
    }
  } finally {
    await browser.close()
  }
}
render().catch((e) => {
  console.error(e)
  process.exitCode = 1
})
