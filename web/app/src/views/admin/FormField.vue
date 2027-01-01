<template>
  <label class="block">
    <span class="block text-sm font-medium text-foreground mb-1.5">{{ label }}</span>
    <slot />
    <span v-if="hint" class="block text-xs text-muted-foreground mt-1.5">{{ hint }}</span>
  </label>
</template>

<script setup>
defineProps({
  label: { type: String, required: true },
  hint: { type: String, default: '' }
})
</script>
