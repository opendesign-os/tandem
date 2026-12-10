import type { Bar } from '@tandem/components'
import type { Source } from '@tandem/models/api'
import type { MaybeRefOrGetter } from 'vue'
import { useFormats } from '@tandem/composables'
import { compact } from '@tandem/i18n'
import { computed, toValue } from 'vue'
import { useI18n } from 'vue-i18n'

export function useSources(sources: MaybeRefOrGetter<Source[] | undefined>, members = false) {
  const { t, te } = useI18n()
  const formats = useFormats()

  const named = (scope: string, value: string) => (te(`${scope}.${value}`) ? t(`${scope}.${value}`) : value)
  const entry = (item: Source) => {
    if (item.origin && te(`origin.${item.origin}`)) return t(`origin.${item.origin}`)
    const entrypoint = item.entrypoint ? named('entrypoint', item.entrypoint) : ''
    return item.origin ? `${entrypoint || item.origin}${entrypoint ? ` (${item.origin})` : ''}` : entrypoint
  }

  return computed<Bar[]>(() =>
    (toValue(sources) ?? []).map((item) => {
      const runtime = t(`runtime.${item.runtime}`)
      const where = entry(item)
      const tokens = t('count.tokens', { n: compact(item.tokens) }, item.tokens)
      const cost = formats.currency(item.cost)
      return {
        label: where ? t('report.sourced', { runtime, entrypoint: where }) : runtime,
        value: item.turns,
        detail: members ? t('report.spread', { members: t('count.members', { n: item.users }, item.users), tokens, cost }) : t('report.consumption', { tokens, cost }),
      }
    }),
  )
}
