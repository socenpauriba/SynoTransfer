import {
  $,
  $$,
  t,
  esc,
  icon,
  logo,
  button,
  ib,
  plural,
  field,
  text,
  area,
  api,
  bindCommon,
  errText,
  toast,
  busy,
  bytes,
  date,
  format,
  problem,
  report,
  copy,
  confirmBox,
  dialog,
} from './core.js'
import { manager } from './transfer.js'
import { editBrand } from './brand.js'

export async function details({ root, id, me, tab, head, stateLabel, render }) {
  if (!/^[a-f0-9]{32}$/.test(id)) throw problem('not_found')
  const route = '/api/links/' + id
  const data = await api(route)
  const { link: l, files } = data
  if (!root.isConnected) return
  const owner = l.owner === me.user,
    live = l.state === 'active',
    draft = l.state === 'draft'
  const transfer = l.kind === 'send',
    request = l.kind === 'request',
    share = l.kind === 'share',
    opt = l.options
  const back = `<a class="backlink" href="#home">${icon('back', 16)}${t('home')}</a>`
  const kind = t(l.kind)
  const manage = (action, body = {}) => api(route + '/manage', { action, revision: l.revision, ...body })
  const stats = `<dl class="facts">${[
    ['createdAt', date(l.created)],
    ['expiry', date(l.expires, true)],
    ['visits', format(l.visits)],
    ...(request
      ? [['submissions', format(l.uses)]]
      : [
          ['completeDownloads', format(l.complete)],
          ['partialDownloads', format(l.partial)],
          ['volume', bytes(l.bytes)],
        ]),
  ]
    .map(
      ([k, v]) =>
        `<div><dt>${k === 'createdAt' ? t('date') : t(k)}</dt><dd data-stat="${k}">${esc(v)}</dd></div>`,
    )
    .join('')}</dl>`
  root.innerHTML = `${back}
 <div class="detail-title"><div class="muted inline-info"><span>${kind}</span>${stateLabel(l.state)}</div>
 ${head(opt.title, live && owner ? button('copy', 'copy', 'data-copy', 'primary') : '', opt.message)}</div>
 <div class="columns"><section class="stack">
 ${l.url ? `<div class="link-field"><input readonly aria-label="${t('openLink')}" value="${esc(l.url)}"><a class="icon" title="${t('openLink')}" aria-label="${t('openLink')}" href="${esc(l.url)}" rel="noopener noreferrer" target="_blank">${icon('open')}</a></div>` : ''}
 ${draft ? `<div class="hint" id="publish-status">${t(tab === 'publish' ? 'waitingPublish' : 'reloadDraft')}</div>` : ''}
 ${transfer ? `<div id="queue"></div>${draft ? button('share', 'publish', 'data-publish disabled', 'primary') : ''}` : ''}
 ${request ? `<div class="destination"><h3>${t('destination')}</h3><div class="path-box">${icon('folder')}<span>${esc(opt.destination)}</span></div></div><div id="batches"></div>` : ''}
 ${
   share
     ? `<div><h3>${t('pickOriginals')}</h3>${opt.sources.map((p) => `<div class="file-line">${icon('folder')}<span>${esc(p)}</span></div>`).join('')}</div>
  <div class="option-read">${icon(opt.automatic ? 'refresh' : 'eye')}${t(opt.automatic ? 'automatic' : 'manual')}</div>
  <div class="option-read">${icon(opt.includeNew ? 'check' : 'close')}${t('includeNew')}</div>
  ${owner && live ? `<div id="changes">${button('refresh', 'reviewChanges', 'data-review')}</div>` : ''}`
     : ''
 }
 <div class="actions">
 ${live && owner ? button('edit', 'edit', 'data-edit') + button('clock', 'extend', 'data-extend') : ''}
 ${owner ? `<a class="btn secondary" href="#new/${l.kind}/${l.id}">${icon('copy')}${t('duplicateLink')}</a>` : ''}
 ${draft || live ? button('close', 'revoke', 'data-revoke', 'ghost text-danger') : ''}</div>
 </section>
 <aside class="side-form stack"><h2>${t('details')}</h2>${stats}
 <div class="mini-brand">${logo(opt.brand)}${owner && live ? button('palette', 'customBrand', 'data-brand', 'ghost') : ''}</div>
 <div class="stack compact-stack"><h3>${t('protection')}</h3>
 <span>${t(opt.protection === 'email' ? 'emailCode' : opt.protection)}</span>
 ${opt.emails?.length ? `<p class="muted">${opt.emails.map(esc).join('<br>')}</p>` : ''}
 ${me.settings.provider === 'capture' && (opt.emails?.length || opt.notify) ? `<p class="hint">${t('captureLabel')}</p>` : ''}
 </div></aside></div>`
  if (tab === 'created' && l.url) {
    toast(t('createdLink'))
    history.replaceState(null, '', '#links/' + id)
  }
  const bind = (attr, handler) => {
    const b = $('[data-' + attr + ']', root)
    if (b) b.onclick = () => busy(b, handler)
  }
  bind('copy', () => copy(l.url))
  bind('revoke', async () => {
    if (await confirmBox(t('confirmRevoke'), t('revokeInfo'), 'revoke')) {
      await manage('revoke')
      await render()
    }
  })
  bind('extend', () => {
    const max = me.settings.policies[l.kind].maxDays
    const d = dialog(
      t('extend'),
      `<form class="form">${field('linkDays', text('days', Math.min(opt.days || 7, max), `type="number" min="1" max="${max}" required`), t('extendInfo'))}<button class="btn primary">${t('save')}</button></form>`,
      'small',
    )
    $('form', d).onsubmit = (e) => {
      e.preventDefault()
      busy($('.primary', d), async () => {
        await manage('extend', { days: Number($('input', d).value) })
        d.close()
        await render()
      })
    }
  })
  bind('edit', () => {
    const d = dialog(
      t('edit'),
      `<form class="form">${field('title', text('title', opt.title, 'required maxlength="140"'))}${field('message', area('message', opt.message, 'maxlength="2400"'))}
  <button class="btn primary">${t('save')}</button></form>`,
    )
    $('form', d).onsubmit = (e) => {
      e.preventDefault()
      const data = Object.fromEntries(new FormData(e.target))
      busy($('.primary', d), async () => {
        await manage('edit', data)
        d.close()
        await render()
      })
    }
  })
  bind('brand', () =>
    editBrand(
      opt.brand,
      me.settings.brand,
      () => ({ ...opt, kind: l.kind }),
      async (brand) => {
        try {
          await manage('edit', { brand, title: opt.title, message: opt.message })
          await render()
        } catch (e) {
          report(e)
        }
      },
    ),
  )
  if (transfer) {
    if (!draft) {
      $('#queue', root).innerHTML =
        `<h2>${t('files')}</h2>${files.map((f) => `<div class="file-line">${icon('file')}<span>${esc(f.name)}</span><small>${t(f.state)} (${bytes(f.size)})</small></div>`).join('')}`
      return
    }
    const go = $('[data-publish]', root)
    let publishing = false,
      automatic = tab === 'publish'
    async function publish() {
      if (publishing) return
      publishing = true
      go.disabled = true
      automatic = false
      $('#publish-status', root).textContent = t('publishing')
      try {
        await manage('publish')
        if (root.isConnected) location.hash = 'links/' + id + '/created'
      } catch (e) {
        if (root.isConnected) {
          $('#publish-status', root).textContent = errText(e)
          go.disabled = false
          publishing = false
        }
      }
    }
    go.onclick = publish
    function redraw(items) {
      const ready = items.length === opt.expected && items.every((f) => f.state === 'ready')
      go.disabled = !ready || publishing
      if (ready && automatic && root.isConnected) publish()
    }
    const q = manager(route)
    q.merge(files)
    q.mount($('#queue', root), redraw)
    redraw(files)
  }
  if (request) {
    watchReceipts(root, route, data, me, render)
  }
  if (share && owner && live) {
    const updates = async () => {
      const result = await api(route + '/changes'),
        box = $('#changes', root)
      if (!box) return
      box.innerHTML = `<div class="heading-row"><h3>${t('reviewChanges')}</h3>${ib('refresh', t('refresh'), 'data-review')}</div>
    ${
      result.changes.length
        ? result.changes
            .map(
              (ch, i) => `<div class="file-line">
    ${icon('file')}<span>${esc(ch.name)}<small> ${t(ch.kind)} (${bytes(ch.size)})</small></span>${button('check', 'approve', `data-approve="${i}"`, 'ghost')}</div>`,
            )
            .join('')
        : `<p class="hint">${t('noChanges')}</p>`
    }`
      bind('review', updates)
      $$('[data-approve]', box).forEach(
        (b) =>
          (b.onclick = () =>
            busy(b, async () => {
              await api(route + '/approve', { stamps: [result.changes[b.dataset.approve].stamp] })
              await updates()
            })),
      )
    }
    bind('review', updates)
    if (!opt.automatic) updates().catch(report)
  }
}

