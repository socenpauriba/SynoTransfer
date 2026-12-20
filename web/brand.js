import {
  $,
  $$,
  cfg,
  t,
  esc,
  icon,
  logo,
  button,
  field,
  text,
  area,
  select,
  dialog,
  api,
  art,
  mediaUrl,
  applyBrand,
  report,
  toast,
  busy,
} from './core.js'
const keys = [
  'name',
  'accent',
  'background',
  'font',
  'layout',
  'welcome',
  'footer',
  'button',
  'body',
  'subject',
]
export function brandEditor(root, initial, general, info = () => ({})) {
  let brand = { ...initial }
  let view = 'desktop'
  let dictionary = cfg.strings
  const requested = info().language
  if (requested && requested !== cfg.lang && cfg.languages[requested]) {
    api('/i18n/' + encodeURIComponent(requested))
      .then((v) => {
        dictionary = v
        if (root.isConnected) preview()
      })
      .catch(report)
  }
  function read() {
    for (const key of keys) {
      const el = $('[name=brand_' + key + ']', root)
      if (el) brand[key] = el.value.trim()
    }
    return { ...brand }
  }
  function preview() {
    const b = read()
    const box = $('[data-brand-view]', root)
    const tr = (key, values = {}) =>
      (dictionary[key] || t(key)).replace(/\{(\w+)\}/g, (_, name) => values[name] ?? '')
    const data = info(),
      title = data.title || tr('previewTitle')
    box.className = 'brand-sample ' + view
    applyBrand(b, box)
    $$('[data-view]', root).forEach((btn) => {
      btn.classList.toggle('current', btn.dataset.view === view)
      btn.setAttribute('aria-pressed', String(btn.dataset.view === view))
    })
    const request = data.kind === 'request'
    const action = b.button || tr(view === 'mail' ? 'mail_action' : request ? 'sendFiles' : 'downloadFiles')
    const invitation = b.subject || tr(request ? 'invitation_request' : 'invite_subject', { brand: b.name })
    const sample = `${logo(b)}<h3>${esc(title)}</h3>
   ${view === 'mail' ? `<p>${esc(b.body || tr(request ? 'request_text' : 'invite_text'))}</p>` : b.welcome ? `<p>${esc(b.welcome)}</p>` : ''}
   ${data.message ? `<p>${esc(data.message)}</p>` : ''}
   <span class="btn primary">${esc(action)}</span>
   ${b.footer ? `<small>${esc(b.footer)}</small>` : ''}`
    if (view === 'mail') {
      box.innerHTML = `<div class="sample-mail"><strong>${esc(invitation)}</strong><div class="sample-body">${sample}</div></div>`
    } else {
      box.innerHTML = `<div class="sample-page ${b.layout}">${b.layout === 'split' ? `<img class="sample-art" alt="" src="${art(b)}">` : ''}<div class="sample-body">${sample}</div></div>`
    }
  }
  function paint() {
    const option = (k) => [k, t(k)]
    const media = (k) => `<div class="media-field"><span class="label">${t(k)}</span>
   <div class="media-input">${brand[k] ? `<img src="${mediaUrl(brand[k])}" alt="">` : ''}
    <input type="file" data-upload="${k}" accept="image/png,image/jpeg" hidden>
    ${button('image', 'pickImage', `data-pick="${k}"`, 'secondary')}
    ${brand[k] ? button('', 'remove', `data-delete="${k}"`, 'ghost') : ''}</div></div>`
    root.innerHTML = `<div class="brand-editor">
   <div class="stack">
   ${field('brandName', text('brand_name', brand.name, 'maxlength="80" required'))}
   <div class="two-fields">${field('accent', text('brand_accent', brand.accent, 'type="color"'))}${field('background', text('brand_background', brand.background, 'type="color"'))}</div>
   <div class="two-fields">${field('font', select('brand_font', ['sans', 'serif', 'mono'].map(option), brand.font))}${field('layout', select('brand_layout', ['split', 'compact'].map(option), brand.layout))}</div>
   ${media('logo')}${media('art')}
   ${field('welcome', area('brand_welcome', brand.welcome, 'maxlength="600"'))}
   ${field('buttonText', text('brand_button', brand.button, 'maxlength="56"'))}
   ${field('footer', area('brand_footer', brand.footer, 'maxlength="500"'))}
   <h3>${t('mailTemplate')}</h3>
   ${field('subject', text('brand_subject', brand.subject, 'maxlength="120"'))}
   ${field('mailText', area('brand_body', brand.body, 'maxlength="1800"'))}
   ${general ? button('refresh', 'useDefault', 'data-reset-brand', 'ghost') : ''}
   </div>
   <div class="preview-column">
   <nav class="tabs compact" aria-label="${t('preview')}">${[
     ['desktop', 'previewDesktop'],
     ['phone', 'previewPhone'],
     ['mail', 'previewEmail'],
   ]
     .map(([k, label]) => `<button type="button" data-view="${k}">${t(label)}</button>`)
     .join('')}</nav>
   <section data-brand-view></section></div></div>`
    $$('[data-view]', root).forEach(
      (btn) =>
        (btn.onclick = () => {
          view = btn.dataset.view
          preview()
        }),
    )
    $$('[data-pick]', root).forEach(
      (btn) => (btn.onclick = () => $('[data-upload=' + btn.dataset.pick + ']', root).click()),
    )
    $$('[data-delete]', root).forEach(
      (btn) =>
        (btn.onclick = () => {
          read()
          brand[btn.dataset.delete] = ''
          paint()
        }),
    )
    $$('[data-upload]', root).forEach(
      (input) =>
        (input.onchange = async () => {
          const f = input.files[0]
          if (!f) return
          if (f.size > 4 * 1024 * 1024) {
            toast(t('image_limit'), true)
            return
          }
          await busy($('[data-pick=' + input.dataset.upload + ']', root), async () => {
            const result = await api('/api/media', undefined, {
              method: 'POST',
              headers: { 'Content-Type': f.type },
              body: f,
            })
            read()
            brand[input.dataset.upload] = result.id
            paint()
          })
        }),
    )
    if (general)
      $('[data-reset-brand]', root).onclick = () => {
        brand = { ...general }
        paint()
      }
    root.oninput = preview
    preview()
  }
  paint()
  return { read, preview }
}
export function editBrand(brand, def, info, commit) {
  const d = dialog(
    t('customBrand'),
    `<form id="brand-form"><div id="brand-edit"></div><div class="modal-actions actions end">${button('', 'cancel', 'data-cancel')}<button class="btn primary" type="submit">${t('save')}</button></div></form>`,
    'wide',
  )
  const ed = brandEditor($('#brand-edit', d), brand, def, info)
  $('[data-cancel]', d).onclick = () => d.close()
  $('#brand-form', d).onsubmit = (e) => {
    e.preventDefault()
    commit(ed.read())
    d.close()
  }
}
