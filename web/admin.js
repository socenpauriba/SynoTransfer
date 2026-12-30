import {
  $,
  $$,
  cfg,
  t,
  esc,
  icon,
  button,
  ib,
  field,
  text,
  area,
  select,
  check,
  dialog,
  api,
  toast,
  busy,
  bytes,
  date,
  format,
  problem,
  report,
  confirmBox,
  scanNote,
  setLang,
} from './core.js'
import { brandEditor } from './brand.js'

const mib = 1024 ** 2
const units = (n) => Math.floor((n / mib) * 1000) / 1000
const num = (name, value, max, step = 1) =>
  text(name, value, `type="number" min="${step === 1 ? 1 : 0.001}" max="${max}" required step="${step}"`)
const submit = () => `<div><button class="btn primary" type="submit">${t('save')}</button></div>`
const bind = (root, attr, fn) =>
  $$('[data-' + attr + ']', root).forEach((b) => (b.onclick = () => busy(b, () => fn(b.dataset[attr]))))
const displayAction = (k) => cfg.strings['event_' + k] || cfg.strings[k] || k
async function account({ root, head, me, render, signOut, loadMe }) {
  const sessions = await api('/api/sessions')
  root.innerHTML = `${head(t('account'))}<div class="columns"><div class="stack">
  <h2>${esc(me.user)}</h2>${me.email ? `<p>${esc(me.email)}</p>` : ''}
  <form class="form" id="prefs">${field('language', select('lang', Object.entries(cfg.languages), cfg.lang))}
  ${check('notify', 'notifyPreference', me.notify)}
  ${submit()}</form>
  <div class="section"><h2>${t('sessions')}</h2>
  ${sessions.map((s) => `<div class="file-line">${icon('user')}<span>${esc(s.client)}${s.current ? ' (' + t('thisDevice') + ')' : ''}<small>${t('lastUsed')} ${date(s.seen, true)}</small></span>${button('logout', 'logout', `data-end="${s.id}"`, 'ghost')}</div>`).join('')}</div>
  </div><aside class="side-form stack"><h2>${t('grant')}</h2><p>${t('grantInfo', { date: date(me.until, true) })}</p><div>${button('close', 'disconnect', 'data-disconnect', 'ghost text-danger')}</div></aside></div>`
  $('#prefs', root).onsubmit = (e) => {
    e.preventDefault()
    const lang = e.target.elements.lang.value,
      notify = e.target.elements.notify.checked
    busy($('[type=submit]', root), async () => {
      await api('/api/preferences', { language: lang, notify })
      await setLang(lang, true)
      await loadMe()
      await render()
      toast(t('savedChanges'))
    })
  }
  bind(root, 'end', async (key) => {
    if (!(await confirmBox(t('logout'), t('resumeHint'), 'logout'))) return
    await api('/api/sessions/' + key, {})
    if (sessions.find((s) => s.id === key).current) signOut()
    else render()
  })
  bind(root, 'disconnect', async () => {
    if (await confirmBox(t('confirmDisconnect'), t('disconnectHint'), 'disconnect')) {
      await api('/api/disconnect', {})
      signOut()
    }
  })
}
function csv(rows) {
  const quote = (v) => {
    const s = String(v ?? '')
    return '"' + (/^[\s=+\-@]/.test(s) ? "'" : '') + s.replaceAll('"', '""') + '"'
  }
  const body = rows.map((r) => r.map(quote).join(',')).join('\r\n')
  const url = URL.createObjectURL(new Blob(['\ufeff', body], { type: 'text/csv;charset=utf-8' }))
  const a = document.createElement('a')
  a.href = url
  a.download = 'synotransfer.csv'
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 2000)
}
async function activity({ root, head, render }) {
  const volume = (v) => (['approved', 'settings'].includes(v.action) ? '' : v.amount)
  const items = await api('/api/events?limit=5000')
  root.innerHTML = `${head(t('activity'), `<div class="actions">${ib('refresh', t('refresh'), 'data-refresh')}${button('request', 'export', 'data-export')}</div>`)}
 <div class="toolbar"><label class="search">${icon('search')}<input type="search" placeholder="${t('search')}" aria-label="${t('search')}"></label><div class="filter">${icon('filter', 17)}${select('action', [['', t('all')], ...[...new Set(items.map((x) => x.action))].map((k) => [k, displayAction(k)])], '')}</div></div>
 <div id="events"></div>`
  $('[name=action]', root).setAttribute('aria-label', t('action'))
  let limit = 60,
    shown
  const titles = ['date', 'action', 'title', 'user', 'size'].map((tk) => t(tk))
  const draw = () => {
    const q = $('input', root).value.toLowerCase(),
      scope = $('[name=action]', root).value
    shown = items.filter(
      (v) =>
        (v.title + ' ' + v.user + ' ' + displayAction(v.action)).toLowerCase().includes(q) &&
        (!scope || v.action === scope),
    )
    $('#events', root).innerHTML =
      `<div class="event-row table-heading">${titles.map((k) => `<span>${esc(k)}</span>`).join('')}</div>
  ${
    shown
      .slice(0, limit)
      .map(
        (
          v,
        ) => `<div class="event-row"><small>${date(v.date, true)}</small><span>${esc(displayAction(v.action))}</span>
   ${v.link ? (v.owned ? `<a href="#links/${v.link}">${esc(v.title)}</a>` : `<span>${esc(v.title)}</span>`) : '<span></span>'}<span>${esc(v.user || t('client'))}</span><small>${volume(v) ? bytes(v.amount) : ''}</small></div>`,
      )
      .join('') || `<p class="empty-text">${t('activityEmpty')}</p>`
  }
   ${shown.length > limit ? button('', 'more', 'data-more', 'ghost') : ''}`
    bind(root, 'more', () => {
      limit += 100
      draw()
    })
  }
  $('input', root).oninput = draw
  $('[name=action]', root).onchange = draw
  bind(root, 'refresh', render)
  bind(root, 'export', () =>
    csv([titles, ...shown.map((v) => [v.date, displayAction(v.action), v.title, v.user, volume(v)])]),
  )
  draw()
}
function policyEditor(s) {
  return `<p class="hint">${t('policyHint')}</p>${['send', 'share', 'request']
    .map((kind) => {
      const p = s.policies[kind]
      const opts = ['open', 'password', 'email'].map((key) => [key, t(key === 'email' ? 'emailCode' : key)])
      return `<section class="stack policy"><h2>${t(kind)}</h2>
  <div class="checks"><span class="label">${t('allowedTypes')}</span>${opts.map(([key, label]) => check(kind + key, key === 'email' ? 'emailCode' : key, p.allowed.includes(key))).join('')}</div>
  <div class="three-fields">${field('defaultAccess', select(kind + 'Default', opts, p.default))}
  ${field('linkDays', num(kind + 'Days', p.days, 3650))}${field('maxDays', num(kind + 'Max', p.maxDays, 3650))}</div>
  ${check(kind + 'Permanent', 'allowPermanent', p.permanent)}</section>`
    })
    .join('')}`
}
function scanEditor(s, available) {
  return `<section class="stack policy"><h2>${t('scanHeading')}</h2>${
    available
      ? `<p class="muted">${t('scanHint')}</p>
  ${check('scanIncoming', 'scanIncoming', !s.skipIncomingScan)}
  ${check('scanOutgoing', 'scanOutgoing', s.scanOutgoing)}
  <div>${button('check', 'scanTest', 'data-scan-test')}</div>`
      : `<p class="muted">${t('scanDisabled')}</p>`
  }</section>`
}
function directoryStatus(d) {
  const heading = `<h2>${t('directoryHeading')}</h2>`
  if (!d) return heading + `<p class="muted">${t('directoryManual')}</p>`
  if (!d.available) return heading + `<p class="text-danger">${t('directoryUnavailable')}</p>`
  return `${heading}<dl class="facts">
    <div><dt>${t('directoryMembers')}</dt><dd>${format(d.accounts)}</dd></div>
    <div><dt>${t('directoryTime')}</dt><dd>${date(d.updated, true)}</dd></div></dl>
    ${d.conflicts ? `<p class="text-danger">${t('directoryConflicts', { n: format(d.conflicts) })}</p>` : ''}
    <p class="muted">${t('directoryHint')}</p>`
}
function storageEditor(s, info, metrics) {
  return `<div class="columns"><section class="stack">
 <h2>${t('folders')}</h2>
 <p class="muted">${t('rootHint')} ${info.limits.map(esc).join(', ')}</p>
 ${field('allowedRoots', area('roots', s.roots.join('\n'), 'required'))}
 ${field('writeRoots', area('receive', s.receive.join('\n'), 'required'))}
 ${field('inbox', text('inbox', s.inbox, 'required'))}
 ${info.sharedInbox ? `<p class="muted">${t('sharedInboxHint')}</p>` : ''}
 <div class="section stack"><h2>${t('sharedFolderDiscovery')}</h2>
 ${
   info.canDiscover
     ? `${check('autoShares', 'autoShares', s.autoShares)}
        ${check('autoSources', 'autoSources', s.autoSources)}
        <div data-source-exclusions ${s.autoSources ? '' : 'hidden'}>
        ${field('excludedSources', area('excludedSources', (s.excludedSources || []).join('\n')), t('excludedSourcesHint'))}
        </div>`
     : `<p class="muted">${t('discoveryDisabled')}</p>`
 }</div>
 <div class="section stack"><h2>${t('systemLimits')}</h2><p class="muted">${t('progressiveLimit')}</p>
 <div class="two-fields">${field('maxFile', num('maxFile', units(s.maxFile), units(info.capacity), 'any'))}${field('maxBatch', num('maxBatch', units(s.maxBatch), units(2 ** 52), 'any'))}</div>
 ${field('maxFiles', num('maxFiles', s.maxFiles, 50000))}</div>
 <div class="section stack"><h2>${t('pendingFiles')}</h2>
 ${field('keepDays', num('keepDays', s.keepDays, 3650))}
 ${check('autoDelete', 'autoDelete', s.autoDelete)}
 <p class="muted">${t('retentionHint')}</p></div></section>
 <aside class="side-form stack"><h2>${t('storage')}</h2><dl class="facts">
 ${[
   ['reserved', bytes(metrics.reserved)],
   ['capacity', bytes(metrics.capacity)],
   ['free', bytes(metrics.free)],
   ['serviceQueue', metrics.queue],
   ['pendingFiles', metrics.pending],
 ]
   .map(([k, v]) => `<div><dt>${t(k)}</dt><dd>${v}</dd></div>`)
   .join('')}</dl><section class="section stack">${directoryStatus(info.directory)}</section></aside></div>`
}
function mailEditor(s, data) {
  return `<section class="stack"><h2>${t('provider')}</h2>
 <div class="mail-config">
 ${field(
   'activeProvider',
   select(
     'provider',
     data.providers.map((p) => [p, t(p)]),
     s.provider,
   ),
 )}
 ${button('send', 'testMail', 'data-test')}</div>
 ${data.from ? `<small>${esc(data.from)}</small>` : ''}
 <p class="hint" id="provider-info">${t(s.provider === 'capture' ? 'captureNotice' : 'providerHint')}</p>
 ${data.providers.length === 1 ? `<p class="muted">${t('providerHint')}</p>` : ''}
 ${submit()}
 <div class="section"><div class="heading-row"><h2>${t('messageLog')}</h2>${ib('refresh', t('refresh'), 'data-refresh')}</div>
 ${
   data.mail
     .map(
       (m) => `<div class="mail-row">
 <small>${date(m.created, true)}</small><span>${esc(t(m.kind === 'download' ? 'downloadLabel' : m.kind))}</span>
 <span>${esc(t(m.provider))}</span><span>${t(m.status === 'uncertain' ? 'pendingReviews' : m.status)}</span>
 ${m.preview ? ib('eye', t('preview'), `data-message="${m.id}"`) : '<span></span>'}</div>`,
     )
     .join('') || `<p class="empty-text">${t('activityEmpty')}</p>`
 }</div></section>`
}
export async function adminPage(ctx) {
  const { root, head, key, me, render, id, loadMe } = ctx
  if (key === 'account') return account(ctx)
  if (key === 'activity') return activity(ctx)
  if (!me.admin) throw problem('denied')
  const [data, metrics] = await Promise.all([api('/api/admin'), api('/api/admin/metrics')])
  const s = data.settings
  const sections = ['brand', 'policies', 'storage', 'mail', 'pendingFiles']
  const section = sections.includes(id) ? id : 'brand'
  root.innerHTML = `${head(t('admin'))}
 <nav class="tabs admin-tabs" aria-label="${t('admin')}">${sections.map((k) => `<a class="${section === k ? 'current' : ''}" href="#admin/${k}">${t(k)}${k === 'pendingFiles' ? ` <span>${data.pending.length}</span>` : ''}</a>`).join('')}</nav>
 <form class="stack admin-form" id="settings"></form>`
  const form = $('#settings', root)
  let ed
  switch (section) {
    case 'brand':
      form.innerHTML = `<p class="muted">${t('brandHint')}</p><div id="general-brand"></div>${submit()}`
      ed = brandEditor($('#general-brand', root), s.brand, null)
      break
    case 'policies':
      form.innerHTML = policyEditor(s) + scanEditor(s, data.canScan) + submit()
      bind(root, 'scan-test', async () => {
        await api('/api/admin/scan', {})
        toast(t('scanWorks'))
      })
      for (const kind of ['send', 'request', 'share']) {
        const selection = form.elements[kind + 'Default']
        const setChoices = () => {
          for (const option of selection.options)
            option.disabled = !form.elements[kind + option.value].checked
          if (selection.selectedOptions[0]?.disabled)
            selection.value = [...selection.options].find((o) => !o.disabled)?.value || ''
        }
        for (const o of selection.options) form.elements[kind + o.value].onchange = setChoices
        setChoices()
      }
      break
    case 'storage':
      form.innerHTML = storageEditor(s, data, metrics) + submit()
      if (data.canDiscover) {
        form.elements.autoSources.onchange = (e) => {
          $('[data-source-exclusions]', form).hidden = !e.target.checked
        }
      }
      break
    case 'mail':
      form.innerHTML = mailEditor(s, data)
      form.elements.provider.onchange = (e) =>
        ($('#provider-info', form).textContent = t(
          e.target.value === 'capture' ? 'captureNotice' : 'providerHint',
        ))
      bind(root, 'test', async () => {
        await api('/api/admin/mail', { provider: form.elements.provider.value })
        toast(t('testQueued'))
      })
      bind(root, 'message', async (id) => {
        const v = await api('/api/admin/mail/' + id)
        dialog(
          v.subject,
          `<p><strong>${t('recipient')}</strong> ${esc(v.to)}</p><p class="multiline">${esc(v.text)}</p>`,
        )
      })
      bind(root, 'refresh', render)
      break
    case 'pendingFiles':
      form.innerHTML = `<div class="heading-row"><p class="muted">${t('pendingHint')}</p>${ib('refresh', t('refresh'), 'data-refresh')}</div>
   ${data.restricted ? `<p class="hint">${t('restrictedPending', { n: data.restricted })}</p>` : ''}
   ${
     data.pending
       .map(
         (
           f,
           i,
         ) => `<div class="pending-row"><div><a href="#links/${f.link}">${esc(f.name)}</a><small>${esc(data.pendingLinks[f.link].title)}<br>${icon('folder', 15)} ${esc(data.pendingLinks[f.link].destination)}</small><small>${t(f.state)} (${bytes(f.size)})<br>${date(f.changed, true)}${f.pendingSince && f.state === 'pending' ? `<br>${t(s.autoDelete ? 'earliestCleanup' : 'reviewBy', { date: date(new Date(f.pendingSince).getTime() + s.keepDays * 86400000, true) })}` : ''}</small></div>
   <span>${t(f.reason === 'grant_expired' ? 'ownerGrant' : f.reason === 'denied' ? 'ownerDenied' : f.reason === 'malware' ? 'scanReview' : f.reason)}${scanNote(f, true)}</span><div class="actions">${f.state === 'error' ? '' : button('check', f.state === 'uncertain' ? 'checkNow' : 'approveDelivery', `data-resolve="${i}"`)}${f.reason === 'malware' ? button('close', 'scanDiscard', `data-discard="${i}"`, 'ghost text-danger') : ''}</div></div>`,
       )
       .join('') || `<div class="empty-text">${t('noPending')}</div>`
   }`
      bind(root, 'refresh', render)
      bind(root, 'discard', async (i) => {
        const f = data.pending[i]
        if (!(await confirmBox(t('scanDiscardTitle'), t('scanDiscardHint', { name: f.name }), 'scanDiscard'))) return
        await api('/api/admin/resolve/' + f.id, { action: 'discard' })
        await render()
        toast(t('scanDiscarded'))
      })
      bind(root, 'resolve', async (i) => {
        const f = data.pending[i],
          action = f.state === 'uncertain' ? 'check' : 'approve'
        if (
          action === 'approve' &&
          !(await confirmBox(
            t('confirmDelivery'),
            t('confirmFile', { name: f.name, folder: data.pendingLinks[f.link].destination }),
            'approveDelivery',
            'primary',
          ))
        )
          return
        await api('/api/admin/resolve/' + f.id, { action })
        await render()
        toast(t(action === 'approve' ? 'queuedApproval' : 'queuedCheck'))
      })
      break
  }
  form.onsubmit = (e) => {
    e.preventDefault()
    const input = Object.fromEntries(new FormData(form)),
      next = structuredClone(s)
    if (section === 'brand') next.brand = ed.read()
    if (section === 'policies') {
      for (const kind of Object.keys(s.policies)) {
        next.policies[kind] = {
          allowed: ['open', 'password', 'email'].filter((k) => input[kind + k]),
          default: input[kind + 'Default'],
          days: +input[kind + 'Days'],
          maxDays: +input[kind + 'Max'],
          permanent: !!input[kind + 'Permanent'],
        }
      }
    }
    if (section === 'policies' && data.canScan) {
      next.skipIncomingScan = !input.scanIncoming
      next.scanOutgoing = !!input.scanOutgoing
    }
    if (section === 'storage') {
      const paths = (s) =>
        s
          .split('\n')
          .map((v) => v.trim().normalize('NFC'))
          .filter(Boolean)
      Object.assign(next, {
        roots: paths(input.roots),
        receive: paths(input.receive),
        inbox: input.inbox.trim().normalize('NFC'),
        maxFile: Math.floor(+input.maxFile * mib),
        maxBatch: Math.floor(+input.maxBatch * mib),
        maxFiles: +input.maxFiles,
        keepDays: +input.keepDays,
        autoDelete: !!input.autoDelete,
        autoShares: !!input.autoShares,
        autoSources: !!input.autoSources,
      })
      if (data.canDiscover) next.excludedSources = paths(input.excludedSources)
    }
    if (section === 'mail') next.provider = input.provider
    busy($('[type=submit]', form), async () => {
      await api('/api/admin', { settings: next, revision: data.revision })
      await loadMe()
      await render()
      toast(t('savedChanges'))
    })
  }
}
