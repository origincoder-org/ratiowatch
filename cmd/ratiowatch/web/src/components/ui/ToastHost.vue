<script setup lang="ts">
import { AlertCircle, CheckCircle2 } from 'lucide-vue-next'
import { ref, watch } from 'vue'
import { useToast } from '@/stores/toast'

const toast = useToast()
const hostRef = ref<HTMLElement | null>(null)

// Promote toast container to the top layer via popover="manual" so feedback stays visible above modal <dialog>s;
// immediate post-flush watch syncs once after mount so toasts pushed during initial guards are never missed.
// (使用 popover="manual" 将 Toast 提升至顶层，immediate post watch 保证挂载后立即同步且不重复触发)
function syncPopover() {
  const el = hostRef.value
  if (!el || !el.isConnected || typeof el.showPopover !== 'function') return
  try {
    if (toast.items.length > 0) {
      if (el.matches(':popover-open')) el.hidePopover()
      el.showPopover()
    } else if (el.matches(':popover-open')) {
      el.hidePopover()
    }
  } catch {
    // Fallback to regular fixed positioning if popover state transitions are unsupported (不支持时退回常规 fixed 定位)
  }
}

watch(
  () => toast.items.map((item) => item.id).join(','),
  () => {
    syncPopover()
  },
  { immediate: true, flush: 'post' },
)
</script>

<template>
  <div
    ref="hostRef"
    popover="manual"
    class="rw-toast-popover pointer-events-none z-[1000] flex-col items-end gap-2"
    :class="toast.items.length > 0 ? 'flex' : 'hidden'"
  >
    <div
      v-for="item in toast.items"
      :key="item.id"
      :role="item.kind === 'error' ? 'alert' : 'status'"
      class="pointer-events-auto flex max-w-md items-center gap-2.5 rounded-row border bg-surface px-4 py-3 text-sm font-medium shadow-pop"
      :class="
        item.kind === 'error' ? 'border-danger-border text-danger-ink' : 'border-success-border text-ink'
      "
    >
      <AlertCircle v-if="item.kind === 'error'" class="size-5 shrink-0 text-danger" aria-hidden="true" />
      <CheckCircle2 v-else class="size-5 shrink-0 text-success" aria-hidden="true" />
      <span class="break-words">{{ item.text }}</span>
    </div>
  </div>
</template>
