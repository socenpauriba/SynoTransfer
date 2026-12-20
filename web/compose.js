import {
  $,
  $$,
  cfg,
  t,
  esc,
  icon,
  logo,
  button,
  ib,
  field,
  text,
  area,
  select,
  check,
  dialog,
  api,
  password,
  bindCommon,
  errText,
  toast,
  busy,
  bytes,
  date,
  format,
  problem,
  report,
} from './core.js'
import { filePicker, register } from './transfer.js'
import { editBrand } from './brand.js'

const mib = 1024 ** 2
const units = (n) => Math.floor((n / mib) * 1000) / 1000
const number = (key, v, min, max, step = 1) =>
  text(key, v, `type="number" step="${step}" min="${min}" max="${max}" required`)
const names = { send: 'newSend', share: 'newShare', request: 'newRequest' }
const labels = { send: 'uploadAndCreate', request: 'createRequest', share: 'createShare' }
let preselected = [],
  stagedDraft = null
function selection(paths) {
  return [...paths]
    .map(
      (p, i) =>
        `<div class="file-line">${icon('file')}<span>${esc(p)}</span>${ib('close', t('remove') + ' ' + p, `data-delete="${i}"`)}</div>`,
    )
    .join('')
}
export function explorer(root, mode, initial, done) {
  let selection = new Set(initial || []),
    current = '',
    search = '',
    offset = 0,
    sequence = 0
  const history = []
  const receive = mode === 'receive'
  root.innerHTML = `<div class="browser">
 <div class="toolbar"><div class="actions">${ib('back', t('goUp'), 'data-up')}<strong class="crumb"></strong></div><label class="search">${icon('search')}<input type="search" placeholder="${t('findLink')}" aria-label="${t('search')}"></label></div>
 <div class="browser-list"></div><div class="browser-pager actions"></div><div class="selection-bar"></div></div>`
  const list = $('.browser-list', root),
    bar = $('.selection-bar', root),
    up = $('[data-up]', root),
    query = $('.search input', root)
  function selected(allowed) {
    if (mode === 'read') return
    bar.innerHTML = `<div class="actions">${receive ? '' : `<small>${t('selected', { n: selection.size })}</small>`}
   ${button(receive ? 'folder' : 'check', receive ? 'useFolder' : mode === 'page' ? 'newShare' : 'select', !allowed ? 'disabled' : '', 'primary')}</div>`
    $('button', bar).onclick = () => done(receive ? current : [...selection])
  }
  function go(p) {
    history.push([current, offset])
    offset = 0
    search = ''
    query.value = ''
    current = p
    load()
  }
  async function load() {
    const mine = ++sequence
    list.innerHTML = `<p class="muted">${t('loading')}</p>`
    bar.innerHTML = ''
    $('.browser-pager', root).innerHTML = ''
    $('.crumb', root).textContent = current || t('nasRoot')
    up.disabled = !history.length
    try {
      const result = await api(
        '/api/nas?' +
          new URLSearchParams({ path: current, offset, q: search, mode: receive ? 'receive' : 'browse' }),
      )
      if (sequence !== mine) return
      const nodes = result.nodes
      list.innerHTML =
        nodes
          .map(
            (n, i) => `<div class="browser-line">
    ${receive || mode === 'read' ? '' : `<input type="checkbox" data-row="${i}" aria-label="${esc(t('select') + ' ' + n.name)}" ${selection.has(n.path) ? 'checked' : ''}>`}
    <button type="button" class="browser-name" data-index="${i}">${icon(n.dir ? 'folder' : 'file', 21)}<span>${esc(n.name)}</span></button>
    <small>${n.dir ? '' : bytes(n.size)}</small><small>${n.modified ? date(n.modified * 1000) : ''}</small>${n.dir ? ib('right', t('openFolder') + ' ' + n.name, `data-index="${i}"`) : '<span></span>'}
    </div>`,
          )
          .join('') ||
        `<div class="empty-text">${t(search ? 'noResults' : receive && !current ? 'noAccess' : 'emptyFolder')}</div>`
      $$('[data-index]', list).forEach(
        (b) =>
          (b.onclick = () => {
            const n = nodes[b.dataset.index]
            if (n.dir) go(n.path)
            else $('[data-row="' + b.dataset.index + '"]', list)?.click()
          }),
      )
      $$('[data-row]', list).forEach(
        (c) =>
          (c.onchange = () => {
            const p = nodes[c.dataset.row].path
            if (c.checked) selection.add(p)
            else selection.delete(p)
            selected(selection.size > 0)
          }),
      )
      const pager = $('.browser-pager', root)
      pager.innerHTML =
        (offset ? button('back', 'previous', 'data-prev', 'ghost') : '') +
        (result.next >= 0 ? button('next', 'moreEntries', 'data-next', 'ghost') : '')
      if (offset)
        $('[data-prev]', pager).onclick = () => {
          offset = Math.max(0, offset - 100)
          load()
        }
      if (result.next >= 0)
        $('[data-next]', pager).onclick = () => {
          offset = result.next
          load()
        }
      selected(receive ? result.canReceive : selection.size > 0)
    } catch (e) {
      if (sequence === mine) list.innerHTML = `<p class="form-error">${esc(errText(e))}</p>`
    }
  }
  up.onclick = () => {
    if (history.length) {
      ;[current, offset] = history.pop()
      query.value = search = ''
      load()
    }
  }
  let timer
  query.oninput = () => {
    clearTimeout(timer)
    timer = setTimeout(() => {
      search = query.value.trim()
      offset = 0
      load()
    }, 280)
  }
  load()
}
function choose(mode, paths, done) {
  const d = dialog(t(mode === 'receive' ? 'chooseDest' : 'pickOriginals'), '<div id="browse"></div>', 'wide')
  explorer($('#browse', d), mode, paths, (value) => {
    done(value)
    d.close()
  })
}
function makeQuestions(root, saved) {
  let list = saved || []
  function read() {
    return $$('.question', root).map((line) => ({
      label: $('input[type=text]', line).value.trim(),
      required: $('input[type=checkbox]', line).checked,
    }))
  }
  function paint() {
    root.innerHTML = `${list
      .map(
        (
          f,
          i,
        ) => `<div class="question"><label class="field"><span>${t('customLabel')} ${i + 1}</span>${text('question', f.label, 'type="text" maxlength="100" required')}</label>
  ${check('required', 'required', f.required)}${ib('close', t('remove'), `data-del="${i}"`)}</div>`,
      )
      .join('')}
  ${list.length < 10 ? button('plus', 'addQuestion', 'data-add', 'ghost') : ''}`
    $$('[data-del]', root).forEach(
      (b) =>
        (b.onclick = () => {
          list = read()
          list.splice(b.dataset.del, 1)
          paint()
        }),
    )
    const add = $('[data-add]', root)
    if (add)
      add.onclick = () => {
        list = read()
        list.push({ label: '', required: false })
        paint()
        $$('[name=question]', root).at(-1)?.focus()
      }
  }
  paint()
  return read
}
export async function compose({ root, me, id, tab, head, explorer: isExplorer }) {
  if (isExplorer) {
    root.innerHTML = head(t('explorer')) + '<div id="browser"></div>'
    explorer($('#browser', root), me.canPublish ? 'page' : 'read', [], (selected) => {
      preselected = selected
      location.hash = 'new/share'
    })
    return
  }
  const kind = id
  if (!Object.hasOwn(names, kind) || (kind === 'share' && !me.canPublish)) throw problem('denied')
  const s = me.settings,
    p = s.policies[kind]
  let base = {}
  if (tab && /^[0-9a-f]{32}$/.test(tab)) {
    const prev = (await api('/api/links/' + tab)).link
    if (prev.kind === kind) base = { ...prev.options, emails: [] }
  }
  let brand = { ...(base.brand || s.brand) }
  const sharing = kind === 'share',
    request = kind === 'request',
    sending = kind === 'send'
  let paths = new Set(base.sources || preselected),
    dest = base.destination || s.inbox
  preselected = []
  const primary = p.allowed.includes(base.protection) ? base.protection : p.default
  root.innerHTML = `<a href="#home" class="backlink">${icon('back', 16)}${t('home')}</a>
 ${head(t(names[kind]))}
 <form id="compose" class="columns"><div class="form primary-form">
 ${sending ? '<div id="picker"></div>' : ''}
 ${
   sharing
     ? `<section class="stack"><div class="heading-row"><h2>${t('pickOriginals')}</h2>${button('folder', 'selectSources', 'data-choose')}</div>
  <div id="sources"></div><small>${t('sourceInfo')}</small></section>`
     : ''
 }
 ${field('title', text('title', base.title || '', `maxlength="140" placeholder="${esc(t('titleExample'))}" required`))}
 ${field('message', area('message', base.message || '', `maxlength="2400" placeholder="${esc(t(request ? 'aboutRequest' : 'aboutFiles'))}"`))}
 ${
   request
     ? `<div class="field"><span>${t('destination')}</span>
  <div class="path-box">${icon('folder')}<div><strong id="dest"></strong><small id="destHint"></small></div>${button('', 'change', 'data-dest', 'ghost')}</div></div>
  <details class="fold"><summary>${t('limits')}</summary><div class="stack">
   <div class="two-fields">${field('maxFile', number('maxFile', units(base.maxFile || s.maxFile), 0.001, units(s.maxFile), 'any'))}
   ${field('maxBatch', number('maxBatch', units(base.maxBatch || s.maxBatch), 0.001, units(s.maxBatch), 'any'))}</div>
   ${field('maxFiles', number('maxFiles', base.maxFiles || s.maxFiles, 1, s.maxFiles))}
   ${field('allowedExtensions', text('extensions', (base.extensions || []).join(', '), 'maxlength="450"'), t('extensionsHint'))}
   <div id="questions"></div></div></details>`
     : ''
 }
 ${
   sharing
     ? `<div class="stack">${field(
         'updateMode',
         select(
           'mode',
           [
             ['auto', t('automatic')],
             ['manual', t('manual')],
           ],
           base.automatic === false ? 'manual' : 'auto',
         ),
       )}
 <small id="manual-hint" hidden>${t('manualHint')}</small>
 ${check('includeNew', 'includeNew', base.includeNew !== false)}</div>`
     : ''
 }
 <div class="brand-box"><div class="brand-chip"></div>${button('palette', 'customBrand', 'data-brand', 'ghost')}</div>
 </div>
 <aside class="side-form form">
 <h2>${t('linkOptions')}</h2>
 ${field(
   'protection',
   select(
     'protection',
     p.allowed.map((v) => [v, t(v === 'email' ? 'emailCode' : v)]),
     primary,
   ),
 )}
 <div id="guard-password">${password('password', 'autocomplete="new-password" minlength="10" maxlength="256"')}</div>
 ${field('recipients', text('emails', '', 'type="email" multiple maxlength="3000" autocomplete="off"'), t('separateEmails'))}
 ${s.provider === 'capture' ? `<small data-mail-note hidden>${t('captureLabel')}</small>` : ''}
 <div id="validity">${field('linkDays', number('days', Math.min(p.maxDays, base.days || p.days), 1, p.maxDays))}</div>
 ${p.permanent ? check('permanent', 'noExpiry', base.days === 0) : ''}
 ${field(request ? 'maxContributions' : 'maxUses', number('maxUses', base.maxUses || 0, 0, 1000000), t(request ? 'noLimit' : 'maxUsesInfo'))}
 ${field('language', select('language', Object.entries(cfg.languages), base.language || cfg.lang))}
 ${check('notify', request ? 'notifyReceived' : 'notifyMe', base.notify ?? !!me.email)}
 ${request ? `<div id="receipt-choice">${check('receipt', 'confirmReceipt', !!base.receipt)}</div>` : ''}
 <p class="form-error" hidden role="alert"></p>
 <button type="submit" class="btn primary large full">${icon(kind)}${t(labels[kind])}</button>
 </aside></form>`
  const form = $('#compose', root)
  const controls = form.elements
  const picker = sending && filePicker($('#picker', root), { ...s, maxBatch: me.sendLimit || s.maxBatch })
  const fields = request && makeQuestions($('#questions', root), base.fields)
  const redraw = () => {
    if (request) {
      $('#dest', root).textContent = dest || t('chooseDest')
      $('#destHint', root).textContent = dest ? (dest === s.inbox ? t('inbox') : '') : t('noInbox')
    }
    if (sharing) {
      const list = $('#sources', root)
      list.innerHTML = selection(paths)
      $$('button', list).forEach(
        (b) =>
          (b.onclick = () => {
            paths.delete([...paths][Number(b.dataset.delete)])
            redraw()
          }),
      )
      $('#manual-hint', root).hidden = controls.mode.value === 'auto'
    }
    $('.brand-chip', root).innerHTML = logo(brand)
    const privacy = controls.protection.value
    $('#guard-password', root).hidden = controls.password.disabled = privacy !== 'password'
    controls.password.required = privacy === 'password'
    controls.emails.required = privacy === 'email'
    controls.emails.closest('.field').querySelector('small').textContent = t(
      privacy === 'email' ? 'verifiedAddresses' : 'separateEmails',
    )
    if (request) $('#receipt-choice', root).hidden = privacy !== 'email'
    if (p.permanent) $('#validity', root).hidden = controls.days.disabled = controls.permanent.checked
    if (s.provider === 'capture')
      $('[data-mail-note]', root).hidden = !controls.emails.value && !controls.notify.checked
  }
  if (sharing)
    $('[data-choose]', root).onclick = () =>
      choose('share', paths, (results) => {
        paths = new Set(results)
        redraw()
      })
  if (request)
    $('[data-dest]', root).onclick = () =>
      choose('receive', [], (v) => {
        dest = v
        redraw()
      })
  $('[data-brand]', root).onclick = () =>
    editBrand(
      brand,
      s.brand,
      () => ({
        kind,
        title: controls.title.value,
        message: controls.message.value,
        language: controls.language.value,
      }),
      (b) => {
        brand = b
        redraw()
      },
    )
  controls.protection.onchange = controls.emails.oninput = controls.notify.onchange = redraw
  if (sharing) controls.mode.onchange = redraw
  if (p.permanent) controls.permanent.onchange = redraw
  redraw()
  form.addEventListener(
    'invalid',
    (e) => {
      const fold = e.target.closest('details')
      if (fold) fold.open = true
    },
    true,
  )
  let draft, requestKey, lastData
  form.onsubmit = async (e) => {
    e.preventDefault()
    const submit = $('[type=submit]', form),
      err = $('.form-error', form),
      old = submit.innerHTML
    submit.disabled = true
    submit.textContent = t('preparing')
    err.hidden = true
    try {
      const v = Object.fromEntries(new FormData(form))
      if (sharing && !paths.size) throw problem('noSources')
      if (request && !dest) throw problem('noInbox')
      const selection = sending ? await picker.prepare() : null
      const options = {
        title: v.title.trim(),
        message: v.message.trim(),
        brand,
        protection: v.protection,
        emails: v.emails
          .split(',')
          .map((s) => s.trim())
          .filter(Boolean),
        language: v.language,
        notify: !!v.notify,
        days: v.permanent ? 0 : +v.days,
        maxUses: +v.maxUses,
        ...(sending ? { expected: selection.files.length } : {}),
        ...(sharing ? { sources: [...paths], includeNew: !!v.includeNew, automatic: v.mode === 'auto' } : {}),
        ...(request
          ? {
              destination: dest,
              fields: fields(),
              receipt: v.protection === 'email' && !!v.receipt,
              maxFiles: +v.maxFiles,
              maxFile: Math.floor(+v.maxFile * mib),
              maxBatch: Math.floor(+v.maxBatch * mib),
              extensions: v.extensions
                .toLowerCase()
                .split(/[ ,]+/)
                .map((x) => x.replace(/^\./, ''))
                .filter(Boolean),
            }
          : {}),
      }
      const data = { kind, options, password: v.password || '', settingsRevision: me.settingsRevision }
      const signature = JSON.stringify(data)
      if (lastData !== signature) {
        requestKey = crypto.randomUUID().replaceAll('-', '')
        lastData = signature
      }
      if (!draft || draft.key !== requestKey)
        draft = { key: requestKey, link: await api('/api/links', { key: requestKey, ...data }) }
      const link = draft.link
      if (sending) await register('/api/links/' + link.id, selection)
      location.hash = 'links/' + link.id + (sending ? '/publish' : '/created')
    } catch (e) {
      err.textContent = errText(e)
      err.hidden = false
      err.scrollIntoView({ block: 'nearest' })
    } finally {
      submit.disabled = false
      submit.innerHTML = old
    }
  }
}
