<template>
  <div class="panel container mx-auto px-4 py-4 sm:py-8 max-w-5xl min-h-[70vh] text-foreground">
    <div v-if="!session" class="py-20 flex justify-center"><p v-if="error" role="alert">{{ error }}</p><Loading v-else size="lg" /></div>

    <Card v-else-if="!session.enabled" class="mx-auto max-w-lg p-6">
      <h1 class="text-xl font-semibold mb-2">The control panel is off</h1>
      <p class="text-sm text-muted-foreground">{{ session.reason }}. Set it on the server and restart Gatus.</p>
    </Card>

    <Card v-else-if="!session.authenticated" class="mx-auto max-w-sm p-6 mt-8">
      <h1 class="text-xl font-semibold mb-5">Log in to the control panel</h1>
      <form class="space-y-4" @submit.prevent="login">
        <Field label="Password"><Input v-model="password" type="password" autocomplete="current-password" required /></Field>
        <p v-if="error" role="alert" class="text-sm text-red-700 dark:text-red-400">{{ error }}</p>
        <Button type="submit" class="w-full" :disabled="busy">Log in</Button>
      </form>
    </Card>

    <template v-else>
      <div class="flex items-center justify-between gap-4 mb-3 sm:mb-6">
        <div>
          <h1 class="text-2xl sm:text-3xl font-bold tracking-tight">Control panel</h1>
          <p class="text-sm sm:text-base text-muted-foreground sm:mt-1">{{ summary }}</p>
        </div>
        <div class="flex shrink-0 items-center sm:gap-2">
          <a href="/" class="px-3 py-2 text-sm font-medium rounded-md hover:bg-accent hover:text-accent-foreground" aria-label="Status page"><Activity class="h-5 w-5 sm:hidden" aria-hidden="true" /><span class="hidden sm:inline">Status page</span></a>
          <Button variant="ghost" class="px-3 sm:px-4" aria-label="Log out" @click="logout"><LogOut class="h-5 w-5 sm:hidden" aria-hidden="true" /><span class="hidden sm:inline">Log out</span></Button>
        </div>
      </div>

      <div class="flex sm:gap-6 border-b mb-4 sm:mb-6" role="tablist">
        <button
          v-for="[value, label] in [['monitors', 'Monitors'], ['alerts', 'Alerts']]"
          :key="value"
          type="button"
          role="tab"
          :aria-selected="tab === value"
          class="-mb-px flex-1 sm:flex-none border-b-2 py-2 text-sm font-medium focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          :class="tab === value ? 'border-emerald-600 text-foreground dark:border-emerald-400' : 'border-transparent text-muted-foreground hover:text-foreground'"
          @click="openTab(value)"
        >{{ label }}</button>
      </div>

      <p v-if="notice" role="status" class="mb-4 text-sm text-emerald-700 dark:text-emerald-400">{{ notice }}</p>
      <p v-if="error" role="alert" class="mb-4 text-sm text-red-700 dark:text-red-400 break-words">{{ error }}</p>

      <div v-if="tab === 'monitors'">
        <div class="flex gap-2 sm:gap-3 mb-5 sm:mb-6">
          <Input v-model="search" type="search" placeholder="Search monitors" aria-label="Search monitors" />
          <Button class="shrink-0" @click="editing = {}"><Plus class="h-4 w-4 mr-1.5" aria-hidden="true" /> Add<span class="hidden sm:inline">&nbsp;monitor</span></Button>
        </div>
        <div v-if="!monitors.length" class="rounded-lg border border-dashed py-16 text-center">
          <p class="font-medium">Nothing is monitored yet</p>
          <p class="text-sm text-muted-foreground mt-1">Add a website, a server to ping, a port or a DNS record.</p>
        </div>
        <p v-else-if="!sections.length" class="py-10 text-center text-muted-foreground">No monitor matches “{{ search }}”.</p>

        <section v-for="[group, items] in sections" :key="group" class="mb-8">
          <h2 class="text-sm font-semibold text-muted-foreground mb-2">{{ group || 'No group' }}</h2>
          <ul class="rounded-lg border bg-card divide-y">
            <li v-for="monitor in items" :key="monitor.key" class="flex flex-wrap sm:flex-nowrap items-center gap-x-3 sm:gap-x-4 gap-y-1 pl-4 pr-2 sm:pr-4 pt-3 pb-1 sm:py-3">
              <span class="h-2.5 w-2.5 shrink-0 rounded-full" :class="STATES[stateOf(monitor)].dot" aria-hidden="true"></span>
              <div class="min-w-0 basis-[calc(100%-1.5rem)] sm:basis-48 sm:flex-1">
                <a :href="`/endpoints/${monitor.key}`" class="font-medium hover:underline">{{ monitor.name }}</a>
                <p class="text-sm text-muted-foreground truncate">{{ monitor.dns ? `${monitor.dns.queryType} ${monitor.dns.queryName}` : monitor.url }}</p>
              </div>
              <div class="hidden md:flex h-6 w-44 items-stretch justify-end gap-px" aria-hidden="true">
                <span v-for="(result, index) in monitor.results" :key="index" class="w-1 rounded-sm" :class="result.success ? 'bg-emerald-500' : 'bg-red-500'"></span>
              </div>
              <p class="flex-1 pl-[1.375rem] sm:pl-0 sm:w-40 sm:flex-none text-sm" :class="STATES[stateOf(monitor)].text">{{ describe(monitor) }}</p>
              <div v-if="monitor.managed" class="flex items-center sm:gap-1 ml-auto">
                <Button variant="ghost" size="icon" :disabled="busy" :title="monitor.enabled === false ? 'Resume' : 'Pause'" :aria-label="`${monitor.enabled === false ? 'Resume' : 'Pause'} ${monitor.name}`" @click="toggle(monitor)">
                  <Play v-if="monitor.enabled === false" class="h-4 w-4" /><Pause v-else class="h-4 w-4" />
                </Button>
                <Button variant="ghost" size="icon" :disabled="busy" title="Edit" :aria-label="`Edit ${monitor.name}`" @click="editing = monitor"><Pencil class="h-4 w-4" /></Button>
                <Button variant="ghost" size="icon" :disabled="busy" title="Delete" :aria-label="`Delete ${monitor.name}`" @click="askToDelete(monitor)"><Trash2 class="h-4 w-4" /></Button>
              </div>
              <span v-else class="ml-auto w-32 py-2 pr-2 sm:pr-0 text-right text-xs text-muted-foreground">Defined in a file on the server</span>
            </li>
          </ul>
        </section>
      </div>

      <div v-else>
        <div class="flex items-center justify-between gap-4 mb-5 sm:mb-6">
          <p class="text-sm text-muted-foreground">Each monitor can use one or more of these.</p>
          <Button class="shrink-0" @click="editingChannel = {}"><Plus class="h-4 w-4 mr-1.5" aria-hidden="true" /> Add<span class="hidden sm:inline">&nbsp;alert service</span></Button>
        </div>
        <div v-if="!availableChannels.length" class="rounded-lg border border-dashed px-4 py-16 text-center">
          <p class="font-medium">Nobody is told about an outage yet</p>
          <p class="text-sm text-muted-foreground mt-1">Add Telegram, email, Slack, Discord or one of {{ channels.types.length - 4 }} other services.</p>
        </div>
        <ul v-else class="rounded-lg border bg-card divide-y">
          <li v-for="type in availableChannels" :key="type.type" class="flex items-center gap-3 pl-4 pr-2 sm:pr-4 py-2 sm:py-3">
            <div class="min-w-0 flex-1">
              <p class="font-medium">{{ type.name }}</p>
              <p v-if="usersOf(type)" class="text-sm text-muted-foreground">Used by {{ usersOf(type) }} {{ usersOf(type) === 1 ? 'monitor' : 'monitors' }}</p>
              <p v-else class="text-sm text-amber-700 dark:text-amber-400">No monitor uses it yet. Edit a monitor to turn it on.</p>
            </div>
            <div v-if="channels.configured[type.type]" class="flex items-center sm:gap-1">
              <Button variant="ghost" size="icon" :disabled="busy" title="Edit" :aria-label="`Edit ${type.name}`" @click="editingChannel = type"><Pencil class="h-4 w-4" /></Button>
              <Button variant="ghost" size="icon" :disabled="busy" title="Remove" :aria-label="`Remove ${type.name}`" @click="askToRemove(type)"><Trash2 class="h-4 w-4" /></Button>
            </div>
            <span v-else class="w-32 py-2 pr-2 sm:pr-0 text-right text-xs text-muted-foreground">Defined in a file on the server</span>
          </li>
        </ul>
      </div>
    </template>

    <MonitorForm v-if="editing" :monitor="editing.key ? editing : null" :channels="availableChannels" :groups="groups" @close="editing = null" @saved="saved" />
    <ChannelForm v-if="editingChannel" :types="unusedChannels" :selected="editingChannel.type ? editingChannel : null" :channel="channels.configured[editingChannel.type]" @close="editingChannel = null" @saved="saved" />
    <Modal v-if="confirmation" :title="confirmation.title" @close="confirmation = null">
      <p class="text-sm text-muted-foreground mb-6">{{ confirmation.text }}</p>
      <div class="flex justify-end gap-2">
        <Button variant="ghost" autofocus @click="confirmation = null">Cancel</Button>
        <Button variant="destructive" class="bg-red-700 hover:bg-red-800 dark:bg-red-700 dark:hover:bg-red-600 text-white" @click="confirm">{{ confirmation.action }}</Button>
      </div>
    </Modal>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Activity, LogOut, Pause, Pencil, Play, Plus, Trash2 } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import Loading from '@/components/Loading.vue'
