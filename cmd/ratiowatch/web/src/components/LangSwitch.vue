<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { SiteLanguage } from '@/config/locale'
import { currentLanguage, setLanguage } from '@/i18n'

const { t } = useI18n()
const toggle = () =>
  setLanguage(currentLanguage() === SiteLanguage.Chinese ? SiteLanguage.English : SiteLanguage.Chinese)
</script>

<template>
  <button
    type="button"
    class="btn btn-ghost min-h-10 px-2.5 text-sm font-semibold sm:min-h-9"
    :aria-label="t('common.language')"
    @click="toggle"
  >
    {{ currentLanguage() === SiteLanguage.Chinese ? 'EN' : '中文' }}
  </button>
</template>
