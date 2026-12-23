import {
  $,
  $$,
  app,
  cfg,
  init,
  savedLanguage,
  setLang,
  t,
  esc,
  icon,
  logo,
  language,
  footer,
  button,
  ib,
  api,
  bindCommon,
  password,
  field,
  text,
  select,
  dialog,
  confirmBox,
  busy,
  showFatal,
  errText,
  toast,
  report,
  copy,
  date,
  bytes,
  format,
  applyBrand,
  art,
  check,
  area,
} from './core.js'
import { manager, stopTransfers, activeTransfers } from './transfer.js'
let me = null,
  serial = 0
const main = () => $('#workspace')
const kindNames = { send: 'newSend', request: 'newRequest', share: 'newShare' }
const caption = (key) =>
  t(
    key === 'send'
      ? 'sendMany'
      : key === 'request'
        ? 'requestMany'
        : key === 'share'
          ? 'shareMany'
          : 'allLinks',
  )
const smallIcon = (k) => `<span class="kind-icon ${k}">${icon(k, 22)}</span>`
const stateLabel = (k) => `<span class="status ${k}">${esc(t(k))}</span>`
const navItem = (key, label, name, active) =>
  `<a href="#${key}" class="nav-link ${active ? 'current' : ''}" ${active ? 'aria-current="page"' : ''}>${icon(name)}${esc(t(label))}</a>`
