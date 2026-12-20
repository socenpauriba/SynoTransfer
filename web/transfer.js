import {
  $,
  $$,
  api,
  bytes,
  format,
  esc,
  t,
  icon,
  button,
  ib,
  plural,
  problem,
  errText,
  toast,
  report,
  confirmBox,
  date,
  check,
} from './core.js'
const CHUNK = 4 * 1024 * 1024
const transfers = new Map()
const uid = () => crypto.randomUUID().replaceAll('-', '')
function sleep(ms, signal) {
  return new Promise((resolve) => {
    function finish() {
      clearTimeout(timer)
      signal.removeEventListener('abort', finish)
      resolve()
    }
    const timer = setTimeout(finish, ms)
    if (signal.aborted) finish()
    else signal.addEventListener('abort', finish, { once: true })
  })
}
const hash = async (b) => new Uint8Array(await crypto.subtle.digest('SHA-256', b))
const hex = (b) => Array.from(b, (v) => v.toString(16).padStart(2, '0')).join('')
const b64 = (b) => btoa(String.fromCharCode(...b))
const part = async (f, start, len) => hash(await f.slice(start, start + len).arrayBuffer())
async function fingerprint(file, legacy = false) {
  const sample = 64 * 1024
  const a = await part(file, 0, sample)
  const b = await part(file, Math.max(0, file.size - sample), sample)
  const start = legacy ? file.size + ':' + file.lastModified + ':' : file.size + ':'
  return (legacy ? '' : 'blocks:') + hex(await hash(new TextEncoder().encode(start + hex(a) + ':' + hex(b))))
}
function safeName(name) {
  const parts = name.normalize('NFC').split('/')
  if (
    parts.length > 33 ||
    parts.some(
      (v) =>
        !v ||
        v.trim() !== v ||
        v.endsWith('.') ||
        /[\p{Cc}\p{Cf}\\:*?"<>|]/u.test(v) ||
        new TextEncoder().encode(v).length > 240 ||
        ['#recycle', '#snapshot', '@eadir', '.snapshot', '.ds_store', '@tmp', '@sharesnap'].includes(
          v.toLowerCase(),
        ),
    )
  )
    throw problem('bad_name')
  return parts.join('/')
}
async function scanEntry(item, prefix, add) {
  if (item.isFile) {
    const f = await new Promise((ok, no) => item.file(ok, no))
    if (f.name !== '.DS_Store') add({ file: f, relative: prefix + f.name })
  } else if (item.isDirectory) {
    const reader = item.createReader()
    while (true) {
      const entries = await new Promise((ok, no) => reader.readEntries(ok, no))
      if (!entries.length) break
      for (const node of entries) await scanEntry(node, prefix + item.name + '/', add)
    }
  }
}
export function filePicker(root, limits) {
  const list = []
  let key = uid(),
    shown = 30,
    locked = false
  const ext = limits.extensions || []
  root.innerHTML = `<div class="drop">
  <input type="file" data-files hidden multiple><input type="file" data-folder multiple webkitdirectory hidden>
  <div class="paper">${icon('upload', 31)}</div><h3>${t('dropFiles')}</h3>
  <div class="actions centered">${button('plus', 'selectFiles', 'data-choose', 'primary')}${button('folder', 'selectFolder', 'data-dir')}</div>
  </div><div class="selection"></div>
  <p class="limits">${t('fileLimit', { count: format(limits.maxFiles), size: bytes(limits.maxFile), total: bytes(limits.maxBatch) })} ${ext.length ? esc(t('allowedExtensions') + ' (' + ext.join(', ') + ')') : ''}</p>`
  const drop = $('.drop', root),
    sel = $('.selection', root),
    files = $('[data-files]', root),
    folder = $('[data-folder]', root)
  if (ext.length) files.accept = ext.map((x) => '.' + x).join(',')
  let preserve = true
  const name = (o) => safeName(preserve ? o.relative : o.file.name)
  function render() {
    key = uid()
    sel.innerHTML = list.length
      ? `<div class="selection-title"><strong>${plural('fileCount', list.length)} (${bytes(list.reduce((n, x) => n + x.file.size, 0))})</strong>${list.some((o) => o.relative.includes('/')) ? check('preserve', 'keepFolders', preserve) : ''}</div>
   ${list
     .slice(0, shown)
     .map(
       (o, i) =>
         `<div class="file-line">${icon('file')}<span>${esc(preserve ? o.relative : o.file.name)}</span><small>${bytes(o.file.size)}</small>${ib('close', t('remove') + ' ' + o.file.name, `data-delete="${i}"`)}</div>`,
     )
     .join('')}
   ${shown < list.length ? button('', 'more', 'data-more', 'ghost') : ''}`
      : ''
    $$('[data-delete]', sel).forEach(
      (b) =>
        (b.onclick = () => {
          if (!locked) {
            list.splice(Number(b.dataset.delete), 1)
            render()
          }
        }),
    )
    const more = $('[data-more]', sel)
    if (more)
      more.onclick = () => {
        shown += 50
        render()
      }
    const keep = $('input[name=preserve]', sel)
    if (keep)
      keep.onchange = () => {
        preserve = keep.checked
        render()
      }
  }
  function append(entries) {
    let bytesUsed = list.reduce((n, x) => n + x.file.size, 0)
    for (const entry of entries) {
      if (entry.file.name === '.DS_Store') continue
      const f = entry.file
      if (list.length >= limits.maxFiles) throw problem('count')
      if (f.size > limits.maxFile) throw problem('file_limit')
      if (bytesUsed + f.size > limits.maxBatch) throw problem('batch_limit')
      if (ext.length && (!f.name.includes('.') || !ext.includes(f.name.split('.').pop().toLowerCase())))
        throw problem('extension')
      name(entry)
      bytesUsed += f.size
      list.push(entry)
    }
  }
  for (const [input, selector] of [
    [files, '[data-choose]'],
    [folder, '[data-dir]'],
  ]) {
    $(selector, root).onclick = () => {
      if (!locked) input.click()
    }
    input.onchange = () => {
      try {
        append([...input.files].map((f) => ({ file: f, relative: f.webkitRelativePath || f.name })))
      } catch (e) {
        report(e)
      } finally {
        input.value = ''
        render()
      }
    }
  }
  drop.ondragover = (e) => {
    e.preventDefault()
    drop.classList.add('over')
  }
  drop.ondragleave = (e) => {
    if (!drop.contains(e.relatedTarget)) drop.classList.remove('over')
  }
  drop.ondrop = async (e) => {
    e.preventDefault()
    drop.classList.remove('over')
    if (locked) return
    const files = [...e.dataTransfer.files]
    const entries = [...e.dataTransfer.items].map((it) => it.webkitGetAsEntry?.()).filter(Boolean)
    const arr = []
    try {
      if (entries.length) {
        for (const entry of entries)
          await scanEntry(entry, '', (v) => {
            arr.push(v)
            if (arr.length > limits.maxFiles) throw problem('count')
          })
        append(arr)
      } else append(files.map((f) => ({ file: f, relative: f.name })))
    } catch (e) {
      report(e)
    } finally {
      render()
    }
  }
  return {
    get count() {
      return list.length
    },
    clear() {
      list.splice(0)
      render()
    },
    async prepare() {
      if (!list.length) throw problem('needFile')
      locked = true
      try {
        const originals = new Map(),
          files = []
        const seen = new Set()
        for (const o of list) {
          const path = name(o),
            lower = path.toLowerCase()
          if (seen.has(lower)) throw problem('duplicate')
          seen.add(lower)
          originals.set(path, o.file)
          files.push({ name: path, size: o.file.size, fingerprint: await fingerprint(o.file) })
        }
        return { key, files, originals }
      } finally {
        locked = false
      }
    },
  }
}
export async function register(prefix, selection, fields = {}) {
  const batch = await api(prefix + '/batches', { key: selection.key, files: selection.files, fields })
  if (batch.chunkSize !== CHUNK) throw problem('protocol')
  const session = manager(prefix)
  session.closed = !!batch.closed
  session.merge(batch.files, false)
  for (const f of batch.files) {
    const job = session.jobs.get(f.id)
    if (job && job.state === 'uploading') {
      job.source = selection.originals.get(f.name)
      job.local = 'waiting'
    }
  }
  session.pump()
  return session
}
const group = (f) => {
  const state = f.local || f.state
  if (['ready', 'saved'].includes(state)) return 'done'
  if (['pending', 'uncertain', 'paused', 'needsFile'].includes(state)) return 'attention'
  if (['error', 'cancelled', 'expired'].includes(state)) return 'failed'
  return 'working'
}
function label(f) {
  return f.local || f.state
}
const percent = (f) => (f.size ? Math.floor((f.position * 100) / f.size) : 100)
function seconds(s) {
  return s >= 3600
    ? format(s / 3600) + ' h'
    : s >= 60
      ? Math.round(s / 60) + ' min'
      : Math.max(1, Math.round(s)) + ' s'
}
function hasPending(f) {
  return ['verifying', 'delivering', 'pending', 'uncertain'].includes(f.state)
}
export function manager(prefix) {
  if (!transfers.has(prefix)) transfers.set(prefix, new Queue(prefix))
  return transfers.get(prefix)
}
export function stopTransfers() {
  for (const q of transfers.values()) q.destroy()
  transfers.clear()
}
export function activeTransfers() {
  return [...transfers.values()].filter((q) =>
    [...q.jobs.values()].some((j) => j.source && j.state === 'uploading'),
  )
}
window.addEventListener('beforeunload', (event) => {
  if (activeTransfers().length) {
    event.preventDefault()
    event.returnValue = ''
  }
})
const running = new Set()
class Queue {
  constructor(prefix) {
    this.prefix = prefix
    this.jobs = new Map()
    this.limit = 50
    this.filter = 'all'
    this.timer = null
    this.disposed = false
    this.started = performance.now()
    this.sent = 0
    this.public = prefix.startsWith('/api/l/')
  }
  merge(records, full = true) {
    for (const f of records) {
      const cur = this.jobs.get(f.id)
      if (!cur) {
        this.jobs.set(f.id, { ...f, local: f.state === 'uploading' ? 'needsFile' : '', attempts: 0 })
        continue
      }
      if (cur.running && f.state === 'uploading') continue
      const prior = cur.state
      if (new Date(f.changed) < new Date(cur.changed)) continue
      Object.assign(cur, f)
      if (f.state !== 'uploading') {
        cur.local = ''
        cur.issue = ''
        if (['saved', 'ready', 'cancelled', 'pending', 'uncertain'].includes(f.state))
          cur.source = cur.bound = null
      } else if (!cur.source) {
        cur.local = 'needsFile'
      } else if (prior !== 'uploading') {
        cur.local = 'waiting'
      }
    }
    this.render()
    if (full) this.pump()
  }
  mount(root, onChange) {
    this.root = root
    this.onChange = onChange
    this.limit = 50
    this.render()
    this.sync()
  }
  schedule(ms = 1100) {
    clearTimeout(this.timer)
    if (!this.disposed) this.timer = setTimeout(() => this.sync(), ms)
  }
  async sync() {
    if (this.disposed) return
    try {
      const data = await api(this.prefix + '/files', undefined, { headers: { 'X-ST-Background': '1' } })
      if (data.closed) this.closed = true
      this.merge(data.files)
      if (this.root?.isConnected) this.onChange?.(data.files)
      const all = [...this.jobs.values()]
      if (all.some((f) => ['verifying', 'delivering'].includes(f.state) || f.running)) this.schedule()
      else if (all.some(hasPending) && this.root?.isConnected) this.schedule(12000)
    } catch (e) {
      if (e.status === 401 || e.status === 410) return
      this.schedule(5000)
    }
  }
  pump() {
    if (this.disposed) return
    for (const f of this.jobs.values()) {
      if (running.size >= 3) break
      if (f.running || !f.source || f.state !== 'uploading' || f.local !== 'waiting') continue
      f.running = true
      running.add(f)
      this.upload(f)
        .catch((e) => {
          if (e?.name !== 'AbortError') {
            f.issue = e.key || 'network'
            f.local = 'error'
          }
        })
        .finally(() => {
          f.running = false
          running.delete(f)
          this.render()
          this.schedule(100)
          for (const queue of transfers.values()) queue.pump()
        })
    }
  }
  async bindSource(job, path, signal) {
    if (!job.fingerprint.startsWith('blocks:')) return
    if (job.bound === job.source) {
      if (job.position === 0) await api(path + '/proof', { proof: job.proof }, { signal })
      return
    }
    const source = job.source
    job.local = 'preflight'
    job.checked = 0
    this.render()
    // Keep the commitment per file. Other files finish while this one is scanned.
    const chunks = Math.ceil(source.size / CHUNK)
    const hashes = new Uint8Array(chunks * 32)
    let painted = performance.now()
    for (let i = 0; i < chunks; i++) {
      if (signal.aborted || source !== job.source) throw new DOMException('', 'AbortError')
      const block = await part(source, i * CHUNK, CHUNK)
      hashes.set(block, i * 32)
      job.checked = Math.floor((100 * (i + 1)) / chunks)
      if (performance.now() - painted > 200) {
        this.render()
        painted = performance.now()
      }
    }
    const proof = hex(await hash(hashes))
    if (job.proof && proof !== job.proof) throw problem('wrong_file')
    job.proof = proof
    job.bound = source
    if (job.position === 0) await api(path + '/proof', { proof }, { signal })
  }
  async checkPrefix(job, offset, signal) {
    if (offset === 0) return
    job.local = 'checking'
    this.render()
    let pos = 0
    while (pos < offset) {
      const result = await api(this.prefix + '/uploads/' + job.id + '/prefix?from=' + pos, undefined, {
        signal,
      })
      if (!result.hashes.length) throw problem('offset')
      for (const expected of result.hashes) {
        if (signal.aborted) throw new DOMException('', 'AbortError')
        if (hex(await part(job.source, pos, CHUNK)) !== expected) throw problem('wrong_file')
        pos += Math.min(CHUNK, offset - pos)
        if (pos === offset) break
      }
    }
  }
  async upload(f) {
    const path = this.prefix + '/uploads/' + f.id
    f.ctrl = new AbortController()
    const signal = f.ctrl.signal
    f.issue = ''
    f.local = 'uploading'
    this.render()
    let failures = 0,
      confirmed = -1,
      spaceWait = 1200
    while (!signal.aborted && !this.disposed) {
      try {
        const head = await api(path, undefined, { method: 'HEAD', raw: true, signal })
        const offset = head.headers.get('Upload-Offset')
        if (offset === null) throw problem('protocol')
        f.position = Number(offset)
        if (!Number.isSafeInteger(f.position) || f.position < 0 || f.position > f.size)
          throw problem('offset')
        if (f.position === f.size) {
          f.state = 'verifying'
          f.local = ''
          break
        }
        await this.bindSource(f, path, signal)
        if (confirmed !== f.position) await this.checkPrefix(f, f.position, signal)
        f.local = 'uploading'
        while (f.position < f.size) {
          const n = Math.min(CHUNK, f.size - f.position)
          const body = await f.source.slice(f.position, f.position + n).arrayBuffer()
          if (body.byteLength !== n) throw problem('wrong_file')
          const sum = b64(await hash(body)),
            start = performance.now()
          const result = await api(path, undefined, {
            method: 'PATCH',
            raw: true,
            signal,
            body,
            headers: {
              'Tus-Resumable': '1.0.0',
              'Upload-Offset': String(f.position),
              'Upload-Checksum': 'sha256 ' + sum,
              'Content-Type': 'application/offset+octet-stream',
            },
          })
          const end = Number(result.headers.get('Upload-Offset'))
          if (end !== f.position + n) throw problem('offset')
          f.position = end
          confirmed = end
          failures = 0
          this.sent += n
          f.speed = (n * 1000) / Math.max(1, performance.now() - start)
          this.render()
        }
        f.state = 'verifying'
        f.local = ''
        break
      } catch (e) {
        if (signal.aborted) return
        if (e.status === 507 && e.key === 'space') {
          f.local = 'waitingSpace'
          f.speed = 0
          this.render()
          await sleep(spaceWait, signal)
          spaceWait = Math.min(30000, spaceWait * 2)
          continue
        }
        if (
          !(
            ['network', 'offset', 'busy', 'offline'].includes(e.key) ||
            (e.status >= 500 && e.status !== 507)
          ) ||
          failures >= 4
        )
          throw e
        f.local = 'retrying'
        f.speed = 0
        failures++
        f.attempts++
        this.render()
        await sleep(Math.min(10000, 900 * 2 ** failures), signal)
      }
    }
  }
  destroy() {
    this.disposed = true
    clearTimeout(this.timer)
    for (const job of this.jobs.values()) job.ctrl?.abort()
    this.jobs.clear()
  }
  pause(f) {
    if (f.state !== 'uploading' || !f.source) return
    f.ctrl?.abort()
    f.local = 'paused'
    this.render()
  }
  async retry(f, source) {
    if (source) {
      if (
        source.size !== f.size ||
        (await fingerprint(source, !f.fingerprint.startsWith('blocks:'))) !== f.fingerprint
      )
        throw problem('wrong_file')
      f.source = source
    }
    if (f.state === 'error') {
      if (!f.source && ['checksum', 'spool_lost'].includes(f.reason)) {
        this.reselect(f)
        return
      }
      await api(this.prefix + '/uploads/' + f.id + '/action', { action: 'retry' })
      this.schedule(1)
      return
    }
    if (!f.source) {
      this.reselect(f)
      return
    }
    f.issue = ''
    f.local = 'waiting'
    this.render()
    this.pump()
  }
  reselect(f) {
    const input = document.createElement('input')
    input.type = 'file'
    input.onchange = () => {
      if (input.files[0]) this.retry(f, input.files[0]).catch(report)
    }
    input.click()
  }
  async cancel(f) {
    if (!(await confirmBox(t('stopUpload'), t(this.public ? 'stopDesc' : 'cancelBatch'), 'cancelUpload')))
      return
    this.pause(f)
    await api(this.prefix + '/uploads/' + f.id + '/action', { action: 'cancel' })
    f.source = null
    f.state = 'cancelled'
    f.local = ''
    this.render()
    this.schedule(10)
  }
  receipts() {
    const data = [...this.jobs.values()]
      .filter((f) => f.receipt)
      .map(({ name, size, digest, receipt, changed }) => ({
        name,
        size,
        sha256: digest,
        receipt,
        savedAt: changed,
      }))
    const href = URL.createObjectURL(new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' }))
    const a = document.createElement('a')
    a.href = href
    a.download = 'receipts.json'
    a.click()
    setTimeout(() => URL.revokeObjectURL(href), 3000)
  }
  render() {
    if (!this.root?.isConnected || this.paintPending) return
    this.paintPending = true
    requestAnimationFrame(() => {
      this.paintPending = false
      if (this.root?.isConnected) this.paint()
    })
  }
  paint() {
    const jobs = [...this.jobs.values()]
    if (!jobs.length) {
      this.root.innerHTML = ''
      return
    }
    const counts = { all: jobs.length, working: 0, done: 0, attention: 0, failed: 0 }
    let size = 0,
      pos = 0,
      speed = 0
    for (const job of jobs) {
      counts[group(job)]++
      size += job.size
      pos += job.position
      if (job.running && job.speed) speed += job.speed
    }
    const filtered = jobs.filter((f) => this.filter === 'all' || group(f) === this.filter)
    const pct = size ? Math.min(100, Math.floor((pos * 100) / size)) : 100
    const busy = jobs.some(
      (f) =>
        f.source &&
        ['uploading', 'waiting', 'retrying', 'checking', 'preflight', 'waitingSpace'].includes(label(f)),
    )
    const paused = jobs.some((f) => label(f) === 'paused')
    const retry = jobs.filter(
      (f) =>
        label(f) === 'error' &&
        f.issue !== 'wrong_file' &&
        (f.source || (f.state === 'error' && !['checksum', 'spool_lost'].includes(f.reason))),
    ).length
    const openReceipts = new Set($$('details[open]', this.root).map((d) => d.dataset.id))
    const prev = this.root.contains(document.activeElement)
      ? [document.activeElement.dataset.do, document.activeElement.dataset.job]
      : null
    this.root.innerHTML = `<section class="queue">
    <div class="queue-top"><strong>${plural(this.public ? 'fileSaved' : 'fileReady', counts.all, { done: format(counts.done) })}</strong>
    <div class="actions">${busy ? button('pause', 'pauseAll', 'data-do="pauseAll"', 'ghost') : ''}${paused ? button('play', 'resumeAll', 'data-do="resumeAll"', 'ghost') : ''}${retry ? button('refresh', retry === 1 ? 'retryFailure' : 'retryFailures', 'data-do="retryAll"', 'ghost') : ''}</div></div>
    <progress max="100" value="${pct}" aria-label="${t('queue')}"></progress>
    <div class="subline"><span>${bytes(pos)} / ${bytes(size)} (${pct}%)</span>${speed && pos < size ? `<span>${t('transferRate', { speed: bytes(speed) })}</span><span>${t('remaining', { time: seconds((size - pos) / speed) })}</span>` : ''}</div>
    ${jobs.some((f) => label(f) === 'waitingSpace') ? `<p class="hint" role="status">${t('spaceRetry')}</p>` : ''}
    ${jobs.some((f) => label(f) === 'needsFile') ? `<p class="hint">${t('resumeHint')}</p>` : ''}
    <nav class="tabs compact" aria-label="${t('statusFilter')}">${Object.entries(counts)
      .filter(([k, n]) => n || k === this.filter)
      .map(
        ([k, n]) =>
          `<button type="button" aria-pressed="${k === this.filter}" class="${k === this.filter ? 'current' : ''}" data-do="filter" data-job="${k}">${t(k === 'all' ? 'allFiles' : k)} <span>${n}</span></button>`,
      )
      .join('')}</nav>
    <div>${
      filtered
        .slice(0, this.limit)
        .map((f) => this.row(f))
        .join('') || `<p class="muted">${t('noResults')}</p>`
    }</div>
    ${filtered.length > this.limit ? button('', 'more', 'data-do="more"', 'ghost') : ''}
    ${this.public && counts.done ? button('request', 'saveReceipt', 'data-do="receipts"', 'secondary') : ''}</section>`
    for (const d of $$('details', this.root)) d.open = openReceipts.has(d.dataset.id)
    if (prev && prev[0])
      $$('[data-do]', this.root)
        .find((b) => b.dataset.do === prev[0] && b.dataset.job === prev[1])
        ?.focus({ preventScroll: true })
    this.root.onclick = (e) => {
      const b = e.target.closest('[data-do]')
      if (!b) return
      this.action(b.dataset.do, b.dataset.job).catch(report)
    }
  }
  async action(op, id) {
    const f = this.jobs.get(id)
    if (op === 'pauseAll') {
      for (const j of this.jobs.values())
        if (j.state === 'uploading' && j.source) {
          j.ctrl?.abort()
          j.local = 'paused'
        }
    }
    if (op === 'resumeAll') {
      for (const j of this.jobs.values()) if (label(j) === 'paused') j.local = 'waiting'
      this.pump()
    }
    if (op === 'retryAll') {
      for (const j of this.jobs.values())
        if (
          label(j) === 'error' &&
          j.issue !== 'wrong_file' &&
          (j.source || (j.state === 'error' && !['checksum', 'spool_lost'].includes(j.reason)))
        )
          await this.retry(j)
    }
    if (op === 'filter') {
      this.filter = id
      this.limit = 50
      this.paint()
      return
    }
    if (op === 'pause') this.pause(f)
    if (op === 'resume') await this.retry(f)
    if (op === 'choose') this.reselect(f)
    if (op === 'cancel') await this.cancel(f)
    if (op === 'more') this.limit += 50
    if (op === 'receipts') this.receipts()
    this.render()
  }
  row(f) {
    const state = label(f),
      error = f.issue || f.reason
    const act = (name, label, op) => ib(name, t(label) + ' ' + f.name, `data-do="${op}" data-job="${f.id}"`)
    let actions = ''
    if (f.state === 'uploading' || f.state === 'error') {
      if (
        state === 'needsFile' ||
        error === 'wrong_file' ||
        (!f.source && ['checksum', 'spool_lost'].includes(error))
      )
        actions = button('folder', 'chooseAgain', `data-do="choose" data-job="${f.id}"`, 'ghost')
      else if (state === 'paused' || state === 'error') actions = act('play', 'retryLabel', 'resume')
      else actions = act('pause', 'pause', 'pause')
      actions += act('close', 'cancelUpload', 'cancel')
    }
    return `<article class="job ${group(f)}"><div class="job-icon">${icon({ working: 'file', done: 'check', attention: 'clock', failed: 'alert' }[group(f)])}</div>
   <div class="job-meta"><strong>${esc(f.name)}</strong>
   <small class="file-state"><span>${t(state)}${state === 'preflight' ? ' ' + f.checked + '%' : state === 'uploading' ? ' ' + percent(f) + '%' : ''}</span><span>${bytes(f.size)}</span>${f.attempts ? `<span>${plural('retryCount', f.attempts)}</span>` : ''}</small>
   ${f.state === 'uploading' ? `<progress value="${state === 'preflight' ? f.checked : percent(f)}" max="100" aria-label="${esc(f.name)}"></progress>` : ''}
   ${error ? `<small class="reason">${esc(t(this.public && f.state === 'pending' ? 'whyPending' : error))}</small>` : ''}
   ${f.receipt ? `<details data-id="${f.id}"><summary>${t('receipt')}</summary><code>${esc(f.receipt)}</code><small>SHA-256</small><code>${esc(f.digest)}</code></details>` : ''}</div>
   <div class="actions">${actions}</div></article>`
  }
}
