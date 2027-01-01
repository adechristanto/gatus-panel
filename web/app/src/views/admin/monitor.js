// Converts between the monitors of Gatus, which are made of a URL and conditions, and the fields of the form

const REDIRECT_OK = '[STATUS] < 400'
const CONNECTED = '[CONNECTED] == true'
const DNS_OK = '[DNS_RCODE] == NOERROR'

export const TYPES = [
  { value: 'website', label: 'Website' },
  { value: 'ping', label: 'Ping' },
  { value: 'port', label: 'Port' },
  { value: 'dns', label: 'DNS' }
]

export const typeOf = (monitor) => {
  if (monitor.dns) return 'dns'
  if (/^https?:\/\//.test(monitor.url)) return 'website'
  if (monitor.url.startsWith('icmp://')) return 'ping'
  if (monitor.url.startsWith('tcp://')) return 'port'
  return 'other'
}

export const emptyForm = (channels = []) => ({
  type: 'website',
  name: '',
  group: '',
  enabled: null,
  address: '',
  interval: '1m',
  status: '',
  keyword: '',
  maxResponseTime: '',
  certificateDays: '14',
  queryName: '',
  queryType: 'A',
  method: 'GET',
  headers: '',
  body: '',
  insecure: false,
  timeout: '',
  extraConditions: '',
  channels: [...channels],
  failureThreshold: 3,
  successThreshold: 2,
  reminderInterval: ''
})

export const toForm = (monitor) => {
  const form = { ...emptyForm(), certificateDays: '', type: typeOf(monitor) }
  Object.assign(form, {
    name: monitor.name,
    group: monitor.group || '',
    enabled: monitor.enabled,
    interval: monitor.interval,
    method: monitor.method || 'GET',
    body: monitor.body || '',
    headers: Object.entries(monitor.headers || {}).map(([name, value]) => `${name}: ${value}`).join('\n'),
    insecure: !!monitor.client?.insecure,
    timeout: monitor.client?.timeout || '',
    queryName: monitor.dns?.queryName || '',
    queryType: monitor.dns?.queryType || 'A',
    address: ['ping', 'port'].includes(form.type) ? monitor.url.replace(/^(icmp|tcp):\/\//, '') : monitor.url
  })
  const extra = []
  for (const condition of monitor.conditions || []) {
    let match
    if (form.type === 'website' && condition === REDIRECT_OK) form.status = ''
    else if (form.type === 'website' && !form.status && (match = condition.match(/^\[STATUS\] == (\d{3})$/))) form.status = match[1]
    else if (form.type === 'website' && !form.keyword && (match = condition.match(/^\[BODY\] == pat\(\*([^*]+)\*\)$/))) form.keyword = match[1]
    else if (!form.maxResponseTime && (match = condition.match(/^\[RESPONSE_TIME\] < (\d+)$/))) form.maxResponseTime = match[1]
    else if (form.type === 'website' && !form.certificateDays && (match = condition.match(/^\[CERTIFICATE_EXPIRATION\] > (\d+)h$/)) && match[1] % 24 === 0) form.certificateDays = String(match[1] / 24)
    else if (['website', 'ping', 'port'].includes(form.type) && condition === CONNECTED) continue
    else if (form.type === 'dns' && condition === DNS_OK) continue
    else extra.push(condition)
  }
  form.extraConditions = extra.join('\n')
  const alerts = monitor.alerts || []
  form.channels = alerts.map(alert => alert.type)
  if (alerts.length) {
    form.failureThreshold = alerts[0].failureThreshold
    form.successThreshold = alerts[0].successThreshold
    form.reminderInterval = alerts[0].reminderInterval || ''
  }
  return form
}

const parseHeaders = (text) => {
  const headers = {}
  for (const line of text.split('\n').filter(line => line.trim())) {
    const index = line.indexOf(':')
    if (index < 1) throw new Error(`"${line.trim()}" is not a header. Write one per line, like Name: value`)
    headers[line.slice(0, index).trim()] = line.slice(index + 1).trim()
  }
  return headers
}

export const fromForm = (form) => {
  let url = form.address.trim()
  if (!url) throw new Error('Enter what should be monitored')
  const conditions = []
  if (form.type === 'website') {
    if (!/^https?:\/\//.test(url)) url = `https://${url}`
    // A site that doesn't answer has the status 0, which is below 400 as well
    conditions.push(CONNECTED, form.status ? `[STATUS] == ${form.status}` : REDIRECT_OK)
    if (form.keyword.includes('*')) throw new Error('The text to look for cannot contain *')
    if (form.keyword) conditions.push(`[BODY] == pat(*${form.keyword}*)`)
    if (form.certificateDays && url.startsWith('https://')) conditions.push(`[CERTIFICATE_EXPIRATION] > ${form.certificateDays * 24}h`)
  } else if (form.type === 'ping') {
    url = `icmp://${url.replace(/^icmp:\/\//, '')}`
    conditions.push(CONNECTED)
  } else if (form.type === 'port') {
    url = `tcp://${url.replace(/^tcp:\/\//, '')}`
    if (!/:\d+$/.test(url)) throw new Error('Add the port, for example mail.example.org:25')
    conditions.push(CONNECTED)
  } else if (form.type === 'dns') {
    if (!form.queryName.trim()) throw new Error('Enter the domain to look up')
    conditions.push(DNS_OK)
  }
  if (form.maxResponseTime) conditions.push(`[RESPONSE_TIME] < ${form.maxResponseTime}`)
  conditions.push(...form.extraConditions.split('\n').map(line => line.trim()).filter(Boolean))
  const isWebsite = form.type === 'website'
  return {
    name: form.name.trim(),
    group: form.group.trim(),
    enabled: form.enabled,
    url,
    method: isWebsite && form.method !== 'GET' ? form.method : '',
    body: isWebsite ? form.body : '',
    headers: isWebsite ? parseHeaders(form.headers) : {},
    dns: form.type === 'dns' ? { queryName: form.queryName.trim(), queryType: form.queryType } : null,
    interval: form.interval,
    conditions,
    client: { timeout: form.timeout, insecure: form.insecure },
    alerts: form.channels.map(type => ({
      type,
      failureThreshold: Number(form.failureThreshold),
      successThreshold: Number(form.successThreshold),
      sendOnResolved: true,
      reminderInterval: form.reminderInterval
    }))
  }
}

export const formatSince = (timestamp) => {
  let seconds = Math.max(0, Math.round((Date.now() - new Date(timestamp)) / 1000))
  const parts = []
  for (const [size, suffix] of [[86400, 'd'], [3600, 'h'], [60, 'min'], [1, 's']]) {
    const value = Math.floor(seconds / size)
    if (value && parts.length < 2) parts.push(`${value} ${suffix}`)
    else if (parts.length) break
    seconds %= size
  }
  return parts.join(' ') || '0 s'
}

/** Returns paused, waiting, up or down */
export const stateOf = (monitor) => {
  if (monitor.enabled === false) return 'paused'
  if (!monitor.results.length) return 'waiting'
  return monitor.results[monitor.results.length - 1].success ? 'up' : 'down'
}
