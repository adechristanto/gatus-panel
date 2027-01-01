<template>
  <Modal :title="monitor ? `Edit ${monitor.name}` : 'Add monitor'" wide @close="$emit('close')">
    <form class="flex flex-col gap-5" @submit.prevent="save">
      <div v-if="form.type !== 'other'" class="grid grid-cols-4 gap-1 rounded-md bg-muted p-1" role="group" aria-label="Type">
        <button
          v-for="type in TYPES"
          :key="type.value"
          type="button"
          :aria-pressed="form.type === type.value"
          class="h-9 rounded text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          :class="form.type === type.value ? 'bg-background text-foreground shadow-sm dark:bg-slate-700' : 'text-muted-foreground hover:text-foreground'"
          @click="form.type = type.value"
        >{{ type.label }}</button>
      </div>

      <Field :label="addressLabel" :hint="addressHint">
        <Input v-model="form.address" required :placeholder="addressPlaceholder" :inputmode="form.type === 'website' ? 'url' : null" autocapitalize="off" autocorrect="off" spellcheck="false" />
      </Field>
      <div v-if="form.type === 'dns'" class="grid gap-4 sm:grid-cols-2">
        <Field label="Domain to look up"><Input v-model="form.queryName" required placeholder="example.org" autocapitalize="off" spellcheck="false" /></Field>
        <Field label="Record type">
          <select v-model="form.queryType" :class="selectClass"><option v-for="type in ['A', 'AAAA', 'CNAME', 'MX', 'NS', 'SRV', 'PTR']" :key="type">{{ type }}</option></select>
        </Field>
      </div>
      <div class="grid gap-4 sm:grid-cols-2">
        <Field label="Name"><Input v-model="form.name" required placeholder="Website" /></Field>
        <Field label="Group (optional)"><Input v-model="form.group" placeholder="Public" list="panel-groups" /></Field>
        <datalist id="panel-groups"><option v-for="group in groups" :key="group" :value="group" /></datalist>
      </div>
      <p v-if="renamed" class="rounded-md border border-amber-300 bg-amber-50 px-3 py-2 text-sm text-amber-900 dark:border-amber-800 dark:bg-amber-950 dark:text-amber-200">
        Gatus identifies a monitor by its name and group. Changing them deletes its history so far.
      </p>

      <Field label="Check every">
        <select v-model="form.interval" :class="selectClass"><option v-for="[value, label] in intervals" :key="value" :value="value">{{ label }}</option></select>
      </Field>

      <details class="rounded-md border px-4" :open="showChecks">
        <summary :class="summaryClass">What counts as down</summary>
        <div class="grid gap-4 sm:grid-cols-2 pb-4">
          <p class="sm:col-span-2 text-sm text-muted-foreground">No answer or an error always counts. You can add more:</p>
          <Field label="Slower than (ms)"><Input v-model="form.maxResponseTime" type="number" inputmode="numeric" min="1" placeholder="2000" /></Field>
          <template v-if="form.type === 'website'">
            <Field label="This text is missing"><Input v-model="form.keyword" placeholder="Welcome" /></Field>
            <Field label="Certificate expires within (days)" hint="Leave empty to ignore it."><Input v-model="form.certificateDays" type="number" inputmode="numeric" min="1" /></Field>
          </template>
        </div>
      </details>

      <fieldset class="rounded-md border p-4">
        <legend class="px-1 text-sm font-medium">Alerts</legend>
        <p v-if="!channels.length" class="text-sm text-muted-foreground">No alert service is set up yet. Add one on the Alerts tab.</p>
        <template v-else>
          <div class="flex flex-wrap gap-x-6 gap-y-2">
            <label v-for="channel in channels" :key="channel.type" class="flex items-center gap-2 text-sm min-h-[2.75rem]">
              <input v-model="form.channels" type="checkbox" :value="channel.type" class="h-5 w-5 accent-emerald-600" /> {{ channel.name }}
            </label>
          </div>
          <div v-if="form.channels.length" class="grid gap-4 sm:grid-cols-3 mt-4">
            <Field label="Down after"><select v-model.number="form.failureThreshold" :class="selectClass"><option v-for="n in thresholds(form.failureThreshold)" :key="n" :value="n">{{ n }} failed {{ n === 1 ? 'check' : 'checks' }}</option></select></Field>
            <Field label="Up again after"><select v-model.number="form.successThreshold" :class="selectClass"><option v-for="n in thresholds(form.successThreshold)" :key="n" :value="n">{{ n }} good {{ n === 1 ? 'check' : 'checks' }}</option></select></Field>
            <Field label="Remind me"><select v-model="form.reminderInterval" :class="selectClass"><option v-for="[value, label] in reminders" :key="value" :value="value">{{ label }}</option></select></Field>
          </div>
        </template>
      </fieldset>

      <details class="rounded-md border px-4">
        <summary :class="summaryClass">Advanced</summary>
        <div class="space-y-4 pb-4">
          <template v-if="form.type === 'website'">
            <div class="grid gap-4 sm:grid-cols-2">
              <Field label="Method"><select v-model="form.method" :class="selectClass"><option v-for="method in ['GET', 'HEAD', 'POST', 'PUT', 'PATCH', 'DELETE']" :key="method">{{ method }}</option></select></Field>
              <Field label="Expected status code" hint="Empty: anything below 400 is fine."><Input v-model="form.status" type="number" inputmode="numeric" min="100" max="599" placeholder="Any below 400" /></Field>
            </div>
            <Field label="Headers" hint="One per line, like Name: value"><textarea v-model="form.headers" rows="2" :class="textareaClass" spellcheck="false"></textarea></Field>
            <Field v-if="!['GET', 'HEAD'].includes(form.method)" label="Body"><textarea v-model="form.body" rows="3" :class="textareaClass" spellcheck="false"></textarea></Field>
            <label class="flex items-center gap-2 text-sm min-h-[2.75rem]"><input v-model="form.insecure" type="checkbox" class="h-5 w-5 accent-emerald-600" /> Accept invalid certificates</label>
          </template>
          <Field label="Timeout" hint="Empty: 10s. Write it like 5s."><Input v-model="form.timeout" placeholder="10s" /></Field>
          <Field label="Extra conditions" hint="One Gatus condition per line, for example [BODY].status == UP"><textarea v-model="form.extraConditions" rows="2" :class="textareaClass" spellcheck="false"></textarea></Field>
        </div>
      </details>

      <div class="sticky bottom-0 mt-auto -mx-4 sm:-mx-6 space-y-3 border-t bg-card px-4 sm:px-6 py-3">
        <div v-if="testResult" role="status" class="max-h-40 overflow-y-auto rounded-md border px-3 py-2 text-sm" :class="testResult.success ? 'border-emerald-300 bg-emerald-50 text-emerald-900 dark:border-emerald-800 dark:bg-emerald-950 dark:text-emerald-200' : 'border-red-300 bg-red-50 text-red-900 dark:border-red-800 dark:bg-red-950 dark:text-red-200'">
          <p class="font-medium">{{ testResult.success ? 'The check passes' : 'The check fails' }}, {{ testResult.duration }} ms<template v-if="testResult.status">, status {{ testResult.status }}</template></p>
          <ul class="mt-1 space-y-0.5 break-words">
            <li v-for="error in testResult.errors || []" :key="error">{{ error }}</li>
            <li v-for="condition in failedConditions" :key="condition.condition">Not met: {{ condition.condition }}</li>
          </ul>
        </div>
        <p v-if="error" role="alert" class="text-sm text-red-700 dark:text-red-400 break-words">{{ error }}</p>
        <div class="flex gap-2">
          <Button type="button" variant="outline" class="flex-1 sm:flex-none sm:mr-auto" :disabled="!!busy" @click="test">{{ busy === 'test' ? 'Testing…' : 'Test now' }}</Button>
          <Button type="button" variant="ghost" class="hidden sm:inline-flex" @click="$emit('close')">Cancel</Button>
          <Button type="submit" class="flex-1 sm:flex-none" :disabled="!!busy">{{ busy === 'save' ? 'Saving…' : 'Save' }}</Button>
        </div>
      </div>
    </form>
  </Modal>