import ChannelForm from './ChannelForm.vue'
import Field from './FormField.vue'
import Modal from './ModalDialog.vue'
import MonitorForm from './MonitorForm.vue'
import { api, waitForReload } from './api'
import { formatSince, stateOf } from './monitor'

const STATES = {
  down: { dot: 'bg-red-500', text: 'text-red-700 dark:text-red-400 font-medium' },
  up: { dot: 'bg-emerald-500', text: 'text-foreground' },
  waiting: { dot: 'bg-slate-300 dark:bg-slate-600', text: 'text-muted-foreground' },
  paused: { dot: 'bg-slate-300 dark:bg-slate-600', text: 'text-muted-foreground' }
}
const REFRESH_INTERVAL = 15000

const session = ref(null)
const password = ref('')
const tab = ref('monitors')
const search = ref('')
const monitors = ref([])
const channels = ref({ types: [], configured: {}, external: [] })
const editing = ref(null)
const editingChannel = ref(null)
const confirmation = ref(null)
const busy = ref(false)
const error = ref('')
const notice = ref('')
let timer = null

const isAvailable = ({ type }) => !!channels.value.configured[type] || channels.value.external.includes(type)
const availableChannels = computed(() => channels.value.types.filter(isAvailable))
const unusedChannels = computed(() => channels.value.types.filter(type => !isAvailable(type)))
const groups = computed(() => [...new Set(monitors.value.map(monitor => monitor.group).filter(Boolean))].sort())
const summary = computed(() => {
  const count = { down: 0, up: 0, waiting: 0, paused: 0 }
  monitors.value.forEach(monitor => count[stateOf(monitor)]++)
  const parts = Object.entries(count).filter(([, number]) => number).map(([state, number]) => `${number} ${state}`)
  return parts.join(', ') || 'No monitors yet'
})
const sections = computed(() => {
  const query = search.value.trim().toLowerCase()
  const byGroup = {}
  for (const monitor of monitors.value) {
    if (`${monitor.group} ${monitor.name} ${monitor.url}`.toLowerCase().includes(query)) (byGroup[monitor.group || ''] ||= []).push(monitor)
  }
  // Whatever is down comes first, both within a group and among the groups
  const isDown = (monitor) => stateOf(monitor) === 'down'
  for (const items of Object.values(byGroup)) items.sort((a, b) => isDown(b) - isDown(a) || a.name.localeCompare(b.name))
  return Object.entries(byGroup).sort(([a, [x]], [b, [y]]) => isDown(y) - isDown(x) || !a - !b || a.localeCompare(b))
})

