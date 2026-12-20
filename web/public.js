import {
  $,
  $$,
  app,
  cfg,
  init,
  t,
  esc,
  language,
  setLang,
  logo,
  footer,
  icon,
  art,
  button,
  ib,
  password,
  bindCommon,
  errText,
  showFatal,
  api,
  applyBrand,
  dialog,
  text,
  field,
  area,
  bytes,
  date,
  plural,
  report,
} from './core.js'
import { filePicker, register, manager, activeTransfers } from './transfer.js'

const id = location.pathname.split('/')[2],
  secret = location.hash.substring(1)
const prefix = '/api/l/' + id
let current = null,
  accessState = null
const template = (brand, inner, classes = '') => {
  const compact = brand?.layout === 'compact'
  app.innerHTML = `<div class="public-screen ${compact ? 'compact' : ''} ${classes}">
  ${compact ? '' : `<div class="public-art" aria-hidden="true"><img src="${art(brand)}" alt=""></div>`}
  <section class="public-panel">
   <header class="public-head">${brand ? logo(brand) : icon('lock', 24)}${language()}</header>
   <div class="public-body">${inner}</div>
   <div class="public-footer">${brand?.footer ? `<p>${esc(brand.footer)}</p>` : ''}${footer()}</div>
  </section>
 </div>`
  if (brand) applyBrand(brand, app)
  $('.language', app).onchange = async (e) => {
    await setLang(e.target.value, true)
    if (current) render()
    else if (accessState) gate(accessState)
    else unavailable()
  }
}
function unavailable(err) {
  document.title = t('linkUnavailable')
  const retry = err && !['unavailable', 'denied', 'not_found'].includes(err.key)
  template(
    cfg.brand,
    `<div class="stack"><h1>${t('linkUnavailable')}</h1><p class="muted">${retry ? esc(errText(err)) : t('linkUnavailableText')}</p>
 ${retry ? button('refresh', 'tryAgain', 'data-refresh') : ''}</div>`,
  )
  const b = $('[data-refresh]')
  if (b) b.onclick = () => location.reload()
}
async function setPublicLanguage(lang) {
  if (!localStorage.getItem('st-language') && lang && lang !== cfg.lang) await setLang(lang)
}
function gate(state) {
  accessState = state
  document.title = t('protected')
  const email = state.requires === 'email',
    verify = !!state.challenge
  template(
    state.brand || cfg.brand,
    `<form id="access" class="form"><h1>${t('protected')}</h1><p class="muted">${t(verify ? 'codeSent' : email ? 'enterEmail' : 'enterPassword')}</p>
  ${email ? field('email', text('email', state.email || '', `type="email" autocomplete="email" required ${verify ? 'readonly' : ''}`)) : password('password', 'autocomplete="current-password" required')}
  ${verify ? field('code', text('code', '', 'inputmode="numeric" pattern="[0-9]{6}" maxlength="6" autocomplete="one-time-code" required')) : ''}
  <p class="form-error" role="alert" hidden></p>
  <button class="btn primary large">${t(email && !verify ? 'sendCode' : 'next')}${icon('next')}</button>
  ${verify ? button('back', 'anotherAddress', 'data-again', 'ghost') : ''}</form>`,
    'protected',
  )
  bindCommon()
  if (verify) $('[data-again]').onclick = () => gate({ requires: 'email', brand: state.brand })
  $('#access').onsubmit = async (e) => {
    e.preventDefault()
    const form = e.currentTarget,
      btn = $('.primary', form),
      err = $('.form-error', form)
    const data = Object.fromEntries(new FormData(form))
    if (email) {
      data.action = verify ? 'verify' : 'code'
      if (verify) data.challenge = state.challenge
    }
    btn.disabled = true
    err.hidden = true
    try {
      const next = await api('/api/access', { id, secret, ...data })
      if (next.ok) {
        await view()
        return
      }
      gate({ ...next, email: data.email })
    } catch (e) {
      err.hidden = false
      err.textContent = errText(e)
    } finally {
      btn.disabled = false
    }
  }
}
function title() {
  const v = current
  return `<div class="public-title"><h1>${esc(v.title)}</h1>
 ${[v.brand.welcome, v.message]
   .filter(Boolean)
   .map((s) => `<p class="multiline">${esc(s)}</p>`)
   .join('')}
 ${v.expires ? `<div class="expiry">${icon('clock', 16)}${esc(t('expiresOn', { date: date(v.expires, true) }))}</div>` : ''}</div>`
}
const dlUrl = (f) => prefix + '/download/' + f.id + '?v=' + encodeURIComponent(f.stamp)
function renderDownload() {
  const files = current.files,
    b = current.brand
  const count = files.length,
    total = files.reduce((n, f) => n + f.size, 0)
  const url =
    count === 1 ? dlUrl(files[0]) : prefix + '/download/all?v=' + encodeURIComponent(current.zipStamp)
  const label = b.button || t(count === 1 ? 'download' : 'downloadAll')
  template(
    b,
    `${title()}${
      !count
        ? `<p class="hint">${t('noDownloads')}</p>`
        : `
 <div class="pack-heading"><strong>${plural('fileCount', count)}</strong><small>${bytes(total)}</small></div>
 <div class="download-list">${files
   .map((f, i) => {
     const preview = /\.(jpg|jpeg|png|gif|webp)$/i.test(f.name) && f.size <= 20 * 1024 * 1024
     return `<div class="download-line">${icon(preview ? 'image' : 'file', 22)}<div><strong>${esc(f.name)}</strong><small>${bytes(f.size)}</small></div>
   ${preview ? ib('eye', t('preview') + ' ' + f.name, `data-preview="${i}"`) : ''}<a class="icon" download href="${dlUrl(f)}" aria-label="${esc(t('download') + ' ' + f.name)}">${icon('request')}</a></div>`
   })
   .join('')}</div>
  <a class="btn primary large full" download href="${url}">${icon('request')}${esc(label)}</a>`
    }`,
    'downloads',
  )
  $$('[data-preview]').forEach(
    (btn) =>
      (btn.onclick = () => {
        const f = files[btn.dataset.preview]
        dialog(f.name, `<img src="${dlUrl(f)}&amp;preview=1" alt="${esc(f.name)}" class="preview-img">`)
      }),
  )
}
function renderRequest() {
  const v = current,
    f = v.form,
    b = v.brand
  template(
    b,
    `${title()}<div id="prior" hidden><h2>${t('yourUploads')}</h2><p id="upload-result" role="status"></p><div id="queue"></div></div>
 ${
   f.closed
     ? `<p class="hint">${t('requestClosed')}</p>`
     : `<form id="contribute" class="form">
 <div id="picker"></div><div class="two-fields">
 ${field('senderName', text('name', '', 'maxlength="140" autocomplete="name"'))}
 ${field('senderEmail', text('email', f.verifiedEmail, `type="email" maxlength="254" autocomplete="email" ${f.verifiedEmail ? 'readonly' : ''} ${f.receipt ? 'required' : ''}`))}
 </div>
 ${(f.fields || []).map((field, i) => `<label class="field"><span>${esc(field.label)}${field.required ? ' *' : ''}</span>${text('answer' + i, '', `maxlength="500" ${field.required ? 'required' : ''}`)}</label>`).join('')}
 ${field('senderNotes', area('comment', '', 'maxlength="2000"'))}
 ${f.receipt ? `<small>${t('receiptMail')}</small>` : ''}
 <p class="form-error" hidden role="alert"></p>
 <button class="btn primary large full" type="submit">${icon('send')}${esc(b.button || t('sendFiles'))}</button></form>
 ${button('plus', 'moreFiles', 'hidden data-more-files', 'secondary full')}`
 }`,
    'requests',
  )
  const queue = manager(prefix),
    form = $('#contribute'),
    prior = $('#prior'),
    more = $('[data-more-files]')
  function result(jobs) {
    if (queue.closed && more) more.hidden = true
    if (!jobs.length) return
    prior.hidden = false
    const label = jobs.every((j) => j.state === 'saved')
      ? 'uploadComplete'
      : jobs.some((j) => ['pending', 'uncertain'].includes(j.state))
        ? 'uploadPending'
        : ''
    const region = $('#upload-result'),
      message = label ? t(label) : ''
    if (region.textContent !== message) region.textContent = message
  }
  queue.mount($('#queue'), result)
  if (!form) return
  const picker = filePicker($('#picker'), f)
  more.onclick = () => {
    form.hidden = false
    more.hidden = true
    form.scrollIntoView({ block: 'start' })
  }
  form.onsubmit = async (e) => {
    e.preventDefault()
    const data = Object.fromEntries(new FormData(form))
    const fields = {
      name: data.name.trim(),
      email: data.email.trim(),
      comment: data.comment.trim(),
      answers: (f.fields || []).map((_, i) => data['answer' + i].trim()),
    }
    const submit = $('[type=submit]', form),
      err = $('.form-error', form)
    const old = submit.innerHTML
    submit.disabled = true
    submit.textContent = t('preparing')
    err.hidden = true
    try {
      const prepared = await picker.prepare()
      const q = await register(prefix, prepared, fields)
      prior.hidden = false
      form.hidden = true
      more.hidden = q.closed
      q.mount($('#queue'), result)
      picker.clear()
      prior.scrollIntoView({ block: 'start' })
    } catch (e) {
      err.textContent = errText(e)
      err.hidden = false
    } finally {
      submit.disabled = false
      submit.innerHTML = old
    }
  }
}
function render() {
  document.title = current.title + ' | ' + current.brand.name
  if (current.kind === 'request') renderRequest()
  else renderDownload()
}
async function view() {
  current = await api(prefix + '/view')
  await setPublicLanguage(current.language)
  render()
}
async function start() {
  await init()
  if (!/^[a-f0-9]{32}$/.test(id)) return unavailable()
  try {
    await view()
    return
  } catch (e) {
    if (e.status !== 401) {
      if (e.status === 410) {
        try {
          const mine = await api(prefix + '/files')
          if (mine.files?.length) {
            template(
              cfg.brand,
              `<h1>${t('yourUploads')}</h1><p>${t('requestClosed')}</p><div id="queue"></div>`,
            )
            const queue = manager(prefix)
            queue.merge(mine.files)
            queue.mount($('#queue'))
            return
          }
        } catch {}
      }
      return unavailable(e)
    }
  }
  if (!secret) return unavailable()
  try {
    const result = await api('/api/access', { id, secret })
    if (result.ok) return await view()
    await setPublicLanguage(result.language)
    gate(result)
  } catch (e) {
    unavailable(e)
  }
}
start().catch(showFatal)
