export const $ = (q, root = document) => root.querySelector(q)
export const $$ = (q, root = document) => [...root.querySelectorAll(q)]
export const app = $('#app')
export const cfg = { lang: 'ca', strings: {}, languages: {} }
let teamPrefix = ''
export const teamUrl = (path) => teamPrefix + path
export const mediaUrl = (id) => teamPrefix + '/api/media/' + encodeURIComponent(id)
const languageKey = () => (teamPrefix ? 'st-team-language' : 'st-language')
export const savedLanguage = () => localStorage.getItem(languageKey())
export const esc = (s) =>
  String(s ?? '').replace(
    /[&<>"']/g,
    (k) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[k],
  )
export function t(key, params = {}) {
  const str = cfg.strings[key] ?? cfg.strings.unknown ?? '…'
  return str.replace(/\{(\w+)\}/g, (_, name) => String(params[name] ?? ''))
}
export function plural(k, n, params = {}) {
  const form = k + '_' + new Intl.PluralRules(cfg.lang).select(n)
  return t(Object.hasOwn(cfg.strings, form) ? form : k + '_other', { n: format(n), ...params })
}
export const format = (n) => new Intl.NumberFormat(cfg.lang, { maximumFractionDigits: 1 }).format(n)
export function bytes(size) {
  let i = 0,
    n = Number(size) || 0
  while (n >= 1024 && i < 5) {
    i++
    n /= 1024
  }
  return format(n) + ' ' + ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'][i]
}
export const date = (v, time = false) =>
  v
    ? new Intl.DateTimeFormat(cfg.lang, {
        dateStyle: 'medium',
        ...(time ? { timeStyle: 'short' } : {}),
      }).format(new Date(v))
    : t('never')
export function problem(key, status = 0) {
  return Object.assign(new Error(key), { key, status })
}
export async function api(url, data, extra = {}) {
  let response
  try {
    response = await fetch(url.startsWith('/api/') ? teamPrefix + url : url, {
      credentials: 'same-origin',
      cache: 'no-store',
      ...extra,
      method: extra.method || (data === undefined ? 'GET' : 'POST'),
      headers: {
        'X-ST': '1',
        ...(data === undefined ? {} : { 'Content-Type': 'application/json' }),
        ...extra.headers,
      },
      body: data === undefined ? extra.body : JSON.stringify(data),
    })
  } catch (err) {
    if (err.name === 'AbortError') throw err
    throw problem('network')
  }
  if (!response.ok) {
    const v = await response.json().catch(() => ({ error: response.headers.get('X-ST-Error') }))
    if (v.error === 'login_required') window.dispatchEvent(new CustomEvent('signedout'))
    throw problem(v.error || 'unknown', response.status)
  }
  if (extra.raw || response.status === 204) return response
  return response.json()
}
export async function setLang(code, persist = false) {
  cfg.lang = cfg.languages[code] ? code : cfg.default
  cfg.strings = await api('/i18n/' + encodeURIComponent(cfg.lang))
  document.documentElement.lang = cfg.lang
  if (persist) localStorage.setItem(languageKey(), cfg.lang)
}
export async function init(team = false) {
  Object.assign(cfg, await api('/api/bootstrap'))
  if (team && cfg.singleDomain) teamPrefix = '/team'
  await setLang(savedLanguage() || cfg.default)
  app.removeAttribute('aria-busy')
}
const icons = {
  plus: 'M12 5v14M5 12h14',
  close: 'M6 6l12 12M6 18 18 6',
  next: 'M5 12h14m-6-6 6 6-6 6',
  back: 'M19 12H5m6-6-6 6 6 6',
  right: 'm9 6 6 6-6 6',
  down: 'm6 9 6 6 6-6',
  language: 'M2 12a10 10 0 1 0 20 0 10 10 0 1 0-20 0M2 12h20M12 2c-6 5-6 15 0 20 6-5 6-15 0-20',
  send: 'm3 10 18-7-7 18-3-8-8-3Zm8 3L21 3',
  request: 'M4 13v6a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-6M12 3v12m-5-5 5 5 5-5',
  share: 'M9 15l6-6M8 11l-3 3a4 4 0 0 0 6 6l3-3m2-4 3-3a4 4 0 1 0-6-6l-3 3',
  dashboard: 'M3 4h7v7H3zM14 4h7v7h-7zM3 15h7v5H3zM14 15h7v5h-7z',
  folder: 'M3 7v12a1 1 0 0 0 1 1h16a1 1 0 0 0 1-1V8a1 1 0 0 0-1-1h-9L9 4H4a1 1 0 0 0-1 1v2Zm0 3h18',
  activity: 'M3 12a9 9 0 1 1 3 6.7M3 6v6h6m3-5v5l3 2',
  user: 'M8 7a4 4 0 1 0 8 0 4 4 0 1 0-8 0M4 21a8 7 0 0 1 16 0',
  settings:
    'M3 7h3m5 0h10M3 17h10m5 0h3M6 7a2.5 2.5 0 1 0 5 0 2.5 2.5 0 1 0-5 0M13 17a2.5 2.5 0 1 0 5 0 2.5 2.5 0 1 0-5 0',
  lock: 'M5 10h14v11H5zM8 10V7a4 4 0 1 1 8 0v3m-4 4v3',
  logout: 'M9 4H4v16h5m5-13 5 5-5 5m5-5H8',
  search: 'M18 10.5a7.5 7.5 0 1 0-15 0 7.5 7.5 0 1 0 15 0Zm-2 5.5 5 5',
  eye: 'M2 12c5-9 15-9 20 0-5 9-15 9-20 0Zm7 0a3 3 0 1 0 6 0 3 3 0 1 0-6 0',
  hidden: 'M3 3l18 18M2 12c1-2 2-3 4-5m3-2c5-1 10 2 13 7l-4 5m-3 2c-5 1-10-2-13-7',
  check: 'm4 12 5 5L20 6',
  menu: 'M3 6h18M3 12h18M3 18h18',
  copy: 'M9 9h11v12H9zM5 15H3V3h11v2',
  file: 'M5 3h9l5 5v13H5zM14 3v6h5M9 13h6m-6 4h4',
  upload: 'M4 16v4h16v-4M12 16V4M7 9l5-5 5 5',
  alert: 'M12 3 2 21h20L12 3Zm0 6v5m0 3v.1',
  clock: 'M3 12a9 9 0 1 0 18 0 9 9 0 1 0-18 0M12 7v5l3 2',
  stop: 'M5 5h14v14H5Z',
  pause: 'M8 5v14M16 5v14',
  play: 'M6 4v16l13-8Z',
  refresh: 'M20 5v6h-6m-11 8v-6h6M4 8a9 9 0 0 1 16 3m0 5a9 9 0 0 1-17-3',
  edit: 'M4 16 17 3l4 4L8 20l-5 1Zm10-10 4 4',
  open: 'M13 4h7v7m0-7L10 14m-1-9H4v15h15v-5',
  mail: 'M3 5h18v14H3zm0 0 9 8 9-8',
  palette: 'M12 3a9 9 0 1 0 0 18c5 0-3-7 4-7h2c5 0 3-11-6-11ZM7 11h.2M10 7h.2M15 8h.2',
  stats: 'M4 21V10m8 11V3m8 18V7',
  archive: 'M3 5h18v4H3zM5 9v11h14V9M10 13h4',
  filter: 'M3 5h18M6 12h12M9 19h6',
  more: 'M5 12h.2m6.8 0h.2m6.8 0h.2',
  image: 'M3 4h18v16H3Zm0 13 6-6 4 4 3-3 5 5M16 8h.2',
  trash: 'M3 6h18M6 6l1 15h10l1-15M9 6V3h6v3m-5 4v7m4-7v7',
}
export function icon(name, size = 19) {
  return `<svg aria-hidden="true" focusable="false" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="${icons[name] || icons.file}"/></svg>`
}
export function button(name, key, attrs = '', cls = 'secondary') {
  return `<button type="button" class="btn ${cls}" ${attrs}>${name ? icon(name) : ''}${esc(t(key))}</button>`
}
export const ib = (name, label, attrs = '') =>
  `<button type="button" class="icon" aria-label="${esc(label)}" title="${esc(label)}" ${attrs}>${icon(name)}</button>`
export function logo(brand = cfg.brand) {
  const name = brand?.name || 'SynoTransfer'
  if (brand?.logo) return `<img class="brand-img" src="${mediaUrl(brand.logo)}" alt="${esc(name)}">`
  return `<span class="wordmark">${name === 'SynoTransfer' ? '<img src="/assets/mark.svg" alt="" width="34" height="32">' : ''}${esc(name)}</span>`
}
export function options(list, value) {
  return list
    .map(([k, label]) => `<option value="${esc(k)}" ${k === value ? 'selected' : ''}>${esc(label)}</option>`)
    .join('')
}
export function language() {
  return `<label class="locale">${icon('language', 17)}<select class="language" aria-label="${esc(t('language'))}">${options(Object.entries(cfg.languages), cfg.lang)}</select>${icon('down', 15)}</label>`
}
export function footer({ credits = false } = {}) {
  const external = 'target="_blank" rel="noopener noreferrer"'
  const credit = credits
    ? `<span class="project-credits">
      <span>${t('projectAuthor', { author: `<a href="https://pauriba.cat/" ${external}>Pau Riba</a>` })}</span>
      <span>${t('projectSupport', { supporter: `<a href="https://nuvol.cat/" ${external}>Nuvol.cat</a>` })}</span>
    </span>`
    : ''
  return `<footer>
    <a class="source-repo" href="https://github.com/socenpauriba/SynoTransfer" ${external} aria-label="${esc(t('sourceOnGitHub'))}"><img src="/assets/github.svg" alt="" width="16" height="16">${t('source')}</a>
    <a href="/license" target="_blank" rel="noopener">AGPLv3</a>
    ${credit}
  </footer>`
}
export function password(name = 'password', extra = 'autocomplete="current-password"', label = 'password') {
  return `<label class="field"><span>${t(label)}</span><span class="input-set"><input name="${name}" type="password" ${extra}>${ib('eye', t('showPassword'), 'data-password')}</span></label>`
}
export function bindCommon(root = document) {
  $$('[data-password]', root).forEach(
    (b) =>
      (b.onclick = () => {
        const el = b.parentElement.querySelector('input'),
          show = el.type === 'password'
        el.type = show ? 'text' : 'password'
        b.innerHTML = icon(show ? 'hidden' : 'eye')
        b.title = t(show ? 'hidePassword' : 'showPassword')
        b.setAttribute('aria-label', b.title)
      }),
  )
}
let timer
export function toast(text, error = false) {
  const el = $('#announcements')
  el.className = error ? 'error' : ''
  el.textContent = text
  clearTimeout(timer)
  timer = setTimeout(
    () => {
      el.textContent = ''
    },
    error ? 6500 : 3200,
  )
}
export function errText(e) {
  return t(e?.key || 'unknown')
}
export function report(e) {
  if (e?.name !== 'AbortError') toast(errText(e), true)
}
export async function busy(el, work) {
  if (!el || el.disabled) return
  el.disabled = true
  el.setAttribute('aria-busy', 'true')
  try {
    return await work()
  } catch (e) {
    report(e)
  } finally {
    el.disabled = false
    el.removeAttribute('aria-busy')
  }
}
export function dialog(title, content, cls = '') {
  const overlay = $('#overlay')
  overlay.innerHTML = `<dialog class="${cls}" aria-labelledby="modal-heading"><div class="dialog-top"><h2 id="modal-heading">${esc(title)}</h2>${ib('close', t('close'), 'data-dismiss')}</div><div class="dialog-body">${content}</div></dialog>`
  const d = $('dialog', overlay)
  $('[data-dismiss]', d).onclick = () => d.close()
  d.addEventListener('close', () => d.remove())
  d.showModal()
  bindCommon(d)
  return d
}
export function confirmBox(title, body, ok, style = 'danger') {
  return new Promise((resolve) => {
    const d = dialog(
      title,
      `<p>${esc(body)}</p><div class="actions end">${button('', 'cancel', 'data-cancel')}${button('', ok, 'data-confirm', style)}</div>`,
      'small',
    )
    $('[data-cancel]', d).onclick = () => d.close()
    $('[data-confirm]', d).onclick = () => {
      resolve(true)
      d.close()
    }
    d.addEventListener('close', () => resolve(false))
  })
}
export async function copy(value) {
  try {
    await navigator.clipboard.writeText(value)
    toast(t('copied'))
  } catch {
    const d = dialog(t('copy'), `<input type="text" readonly value="${esc(value)}">`)
    $('input', d).select()
  }
}
export function contrast(color) {
  const rgb = [1, 3, 5]
    .map((i) => parseInt(color.slice(i, i + 2), 16) / 255)
    .map((n) => (n < 0.04045 ? n / 12.92 : ((n + 0.055) / 1.055) ** 2.4))
  return 0.2126 * rgb[0] + 0.7152 * rgb[1] + 0.0722 * rgb[2] > 0.179 ? '#000000' : '#ffffff'
}
export function applyBrand(brand, root = document.documentElement) {
  if (!brand) return
  root.style.setProperty('--accent', brand.accent)
  root.style.setProperty('--contrast', contrast(brand.accent))
  root.style.setProperty('--base', brand.background)
  root.style.setProperty(
    '--font',
    { sans: '"DM Sans",system-ui,sans-serif', serif: 'Georgia,serif', mono: 'ui-monospace,monospace' }[
      brand.font
    ],
  )
}
export const art = (b) => (b?.art ? mediaUrl(b.art) : '/assets/flight.svg')
// Unknown files and failed lookups must never read as clean.
export function scanNote(f, report = false) {
  if (!f.scan) return ''
  const key = 'scan_' + f.scan
  const link =
    report && f.scan === 'flagged'
      ? `<br><a href="https://www.virustotal.com/gui/file/${esc(f.digest)}" target="_blank" rel="noopener noreferrer">${t('scanReport')}</a>`
      : ''
  return `<small>${esc(t(key, { n: format(f.scanHits || 0) }))}${link}</small>`
}
export const field = (key, inner, hint = '') =>
  `<label class="field"><span>${esc(t(key))}</span>${inner}${hint ? `<small>${esc(hint)}</small>` : ''}</label>`
export const check = (name, key, v = false) =>
  `<label class="check"><input type="checkbox" name="${name}" ${v ? 'checked' : ''}><span>${esc(t(key))}</span></label>`
export const text = (name, value = '', attr = '') => `<input name="${name}" value="${esc(value)}" ${attr}>`
export function lifetimeFields(kind, policy, days, editing = false) {
  const count = Math.min(days || policy.days, policy.maxDays)
  const input = text('days', count, `type="number" min="1" max="${policy.maxDays}" required`)
  const duration = `<div data-duration>${field('linkDays', input, editing ? t('extendInfo') : '')}</div>`
  if (!policy.permanent) return duration
  return `${duration}${check('permanent', 'never', days === 0)}
    <small data-permanent-info hidden>${esc(t(kind === 'send' ? 'permanentCopy' : 'permanentAccess'))}</small>`
}
export function bindLifetime(form) {
  const { permanent, days } = form.elements
  if (!permanent) return
  const update = () => {
    $('[data-duration]', form).hidden = days.disabled = permanent.checked
    $('[data-permanent-info]', form).hidden = !permanent.checked
  }
  permanent.onchange = update
  update()
}
export const area = (name, value = '', attr = '') =>
  `<textarea rows="3" name="${name}" ${attr}>${esc(value)}</textarea>`
export const select = (name, choices, value) => `<select name="${name}">${options(choices, value)}</select>`
export function showFatal(e) {
  app.innerHTML = `<div class="center-error"><h1>${esc(cfg.strings.unknown || 'SynoTransfer')}</h1><p>${esc(errText(e))}</p><button class="btn primary">${esc(t('tryAgain'))}</button></div>`
  $('button', app).onclick = () => location.reload()
}