function watchReceipts(root, route, initial, me, render) {
  const holder = $('#batches', root)
  holder.innerHTML = `<div class="heading-row"><h2>${t('files')}</h2>${ib('refresh', t('refresh'), 'data-refresh')}</div>
  <p class="form-error" role="status" hidden></p>
  <div id="incoming"></div>`
  const list = $('#incoming', holder),
    warning = $('.form-error', holder)
  let data = initial,
    timer,
    checking = false
  function draw() {
    const { link, files, batches } = data
    $('[data-stat=visits]', root).textContent = format(link.visits)
    $('[data-stat=submissions]', root).textContent = format(link.uses)
    const grouped = new Map()
    for (const f of files) {
      if (!grouped.has(f.batch)) grouped.set(f.batch, [])
      grouped.get(f.batch).push(f)
    }
    const focused = list.contains(document.activeElement) ? document.activeElement?.dataset.path : null
    const queue = me.admin && files.some((f) => ['pending', 'uncertain'].includes(f.state))
    list.innerHTML =
      (queue
        ? `<a href="#admin/pendingFiles" class="backlink">${icon('clock', 16)}${t('reviewPending')}</a>`
        : '') +
      (batches
        .map((b) => {
          const items = grouped.get(b.id) || [],
            info = b.fields
          const saved = items.filter((f) => f.state === 'saved').length
          const total = items.reduce((sum, f) => sum + f.size, 0)
          const received = items.reduce((sum, f) => sum + f.position, 0)
          const sending = items.some((f) => f.state === 'uploading')
          return `<article class="received">
      <div class="heading-row"><h3>${esc(info.name || info.email || t('client'))}</h3>
      ${saved ? ib('copy', t('batchPath'), `data-path="${b.id}"`) : ''}</div>
      <p class="muted">${date(b.created, true)}${info.name && info.email ? ', ' + esc(info.email) : ''}</p>
      ${info.comment ? `<p>${esc(info.comment)}</p>` : ''}
      ${(link.options.fields || []).map((q, i) => `<small><strong>${esc(q.label)}</strong> ${esc(info.answers[i])}</small>`).join('')}
      <div class="received-total"><strong>${plural('fileSaved', items.length, { done: format(saved) })}</strong>
       <small>${sending ? t('receiveBytes', { received: bytes(received), total: bytes(total) }) : bytes(total)}</small></div>
      ${sending && total ? `<progress max="${total}" value="${received}" aria-label="${t('queue')}"></progress>` : ''}
      ${items
        .map(
          (f) => `<div class="file-line" data-phase="${f.state}">
        ${icon(f.state === 'saved' ? 'check' : f.reason ? 'alert' : 'clock')}<span>${esc(f.name)}
         ${f.reason ? `<small>${esc(t(f.reason))}</small>` : ''}</span>
        <small>${f.state === 'uploading' && !f.position ? t('waitingForBytes') : t(f.state)}${f.state === 'uploading' && f.position ? ' ' + format(Math.floor((f.position * 100) / f.size)) + '%' : ''} (${bytes(f.size)})</small></div>`,
        )
        .join('')}
     </article>`
        })
        .join('') || `<p class="empty-text">${t('activityEmpty')}</p>`)
    for (const btn of $$('[data-path]', list)) {
      btn.onclick = () => busy(btn, () => copy(link.options.destination + '/ST-' + btn.dataset.path))
      if (btn.dataset.path === focused) btn.focus({ preventScroll: true })
    }
  }
  function schedule() {
    clearTimeout(timer)
    const active = data.files.some((f) => ['uploading', 'verifying', 'delivering'].includes(f.state))
    if (
      holder.isConnected &&
      data.watch &&
      (data.link.state === 'active' ||
        active ||
        data.files.some((f) => ['pending', 'uncertain'].includes(f.state)))
    ) {
      timer = setTimeout(() => check(true), active ? 2200 : 5000)
    }
  }
  async function check(background) {
    if (checking || !holder.isConnected) return
    if (background && document.hidden) {
      schedule()
      return
    }
    checking = true
    try {
      const next = await api(
        route + (data.watch ? '?watch=' + data.watch : ''),
        undefined,
        background ? { headers: { 'X-ST-Background': '1' } } : {},
      )
      if (!holder.isConnected) return
      warning.hidden = true
      if (!next.unchanged) {
        if (next.link.revision !== data.link.revision || next.link.state !== data.link.state) return render()
        data = next
        draw()
      }
    } catch (e) {
      if (!holder.isConnected) return
      if (e.status === 401 || e.status === 403 || e.status === 404) return render()
      warning.textContent = t('pausedSync')
      warning.hidden = false
    } finally {
      checking = false
      schedule()
    }
  }
  const refresh = $('[data-refresh]', holder)
  refresh.onclick = () => busy(refresh, () => check(false))
  draw()
  schedule()
}
