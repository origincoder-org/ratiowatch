<script setup lang="ts">
import { Moon, Sun } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { Theme } from '@/config/theme'
import { useTheme } from '@/stores/theme'

const { t } = useI18n()
const theme = useTheme()
</script>

<template>
  <button
    type="button"
    class="icon-btn"
    :aria-label="t('common.theme')"
    :aria-pressed="theme.theme === Theme.Dark"
    @click="theme.toggle"
  >
    <Sun v-if="theme.theme === Theme.Dark" class="size-5" aria-hidden="true" />
    <Moon v-else class="size-5" aria-hidden="true" />
  </button>
</template>
