<script setup lang="ts">
import { computed } from 'vue'
const props = defineProps<{ item: string }>()
const shape = computed(() => {
  if (props.item.startsWith('craft-')) return 'basket'
  if (props.item === 'berries') return 'berry'
  if (props.item.includes('shell')) return 'shell'
  if (/wood|branch|twig/.test(props.item)) return 'twig'
  if (/fiber|stalk/.test(props.item)) return 'reed'
  if (props.item === 'basket' || props.item === 'meat') return props.item
  return 'stone'
})
</script>
<template><i class="keepsake-mark" :class="shape" aria-hidden="true"></i></template>
<style scoped>
.keepsake-mark {
  display: inline-block;
  flex: none;
  width: 20px;
  height: 14px;
  border: 1px solid #668276;
  border-radius: 68% 38% 50% 40%;
  background: #a9b9ac;
  box-shadow:
    inset -3px -3px #738e82,
    inset 2px 2px #c7d2c2;
  transform: rotate(-11deg);
}
.berry {
  width: 9px;
  height: 9px;
  margin: 3px 7px 4px 2px;
  border-radius: 50%;
  background: #a04d58;
  border-color: #71333d;
  box-shadow:
    6px 2px #803841,
    1px 6px #a65655;
}
.shell {
  background: repeating-conic-gradient(from -65deg at 50% 100%, #ecd7af 0deg 11deg, #c7aa80 12deg 17deg);
  border-color: #a48765;
  border-radius: 65% 65% 40% 40%;
  box-shadow: none;
}
.twig,
.reed {
  height: 5px;
  background: #a28059;
  border-color: #76563e;
  box-shadow: inset 0 1px #ccb389;
}
.reed {
  background: #c8af70;
  box-shadow:
    0 4px #aa9661,
    0 -4px #d6c382;
  border: 0;
}
.basket {
  border-radius: 2px 2px 6px 6px;
  background: repeating-linear-gradient(18deg, #b39058 0px 2px, #d7b676 2px 4px);
  box-shadow: none;
  border-color: #967647;
}
.meat {
  border-color: #865a42;
  background: #b97a58;
  box-shadow: inset -2px -2px #986048;
}
</style>