</template>

<script setup>
import { computed, reactive, ref } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import Field from './FormField.vue'
import Modal from './ModalDialog.vue'
import { api, waitForReload } from './api'
import { selectClass, summaryClass, textareaClass } from './shared'
import { TYPES, emptyForm, fromForm, toForm } from './monitor'

const props = defineProps({
  monitor: { type: Object, default: null },
  channels: { type: Array, required: true },
  groups: { type: Array, required: true }
})
const emit = defineEmits(['close', 'saved'])

const form = reactive(props.monitor ? toForm(props.monitor) : emptyForm(props.channels.map(({ type }) => type)))
// Kept short on a phone, unless there is something in it that differs from a new monitor
const showChecks = window.matchMedia('(min-width: 640px)').matches || !!(form.keyword || form.maxResponseTime)
const busy = ref('')
const error = ref('')
const testResult = ref(null)

const withCurrent = (options, current) => options.some(([value]) => value === current) ? options : [[current, current], ...options]
const intervals = withCurrent([['30s', '30 seconds'], ['1m', '1 minute'], ['2m', '2 minutes'], ['5m', '5 minutes'], ['15m', '15 minutes'], ['1h', '1 hour']], form.interval)
const reminders = withCurrent([['', 'Never'], ['30m', 'Every 30 minutes'], ['1h', 'Every hour'], ['6h', 'Every 6 hours'], ['24h', 'Every day']], form.reminderInterval)
const thresholds = (current) => [...new Set([1, 2, 3, 5, 10, current])].sort((a, b) => a - b)

const addressLabel = computed(() => ({ website: 'Address', ping: 'Host', port: 'Host and port', dns: 'DNS server' }[form.type] || 'URL'))
const addressPlaceholder = computed(() => ({ website: 'https://example.org', ping: 'server.example.org', port: 'mail.example.org:25', dns: '1.1.1.1' }[form.type] || ''))
const addressHint = computed(() => form.type === 'dns' ? 'The server that is asked, for example 1.1.1.1' : '')
const renamed = computed(() => props.monitor && (form.name.trim() !== props.monitor.name || form.group.trim() !== (props.monitor.group || '')))
const failedConditions = computed(() => (testResult.value?.conditions || []).filter(condition => !condition.success))

const run = async (name, action) => {
  error.value = ''
  testResult.value = null
  busy.value = name
  try {
    await action(fromForm(form))
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = ''
  }
}
const test = () => run('test', async (monitor) => {
  testResult.value = await api('POST', '/monitors/test', { ...monitor, name: monitor.name || 'test' })
})
const save = () => run('save', async (monitor) => {
  await api(props.monitor ? 'PUT' : 'POST', props.monitor ? `/monitors/${encodeURIComponent(props.monitor.key)}` : '/monitors', monitor)
  await waitForReload()
  emit('saved', `${monitor.name} saved`)
})
</script>
