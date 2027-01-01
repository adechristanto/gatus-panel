<template>
  <Modal :title="title" wide @close="$emit('close')">
    <div v-if="!type" class="pb-5">
      <Input v-model="search" type="search" placeholder="Search alert services" aria-label="Search alert services" />
      <ul class="mt-4 grid sm:grid-cols-2 gap-2">
        <li v-for="option in options" :key="option.type">
          <button type="button" class="w-full rounded-md border px-4 py-2.5 text-left text-sm font-medium hover:bg-accent hover:text-accent-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" @click="choose(option)">{{ option.name }}</button>
        </li>
      </ul>
      <p v-if="!options.length" class="py-6 text-center text-sm text-muted-foreground">No service matches “{{ search }}”. “Webhook (any service)” may work for it.</p>
    </div>

    <form v-else class="flex flex-col gap-5" @submit.prevent="save">
      <p v-if="type.help" class="text-sm text-muted-foreground">{{ type.help }}</p>
      <Field v-for="field in type.fields" :key="field.key" :label="field.required ? field.label : `${field.label} (optional)`" :hint="isSaved(field) ? 'Saved. Leave empty to keep it.' : field.hint">
        <textarea
          v-if="field.kind === 'long' || field.kind === 'headers'"
          v-model="form[field.key]"
          rows="3"
          :class="textareaClass"
          :placeholder="isSaved(field) ? '••••••••' : field.placeholder"
          autocapitalize="off"
          spellcheck="false"
        ></textarea>
        <Input
          v-else
          v-model="form[field.key]"
          :type="field.secret ? 'password' : 'text'"
          :inputmode="field.kind === 'number' ? 'numeric' : null"
          :required="field.required && !isSaved(field)"
          :placeholder="isSaved(field) ? '••••••••' : field.placeholder"
          :autocomplete="field.secret ? 'new-password' : 'off'"
          autocapitalize="off"
          autocorrect="off"
          spellcheck="false"
        />
      </Field>

      <div class="sticky bottom-0 mt-auto -mx-4 sm:-mx-6 space-y-3 border-t bg-card px-4 sm:px-6 py-3">
        <p v-if="message" role="status" class="text-sm text-emerald-700 dark:text-emerald-400">{{ message }}</p>
        <p v-if="error" role="alert" class="max-h-40 overflow-y-auto text-sm text-red-700 dark:text-red-400 break-words">{{ error }}</p>
        <div class="flex gap-2">
          <Button type="button" variant="outline" class="flex-1 sm:flex-none sm:mr-auto" :disabled="!!busy" @click="test">{{ busy === 'test' ? 'Sending…' : 'Send test' }}</Button>
          <Button type="button" variant="ghost" class="hidden sm:inline-flex" @click="$emit('close')">Cancel</Button>
          <Button type="submit" class="flex-1 sm:flex-none" :disabled="!!busy">{{ busy === 'save' ? 'Saving…' : 'Save' }}</Button>
        </div>
      </div>
    </form>
  </Modal>
</template>

<script setup>
import { computed, ref } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import Field from './FormField.vue'
import Modal from './ModalDialog.vue'
import { api, waitForReload } from './api'
import { textareaClass } from './shared'

const props = defineProps({
  types: { type: Array, required: true }, // the services to choose from
  selected: { type: Object, default: null }, // the service to edit
  channel: { type: Object, default: null } // its saved settings
})
const emit = defineEmits(['close', 'saved'])

const type = ref(props.selected)
const form = ref({ ...props.channel?.values })
const search = ref('')
const busy = ref('')
const error = ref('')
const message = ref('')

const title = computed(() => type.value ? `${props.selected ? 'Edit' : 'Add'} ${type.value.name}` : 'Add alert service')
const options = computed(() => props.types.filter(({ name }) => name.toLowerCase().includes(search.value.trim().toLowerCase())))
const isSaved = (field) => !!props.channel?.hasSecret[field.key]

const choose = (option) => {
  type.value = option
  // What is sent by a webhook has to come from somewhere, so its example is a starting point and not only a hint
  form.value = option.type === 'custom' ? Object.fromEntries(option.fields.filter(({ key }) => key === 'method' || key === 'body').map(({ key, placeholder }) => [key, placeholder])) : {}
}

const run = async (name, method, path, done) => {
  error.value = message.value = ''
  busy.value = name
  try {
    await api(method, path, form.value)
    await done()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = ''
  }
}
const test = () => run('test', 'POST', `/channels/${type.value.type}/test`, () => { message.value = 'Sent an outage and its recovery. Check that both arrived.' })
const save = () => run('save', 'PUT', `/channels/${type.value.type}`, async () => {
  await waitForReload()
  emit('saved', `${type.value.name} saved`)
})
</script>
