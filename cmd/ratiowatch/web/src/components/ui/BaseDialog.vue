<script setup lang="ts">
import { X } from 'lucide-vue-next'
import { onBeforeUnmount, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'

// The only dialog shell in the app; uses native <dialog> showModal() with top-layer focus trap,
// overscroll containment, closedby light-dismiss (plus Safari fallback), fixed header/footer and scrollable body.
// (全站唯一的弹窗外壳：基于原生 <dialog> showModal()，固定头尾、主体滚动、支持遮罩关闭与 Safari 回退)
const props = withDefaults(
  defineProps<{
    open: boolean
    title: string
    description?: string
    width?: 'sm' | 'md' | 'lg'
    // Mask click does not close by default: a half-filled form would be lost (默认点遮罩不关闭，免得表单丢内容)
    closeOnMask?: boolean
  }>(),
  { width: 'md', closeOnMask: false },
)

const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const titleId = useId()
const descId = useId()
const dialogRef = ref<HTMLDialogElement | null>(null)

const widthClass: Record<'sm' | 'md' | 'lg', string> = {
  sm: 'w-[440px]',
  md: 'w-[560px]',
  lg: 'w-[640px]',
}

const supportsClosedBy = typeof HTMLDialogElement !== 'undefined' && 'closedBy' in HTMLDialogElement.prototype
let pressedOutside = false

function isOutsideDialog(dialog: HTMLDialogElement, e: PointerEvent): boolean {
  const rect = dialog.getBoundingClientRect()
  return e.clientX < rect.left || e.clientX > rect.right || e.clientY < rect.top || e.clientY > rect.bottom
}

function onPointerDown(e: PointerEvent) {
  if (supportsClosedBy || !props.closeOnMask || !dialogRef.value) return
  pressedOutside = isOutsideDialog(dialogRef.value, e)
}

function onPointerUp(e: PointerEvent) {
  if (supportsClosedBy || !props.closeOnMask || !dialogRef.value) return
  if (pressedOutside && isOutsideDialog(dialogRef.value, e)) emit('close')
  pressedOutside = false
}

function onCancel(e: Event) {
  // Keep Vue props.open as the single source of truth for closing (保持 Vue props.open 为唯一关闭真源)
  e.preventDefault()
  emit('close')
}

function onNativeClose() {
  if (props.open) emit('close')
}

watch(
  () => props.open,
  (isOpen) => {
    const el = dialogRef.value
    if (!el) return
    if (isOpen) {
      if (!el.open) el.showModal()
    } else if (el.open) {
      el.close()
    }
  },
  { immediate: true, flush: 'post' },
)

onBeforeUnmount(() => {
  const el = dialogRef.value
  if (el?.open) el.close()
})
</script>

<template>
  <Teleport to="body">
    <dialog
      ref="dialogRef"
      class="rw-dialog"
      :class="widthClass[width]"
      v-bind="{ closedby: closeOnMask ? 'any' : 'closerequest' }"
      :aria-labelledby="titleId"
      :aria-describedby="description ? descId : undefined"
      @cancel="onCancel"
      @close="onNativeClose"
      @pointerdown="onPointerDown"
      @pointerup="onPointerUp"
    >
      <div v-if="open" class="flex min-h-0 flex-1 flex-col overflow-hidden">
        <header
          class="flex shrink-0 items-start justify-between gap-4 border-b border-line bg-surface px-5 py-4 sm:px-6"
        >
          <div class="min-w-0">
            <h2 :id="titleId" class="text-xl font-bold tracking-tight text-ink">{{ title }}</h2>
            <p v-if="description" :id="descId" class="mt-1 text-sm text-muted">{{ description }}</p>
          </div>
          <button
            type="button"
            class="icon-btn -mt-0.5 -mr-1.5"
            :aria-label="t('common.close')"
            @click="emit('close')"
          >
            <X class="size-5" />
          </button>
        </header>

        <div class="min-h-0 flex-1 overflow-y-auto overscroll-contain px-5 py-4 sm:px-6">
          <slot />
        </div>

        <footer
          v-if="$slots.footer || $slots['footer-left']"
          class="flex shrink-0 flex-wrap items-center gap-3 border-t border-line bg-surface-band px-5 py-3.5 sm:px-6"
          :class="$slots['footer-left'] ? 'justify-between' : 'justify-end'"
        >
          <div v-if="$slots['footer-left']" class="flex items-center gap-2">
            <slot name="footer-left" />
          </div>
          <div v-if="$slots.footer" class="flex items-center justify-end gap-2.5">
            <slot name="footer" />
          </div>
        </footer>
      </div>
    </dialog>
  </Teleport>
</template>
