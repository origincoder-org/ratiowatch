<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import BaseDialog from './BaseDialog.vue'

// Shared confirmation dialog replacing native window.confirm() across the app (全站统一二次确认弹窗，替代原生 confirm)
withDefaults(
  defineProps<{
    open: boolean
    title: string
    description: string
    confirmText?: string
    danger?: boolean
    busy?: boolean
  }>(),
  { danger: false, busy: false },
)

const emit = defineEmits<{
  confirm: []
  close: []
}>()

const { t } = useI18n()
</script>

<template>
  <BaseDialog :open="open" :title="title" width="sm" close-on-mask @close="emit('close')">
    <p class="text-sm leading-relaxed text-ink-secondary">{{ description }}</p>
    <template #footer>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="emit('close')">
        {{ t('common.cancel') }}
      </button>
      <button
        type="button"
        class="btn btn-sm"
        :class="danger ? 'btn-danger' : 'btn-primary'"
        :disabled="busy"
        @click="emit('confirm')"
      >
        {{ confirmText || t('common.confirm') }}
      </button>
    </template>
  </BaseDialog>
</template>
