<template>
  <Card class="p-5 sm:p-6">
    <div class="flex items-center justify-between gap-4 mb-1">
      <h2 class="text-lg font-semibold">{{ CHANNEL_NAMES[type] }}</h2>
      <span class="text-sm" :class="channel || external ? 'text-emerald-700 dark:text-emerald-400' : 'text-muted-foreground'">{{ channel || external ? 'On' : 'Not set up' }}</span>
    </div>
    <p v-if="external" class="text-sm text-muted-foreground">Set up in a configuration file on the server, so it can only be changed there.</p>
    <form v-else class="space-y-4" @submit.prevent="save">
      <template v-if="type === 'telegram'">
        <p class="text-sm text-muted-foreground">Create a bot with @BotFather in Telegram, then send it any message so that it may write to you.</p>
        <Field label="Bot token" :hint="secretHint"><Input v-model="form.token" type="password" autocomplete="off" :required="!hasSecret" :placeholder="hasSecret ? '••••••••' : '123456:ABC…'" /></Field>
        <Field label="Chat ID" hint="@userinfobot tells you yours. The ID of a group starts with a minus."><Input v-model="form.id" required placeholder="123456789" /></Field>
      </template>
      <template v-else>
        <p class="text-sm text-muted-foreground">Sent through your own mail account (SMTP).</p>
        <div class="grid gap-4 sm:grid-cols-[minmax(0,1fr)_7rem]">
          <Field label="Mail server"><Input v-model="form.host" required placeholder="smtp.example.org" autocapitalize="off" /></Field>
          <Field label="Port"><Input v-model="form.port" type="number" min="1" max="65535" required /></Field>
        </div>
        <Field label="User name" hint="Empty: the sender address."><Input v-model="form.username" autocomplete="off" autocapitalize="off" /></Field>
        <Field label="Password" :hint="secretHint"><Input v-model="form.password" type="password" autocomplete="new-password" :placeholder="hasSecret ? '••••••••' : ''" /></Field>
        <Field label="From"><Input v-model="form.from" type="email" required placeholder="gatus@example.org" /></Field>
        <Field label="To" hint="Separate several addresses with a comma."><Input v-model="form.to" required placeholder="you@example.org" /></Field>
      </template>
      <p v-if="message" role="status" class="text-sm text-emerald-700 dark:text-emerald-400">{{ message }}</p>
      <p v-if="error" role="alert" class="text-sm text-red-700 dark:text-red-400 break-words">{{ error }}</p>
      <div class="flex flex-wrap gap-2">
        <Button type="button" variant="outline" :disabled="!!busy" @click="test">{{ busy === 'test' ? 'Sending…' : 'Send test message' }}</Button>
        <Button type="submit" :disabled="!!busy">{{ busy === 'save' ? 'Saving…' : 'Save' }}</Button>
        <Button v-if="channel" type="button" variant="ghost" class="text-red-700 dark:text-red-400 ml-auto" :disabled="!!busy" @click="$emit('remove')">Remove</Button>
      </div>
    </form>
  </Card>
</template>

<script setup>
import { computed, reactive, ref } from 'vue'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import Field from './FormField.vue'
import { api, waitForReload } from './api'
import { CHANNEL_NAMES } from './shared'

const props = defineProps({
  type: { type: String, required: true },
  channel: { type: Object, default: null },
  hasSecret: { type: Boolean, default: false },
  external: { type: Boolean, default: false }
})
const emit = defineEmits(['saved', 'remove'])

const empty = props.type === 'telegram' ? { token: '', id: '' } : { host: '', port: 587, username: '', password: '', from: '', to: '' }
const form = reactive({ ...empty, ...props.channel })
const busy = ref('')
const error = ref('')
const message = ref('')
const secretHint = computed(() => props.hasSecret ? 'Saved. Leave empty to keep it.' : '')

const run = async (name, method, path, done) => {
  error.value = message.value = ''
  busy.value = name
  try {
    await api(method, path, props.type === 'email' ? { ...form, port: Number(form.port) } : form)
    await done()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = ''
  }
}
const test = () => run('test', 'POST', `/channels/${props.type}/test`, () => { message.value = 'Sent. Check that it arrived.' })
const save = () => run('save', 'PUT', `/channels/${props.type}`, async () => {
  await waitForReload()
  emit('saved', `${CHANNEL_NAMES[props.type]} saved`)
})
</script>
