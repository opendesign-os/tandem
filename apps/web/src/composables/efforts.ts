import type { Bar } from '@tandem/components'
import type { Effort } from '@tandem/models/api'
import type { MaybeRefOrGetter } from 'vue'
import { muted } from '@tandem/components'
import { useFormats } from '@tandem/composables'
import { compact } from '@tandem/i18n'
import { computed, toValue } from 'vue'
import { useI18n } from 'vue-i18n'

export function useEfforts(efforts: MaybeRefOrGetter<Effort[] | undefined>) {
  const { t } = useI18n()
  const formats = useFormats()

  return computed<Bar[]>(() =>
    (toValue(efforts) ?? []).map((item) => ({
      label: item.effort ? t('report.leveled', { model: item.model ?? t('report.unmodeled'), level: t(`effort.${item.effort}`) }) : t('report.unleveled'),
      value: item.turns,
      ...(item.effort ? {} : { color: muted }),
      detail: t('report.consumption', { tokens: t('count.tokens', { n: compact(item.tokens) }, item.tokens), cost: formats.currency(item.cost) }),
    })),
  )
}
