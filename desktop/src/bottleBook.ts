import { computed, onMounted, onUnmounted, ref, watch, type Ref } from 'vue'
import type { BottleBook } from '@blue-star/world-sdk'

export function useBottleBook(identity: Ref<string>, onPage: Ref<boolean>) {
  const book = ref<BottleBook>({ nearby: [], mine: [] }),
    problem = ref(''),
    seen = ref<string[]>([])
  // Store only identifiers on the device. Moderated text is fetched afresh.
  const updates = computed(() =>
    book.value.mine.flatMap((b) => [
      ...(b.notes ?? [])
        .filter((n) => n.state === 'approved' && n.author !== identity.value.split('|').at(-1))
        .map((n) => n.id),
      ...(b.stops ?? []).flatMap((s, i) => (s.verb === 'bottle_swap' ? [b.id + ':swap:' + i] : [])),
    ]),
  )
  const unread = computed(() => updates.value.filter((id) => !seen.value.includes(id)).length)
  function mark() {
    seen.value = updates.value.slice()
    localStorage.setItem('bottles:' + identity.value, JSON.stringify(seen.value))
  }
  let serial = 0,
    timer: number | undefined
  async function refresh() {
    if (!identity.value) return
    const current = ++serial
    try {
      const next = await window.pet.bottles()
      if (current !== serial) return
      book.value = next
      problem.value = ''
      if (onPage.value) mark()
    } catch (e) {
      if (current === serial) {
        problem.value = (e as Error).message.replace(
          /^Error invoking remote method '[^']+': (?:Error: )?/,
          '',
        )
        book.value = { nearby: [], mine: [] }
      }
    }
  }
  watch(
    identity,
    () => {
      serial++
      book.value = { nearby: [], mine: [] }
      problem.value = ''
      try {
        seen.value = JSON.parse(localStorage.getItem('bottles:' + identity.value) ?? '[]')
      } catch {
        seen.value = []
      }
      if (identity.value) void refresh()
    },
    { immediate: true },
  )
  watch(onPage, (open) => {
    if (open) void refresh()
  })
  onMounted(() => {
    timer = window.setInterval(() => {
      if (!document.hidden) void refresh()
    }, 8000)
  })
  onUnmounted(() => {
    clearInterval(timer)
    serial++
  })
  return { book, problem, unread, refresh }
}
