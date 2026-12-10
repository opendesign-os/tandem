import type { MaybeRefOrGetter } from 'vue'
import { usePlaceholder } from '@tandem/composables'
import { compact } from '@tandem/i18n'
import { useQuery } from '@tanstack/vue-query'
import { refDebounced } from '@vueuse/core'
import { computed, ref, toValue } from 'vue'
import { useI18n } from 'vue-i18n'
import { conversation } from '../utils'

export function useTranscript(session: MaybeRefOrGetter<string>, enabled: MaybeRefOrGetter<boolean> = true) {
  const { t, n } = useI18n()

  const { data: transcript, isPending, error } = useQuery({ ...conversation(session), enabled })
  const placeholder = usePlaceholder({ isPending, error }, () => t('conversations.absent'))

  const query = ref('')
  const typed = refDebounced(query, 300)
  const wanted = computed(() => typed.value.trim().toLowerCase())
  const searchable = computed(() =>
    (transcript.value?.turns ?? []).map((turn) => ({ turn, text: [turn.prompt, turn.answer, ...turn.calls.flatMap((call) => [call.tool, call.input, call.output])].join('\n').toLowerCase() })),
  )
  const turns = computed(() => searchable.value.filter((item) => item.text.includes(wanted.value)).map((item) => item.turn))
  const tokens = computed(() => (transcript.value?.turns ?? []).reduce((sum, turn) => sum + turn.tokens, 0))
  const title = computed(() => (transcript.value ? t('conversations.title', { name: transcript.value.name }) : t('conversations.session')))
  const description = computed(() => {
    const value = transcript.value
    if (!value) return toValue(session)
    const count = value.turns.length
    const parts = [value.email, value.folder ?? t('report.unfiled'), t('count.turns', { n: n(count, 'integer') }, count), t('count.tokens', { n: compact(tokens.value) }, tokens.value), value.session]
    return (value.runtime === 'cloud' ? [t('conversations.cloud'), ...parts] : parts).join(' · ')
  })
  const message = computed(() => (wanted.value && transcript.value ? t('conversations.unmatched') : placeholder.value))

  return { query, turns, title, description, message }
}
