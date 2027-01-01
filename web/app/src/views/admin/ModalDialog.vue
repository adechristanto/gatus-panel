<template>
  <dialog
    ref="dialog"
    :aria-label="title"
    class="m-auto w-[calc(100%-1.5rem)] max-h-[92vh] overflow-y-auto rounded-lg border bg-card text-card-foreground p-0 shadow-xl backdrop:bg-black/50 dark:backdrop:bg-black/70"
    :class="wide ? 'max-w-2xl' : 'max-w-md'"
    @cancel.prevent="$emit('close')"
  >
    <div class="p-5 sm:p-6">
      <div class="flex items-start justify-between gap-4 mb-5">
        <h2 class="text-xl font-semibold tracking-tight">{{ title }}</h2>
        <Button type="button" variant="ghost" size="icon" class="-mt-2 -mr-2" aria-label="Close" @click="$emit('close')"><X class="h-4 w-4" /></Button>
      </div>
      <slot />
    </div>
  </dialog>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { X } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'

defineProps({
  title: { type: String, required: true },
  wide: { type: Boolean, default: false }
})
defineEmits(['close'])

const dialog = ref(null)
onMounted(() => dialog.value.showModal())
</script>