const openTab = (value) => {
  tab.value = value
  error.value = notice.value = ''
}
const describe = (monitor) => {
  const state = stateOf(monitor)
  if (state === 'paused') return 'Paused'
  if (state === 'waiting') return 'Waiting for first check'
  if (state === 'down') return monitor.downSince ? `Down for ${formatSince(monitor.downSince)}` : 'Down'
  return `Up, ${monitor.results[monitor.results.length - 1].duration} ms`
}

const handleError = (e) => {
  if (e.status === 401 && session.value) session.value.authenticated = false
  error.value = e.message
}

const loadMonitors = async () => {
  monitors.value = await api('GET', '/monitors')
}
const load = async () => {
  await loadMonitors()
  channels.value = await api('GET', '/channels')
}
const start = async () => {
  try {
    session.value = await api('GET', '/session')
    if (session.value.authenticated) await load()
  } catch (e) {
    handleError(e)
  }
}
const login = async () => {
  error.value = ''
  busy.value = true
  try {
    await api('POST', '/login', { password: password.value })
    password.value = ''
    await start()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}
const logout = async () => {
  await api('POST', '/logout').catch(handleError)
  session.value.authenticated = false
  monitors.value = []
}

const saved = async (message) => {
  editing.value = editingChannel.value = null
  error.value = ''
  notice.value = message
  await load().catch(handleError)
}
const change = async (message, request) => {
  error.value = notice.value = ''
  busy.value = true
  try {
    await request()
    await waitForReload()
    await saved(message)
  } catch (e) {
    handleError(e)
  } finally {
    busy.value = false
  }
}
const toggle = (monitor) => {
  const enabled = monitor.enabled === false
  return change(`${monitor.name} ${enabled ? 'resumed' : 'paused'}`, () => api('PUT', `/monitors/${encodeURIComponent(monitor.key)}/enabled`, { enabled }))
}
const askToDelete = (monitor) => {
  confirmation.value = {
    title: `Delete ${monitor.name}?`,
    text: 'Its history is deleted too, and this cannot be undone. If you only want it to be quiet, pause it instead.',
    action: 'Delete',
    run: () => change(`${monitor.name} deleted`, () => api('DELETE', `/monitors/${encodeURIComponent(monitor.key)}`))
  }
}
const usersOf = ({ type }) => monitors.value.filter(monitor => (monitor.alerts || []).some(alert => alert.type === type)).length
const askToRemove = (type) => {
  const count = usersOf(type)
  confirmation.value = {
    title: `Remove ${type.name}?`,
    text: `${count} ${count === 1 ? 'monitor sends' : 'monitors send'} alerts there and will stop doing so.`,
    action: 'Remove',
    run: () => change(`${type.name} removed`, () => api('DELETE', `/channels/${type.type}`))
  }
}
const confirm = () => {
  const { run } = confirmation.value
  confirmation.value = null
  return run()
}

// Browsers on iOS zoom in on a field that gets the focus, and stay zoomed in. This stops it, while zooming with two
// fingers keeps working there. Other systems would lose that, so they are left alone.
const keepZoomOnIOS = () => {
  const isIOS = /iPhone|iPad|iPod/.test(navigator.userAgent) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1)
  if (isIOS) document.querySelector('meta[name="viewport"]')?.setAttribute('content', 'width=device-width, initial-scale=1, maximum-scale=1')
}

onMounted(() => {
  keepZoomOnIOS()
  start()
  timer = setInterval(() => {
    if (session.value?.authenticated && !busy.value && !document.hidden) loadMonitors().catch(handleError)
  }, REFRESH_INTERVAL)
})
onUnmounted(() => clearInterval(timer))
</script>