function auth(entry = null, user = '') {
  me = null
  document.title = t('signIn') + ' | ' + cfg.brand.name
  applyBrand(cfg.brand)
  const enroll = entry?.enroll,
    step = !!entry,
    locked = enroll && !entry.secret
  const title = t(step ? (enroll ? 'authSetup' : 'verifyTitle') : 'signIn')
  const intro = t(
    step ? (locked ? 'enrollIntro' : enroll ? 'authIntro' : 'verifyText') : cfg.mode === 'sandbox' ? 'sandboxLogin' : 'welcomeLogin',
  )
  app.innerHTML = `<div class="auth-screen">
 <div class="auth-left"><header>${logo()}${language()}</header>
 <section class="auth-content"><h1>${title}</h1><p class="lead">${intro}</p>
 <form id="login" class="form">
 ${
   locked
     ? field('enrollCode', text('enrollment', '', 'maxlength="24" autocomplete="off" autocapitalize="characters" spellcheck="false" required'))
     : step
     ? `${enroll ? `<div class="enroll"><img width="194" height="194" alt="${t('authAlt')}" src="${entry.qr}"><details><summary>${t('authKey')}</summary><code>${entry.secret}</code></details></div>` : ''}
 ${field('code', text('code', '', 'inputmode="numeric" pattern="[0-9]{6}" maxlength="6" autocomplete="one-time-code" autofocus required'))}`
     : `${field('user', text('user', user, 'autocomplete="username" autocapitalize="none" spellcheck="false" required'))}
 ${password('password', 'autocomplete="current-password" required')}
 ${cfg.mode === 'synology' ? `<details class="dsm-otp"><summary>${t('useDsm')}</summary>${field('synologyCode', text('otp', '', 'inputmode="numeric" maxlength="12" autocomplete="one-time-code"'))}</details>` : ''}`
 }
 <div role="alert" class="form-error" hidden></div>
 <button class="btn primary large full" type="submit">${t(step && !locked ? 'enter' : 'next')}${icon('next')}</button>
 ${step ? button('back', 'switchUser', 'data-reset', 'ghost') : ''}</form>
 </section><div class="auth-foot">${footer()}<span>${esc(cfg.version)}</span></div></div>
 <div class="auth-art" aria-hidden="true"><img src="${art(cfg.brand)}" alt=""></div>
 </div>`
  bindCommon()
  $('.language').onchange = async (e) => {
    await setLang(e.target.value, true)
    auth(entry, user)
  }
  if (step) {
    $('[data-reset]').onclick = () => auth(null, user)
    $(locked ? 'input[name="enrollment"]' : 'input[name="code"]').focus()
  }
  $('#login').onsubmit = async (e) => {
    e.preventDefault()
    const form = e.currentTarget,
      notice = $('.form-error', form),
      btn = $('[type=submit]', form)
    const input = Object.fromEntries(new FormData(form))
    notice.hidden = true
    await busy(btn, async () => {
      try {
        if (!step) {
          const result = await api('/api/login', input)
          auth(result, input.user)
        } else if (locked) {
          const setup = await api('/api/enroll', { challenge: entry.challenge, code: input.enrollment })
          auth({ ...entry, ...setup }, user)
        } else {
          await api('/api/factor', { challenge: entry.challenge, code: input.code })
          await loadMe()
          await render()
        }
      } catch (error) {
        if (error.key === 'challenge_expired') {
          auth(null, user)
          report(error)
          return
        }
        if (error.key === 'nas_otp' && $('.dsm-otp')) $('.dsm-otp').open = true
        notice.hidden = false
        notice.textContent = errText(error)
        const target = form.querySelector(
          locked ? 'input[name="enrollment"]' : step ? 'input[name="code"]' : 'input[name="password"]',
        )
        if (target) {
          target.focus()
          target.select()
        }
      }
    })
  }
}
async function loadMe() {
  me = await api('/api/me')
  cfg.brand = me.settings.brand
  applyBrand(cfg.brand)
  const lang = savedLanguage() || me.language || me.settings.language
  if (cfg.lang !== lang) await setLang(lang)
}
function signOut() {
  if (!me) return
  me = null
  stopTransfers()
  serial++
  $('#overlay').replaceChildren()
  history.replaceState(null, '', '/')
  auth()
}
function sheet() {
  const d = dialog(t('chooseKind'), actionsHTML(), 'chooser')
  $$('a', d).forEach((b) => (b.onclick = () => d.close()))
}
function actionsHTML() {
  return `<div class="create-items">${['send', 'request', ...(me.canPublish ? ['share'] : [])].map((k) => `<a href="#new/${k}">${smallIcon(k)}<span><strong>${t(kindNames[k])}</strong><small>${t(k + 'Desc')}</small></span>${icon('right', 18)}</a>`).join('')}</div>`
}
function pageShell(route) {
  const key = route === 'links' || !route ? 'home' : route,
    nav = key === 'new' ? 'home' : key
  app.innerHTML = `<div class="shell">
  <aside class="rail" id="navigation">
  <a href="#home" class="brand-link">${logo(me.settings.brand)}</a>
  ${button('plus', 'create', 'data-create', 'primary full')}
  <nav aria-label="${t('nav')}">
   ${navItem('home', 'home', 'dashboard', nav === 'home')}
   ${navItem('nas', 'explorer', 'folder', nav === 'nas')}
   ${navItem('activity', 'activity', 'activity', nav === 'activity')}
   ${me.admin ? navItem('admin', 'admin', 'settings', nav === 'admin') : ''}
  </nav>
  <div class="rail-bottom">
  <a href="#account" class="profile ${key === 'account' ? 'current' : ''}"><span class="avatar">${esc(me.user.slice(0, 2).toUpperCase())}</span><span><strong>${esc(me.user)}</strong><small>${t('account')}</small></span>${icon('right', 16)}</a>
  ${footer({ credits: true })}</div></aside>
  <div class="shell-main">
   <div class="bar">${ib('menu', t('nav'), 'data-menu aria-expanded="false" aria-controls="navigation"')}
   <a class="mobile-logo" href="#home">${logo(me.settings.brand)}</a>
   <div class="spacer"></div>${language()}${ib('logout', t('logout'), 'data-logout')}</div>
   <div id="workspace" tabindex="-1"></div>
  </div></div>`
  $('[data-menu]').onclick = (e) => {
    const shown = $('.rail').classList.toggle('open')
    e.currentTarget.setAttribute('aria-expanded', String(shown))
    if (shown) $('.rail [data-create]').focus()
  }
  $('[data-create]').onclick = sheet
  $('[data-logout]').onclick = (e) =>
    busy(e.currentTarget, async () => {
      if (activeTransfers().length && !(await confirmBox(t('logout'), t('resumeHint'), 'logout'))) return
      await api('/api/logout', {})
      signOut()
    })
  $('.language').onchange = async (e) => {
    await setLang(e.target.value, true)
    await api('/api/preferences', { language: cfg.lang, notify: me.notify })
    await render()
  }
}
function head(title, actions = '', lead = '') {
  return `<header class="page-head"><div><h1>${esc(title)}</h1>${lead ? `<p>${esc(lead)}</p>` : ''}</div>${actions}</header>`
}
function emptyHome() {
  return `<section class="empty-home"><div><h2>${t('chooseKind')}</h2>${actionsHTML()}</div>
 <img src="${art(me.settings.brand)}" alt=""></section>`
}
async function home(root) {
  const rows = await api('/api/links')
  if (!root.isConnected) return
  root.innerHTML = `${head(t('home'), button('plus', 'create', 'data-new', 'primary mobile-action'))}
 ${
   !rows.length
     ? emptyHome()
     : `<div class="toolbar">
 <label class="search">${icon('search')}<input type="search" placeholder="${t('findLink')}" aria-label="${t('findLink')}"></label>
 <div class="filter">${icon('filter', 17)}<select aria-label="${t('status')}"><option value="">${t('allStates')}</option>${['active', 'draft', 'expired', 'revoked'].map((k) => `<option value="${k}">${t(k + 'Many')}</option>`).join('')}</select></div></div>
 <div class="tabs categories" role="group" aria-label="${t('kind')}">${['all', 'send', 'request', 'share'].map((k) => `<button data-kind="${k}">${caption(k)} <span>${k === 'all' ? rows.length : rows.filter((l) => l.kind === k).length}</span></button>`).join('')}</div>
 <div id="rows"></div>`
 }`
  $('[data-new]', root).onclick = sheet
  if (!rows.length) return
  let kind = 'all'
  function refresh() {
    $$('[data-kind]', root).forEach((b) => {
      b.classList.toggle('current', kind === b.dataset.kind)
      b.setAttribute('aria-pressed', String(kind === b.dataset.kind))
    })
    const q = $('.search input', root).value.toLowerCase(),
      state = $('.filter select', root).value
    const filtered = rows.filter(
      (l) =>
        (kind === 'all' || l.kind === kind) &&
        (!state || l.state === state) &&
        l.options.title.toLowerCase().includes(q),
    )
    $('#rows', root).innerHTML = filtered.length
      ? `<div class="transfer-list"><div class="transfer-row table-heading"><span>${t('title')}</span><span>${t('status')}</span><span>${t('expiry')}</span><span>${t('visits')}</span><span></span></div>
  ${filtered
    .map(
      (
        l,
        i,
      ) => `<div class="transfer-row"><a href="#links/${l.id}" class="transfer-title">${smallIcon(l.kind)}<span><strong>${esc(l.options.title)}</strong><small>${t(l.kind)}</small></span></a>
  <div>${stateLabel(l.state)}</div><span class="date">${date(l.expires)}</span><span class="number">${format(l.visits)}</span>
  <div class="row-actions">${l.url ? ib('copy', t('copy'), `data-copy="${i}"`) : ''}<a class="icon" href="#links/${l.id}" aria-label="${esc(t('details') + ' ' + l.options.title)}">${icon('right')}</a></div></div>`,
    )
    .join('')}</div>`
      : `<p class="empty-text">${t('noResults')}</p>`
    $$('[data-copy]', root).forEach((b) => (b.onclick = () => copy(filtered[b.dataset.copy].url)))
  }
  $$('[data-kind]', root).forEach(
    (b) =>
      (b.onclick = () => {
        kind = b.dataset.kind
        refresh()
      }),
  )
  $('.search input', root).oninput = refresh
  $('.filter select', root).onchange = refresh
  refresh()
}
async function render() {
  if (!me) return
  const token = ++serial
  const [route = 'home', id, tab] = location.hash.slice(1).split('/')
  const key = route || 'home'
  $('#overlay').replaceChildren()
  $('#announcements').replaceChildren()
  pageShell(key)
  const root = main()
  document.title =
    t(
      { new: kindNames[id], links: 'details', nas: 'explorer' }[key] ||
        (['activity', 'account', 'admin'].includes(key) ? key : 'home'),
    ) +
    ' | ' +
    me.settings.brand.name
  root.innerHTML = `<p class="muted" role="status">${t('loading')}</p>`
  window.scrollTo(0, 0)
  const ctx = { root, me, id, tab, render, loadMe, head, stateLabel, signOut }
  try {
    switch (key) {
      case 'links':
        await (await import('./details.js')).details(ctx)
        break
      case 'new':
      case 'nas':
        await (await import('./compose.js')).compose({ ...ctx, explorer: key === 'nas' })
        break
      case 'account':
      case 'activity':
      case 'admin':
        await (await import('./admin.js')).adminPage({ ...ctx, key })
        break
      default:
        await home(root)
    }
    if (token === serial) {
      bindCommon(root)
      if (document.activeElement === document.body) root.focus({ preventScroll: true })
    }
  } catch (e) {
    if (token !== serial) return
    if (e.key === 'login_required') {
      signOut()
      return
    }
    root.innerHTML = `<div class="center-error"><h2>${esc(errText(e))}</h2>${button('refresh', 'tryAgain')}</div>`
    $('button', root).onclick = render
  }
}
async function start() {
  await init(true)
  try {
    await loadMe()
  } catch (error) {
    if (error.status !== 401) throw error
  }
  window.addEventListener('signedout', signOut)
  window.addEventListener('hashchange', () => render().catch(report))
  document.addEventListener('click', (e) => {
    if ($('.rail.open') && !e.target.closest('#navigation,[data-menu],dialog')) {
      $('.rail').classList.remove('open')
      $('[data-menu]').setAttribute('aria-expanded', 'false')
    }
  })
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && $('.rail.open')) {
      $('.rail').classList.remove('open')
      const b = $('[data-menu]')
      b.setAttribute('aria-expanded', 'false')
      b.focus()
    }
  })
  if (me) await render()
  else auth()
}
start().catch(showFatal)
