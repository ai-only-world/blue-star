<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'
import type { DesktopView } from './bridge'
import DeskPet from './DeskPet.vue'
import FieldBook from './FieldBook.vue'

const petWindow = location.hash === '#pet'
const view = ref<DesktopView>({ paired: false, model: { url: '', name: '', hasKey: false } })
let off: (() => void) | undefined
onMounted(async () => {
  off = window.pet.updates((value) => {
    view.value = value
  })
  view.value = await window.pet.view()
})
onUnmounted(() => off?.())
</script>
<template>
  <DeskPet v-if="petWindow" :view="view" />
  <FieldBook v-else :view="view" />
</template>
