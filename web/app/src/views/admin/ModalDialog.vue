<template>
  <dialog
    ref="dialog"
    tabindex="-1"
    :aria-label="title"
    class="m-auto w-[calc(100%-1.5rem)] max-h-[92vh] overflow-y-auto outline-none rounded-lg border bg-card text-card-foreground p-0 shadow-xl backdrop:bg-black/50 dark:backdrop:bg-black/70"
    :class="wide ? 'panel-form max-w-2xl' : 'max-w-md'"
    @cancel.prevent="$emit('close')"
  >
    <div class="sticky top-0 z-10 flex items-center justify-between gap-4 bg-card px-4 sm:px-6 py-2 sm:pt-4" :class="wide && 'border-b'">
      <h2 class="min-w-0 text-lg sm:text-xl font-semibold tracking-tight">{{ title }}</h2>
      <Button type="button" variant="ghost" size="icon" class="-mr-2 shrink-0" aria-label="Close" @click="$emit('close')"><X class="h-5 w-5" aria-hidden="true" /></Button>
    </div>
    <div class="px-4 sm:px-6" :class="wide ? 'pt-4' : 'pt-1 pb-5'">
      <slot />
    </div>
  </dialog>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { X } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'

const props = defineProps({
  title: { type: String, required: true },
  wide: { type: Boolean, default: false }
})
defineEmits(['close'])

const dialog = ref(null)
onMounted(() => {
  dialog.value.showModal()
  // Otherwise the focus, and the frame around it, would be on the close button
  if (props.wide) dialog.value.focus()
})
</script>
