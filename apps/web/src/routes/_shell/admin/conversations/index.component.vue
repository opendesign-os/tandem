<script setup lang="ts">
import type { Conversation } from '@tandem/models/api'
import { CalendarDays, Eye, UserRound } from '@lucide/vue'
import { Choice, columnHelper, DataTable, Page, Panel, Person, Picker } from '@tandem/components'
import { useCollection, useFormats, usePlaceholder } from '@tandem/composables'
import { ListConversationsParams } from '@tandem/models/api'
import { getListConversationsQueryKey, getListConversationsUrl, listConversations, useListConversationMembers } from '@tandem/queries/api'
import { Alert, AlertDescription } from '@tandem/shadcn/components/alert'
import { Badge } from '@tandem/shadcn/components/badge'
import { getRouteApi, useRouter } from '@tanstack/vue-router'
import { computed, h } from 'vue'
import { useI18n } from 'vue-i18n'
import { Transcript } from '../../../../components'

const route = getRouteApi('/_shell/admin/conversations/')
const search = route.useSearch()
const navigate = route.useNavigate()
const router = useRouter()
const update = (patch: Partial<typeof search.value>) => navigate({ search: (previous) => ({ ...previous, ...patch }), replace: true })

const { t, d } = useI18n()
const formats = useFormats()

const periods = computed(() => ListConversationsParams.shape.days.unwrap().options.map((option) => ({ value: String(option.value), label: t('ui.recent', { n: option.value }, option.value) })))
const { data: reviewable } = useListConversationMembers(() => ({ limit: 200 }))
const subjects = computed(() => [
  { value: '', label: t('conversations.everyone') },
  ...(reviewable.value?.items ?? []).map((member) => ({ value: member.id, label: member.name, detail: member.email })),
])

const list = useCollection({
  fetch: listConversations,
  key: getListConversationsQueryKey,
  url: getListConversationsUrl,
  params: () => ({ days: search.value.days, member: search.value.member ? [search.value.member] : undefined }),
  sort: [{ id: 'started_at', desc: true }],
})
const placeholder = usePlaceholder({ isPending: computed(() => list.pending), error: computed(() => list.error) }, () => t('conversations.empty'))
const target = computed<string | undefined>((previous) => search.value.session || previous)

let pushed = false

function open(conversation: Conversation) {
  pushed = true
  navigate({ search: (previous) => ({ ...previous, session: conversation.session }) })
}

function close() {
  if (pushed) router.history.back()
  else update({ session: '' })
  pushed = false
}

const column = columnHelper<Conversation>()
const columns = [
  column.accessor('name', {
    header: () => t('term.member'),
    cell: ({ row }) => h(Person, { name: row.original.name, detail: row.original.email }),
    enableSorting: false,
  }),
  column.accessor((conversation) => conversation.projects.join(', ') || conversation.folder || '', {
    id: 'place',
    header: () => t('conversations.place'),
    cell: ({ row }) =>
      h('span', { class: 'flex min-w-0 flex-col' }, [
        h('span', { class: 'truncate' }, row.original.projects.join(', ') || row.original.folder || '—'),
        h('span', { class: 'truncate font-mono text-xs text-muted-foreground' }, row.original.session.slice(0, 8)),
      ]),
    enableSorting: false,
  }),
  column.accessor((conversation) => conversation.projects, { id: 'project', header: () => t('label.project'), enableSorting: false, meta: { hidden: true, facet: (value: string) => value } }),
  column.accessor('started_at', { header: () => t('conversations.started'), cell: ({ getValue }) => d(new Date(getValue()), 'time'), meta: { muted: true } }),
  column.accessor('duration', { header: () => t('conversations.duration'), cell: ({ getValue }) => (getValue() ? formats.duration(getValue() * 1000) : '—'), meta: { align: 'end', muted: true, from: '3xl' } }),
  column.accessor('turns', { header: () => t('figure.turns.label'), cell: ({ getValue }) => formats.integer(getValue()), meta: { align: 'end' } }),
  column.accessor('tokens', { header: () => t('figure.tokens.label'), cell: ({ getValue }) => formats.tokens(getValue()), meta: { align: 'end', from: '3xl' } }),
  column.accessor('cost', { header: () => t('figure.cost.label'), cell: ({ getValue }) => formats.currency(getValue()), meta: { align: 'end', from: '4xl' } }),
  column.accessor('content', {
    header: () => t('conversations.content'),
    cell: ({ row }) =>
      h('span', { class: 'flex flex-wrap gap-1' }, [
        h(Badge, { variant: row.original.content ? 'green' : 'gray' }, () => t(row.original.content ? 'conversations.uploaded' : 'conversations.missing')),
        row.original.runtime === 'cloud' && h(Badge, { variant: 'blue', title: t('conversations.cloud') }, () => t('runtime.cloud')),
      ]),
    enableSorting: false,
  }),
]
</script>

<template>
  <Page :title="t('shell.pages.admin.conversations')" :description="t('conversations.description')">
    <template #actions>
      <Picker :model-value="search.member" class="w-64" :options="subjects" :label="t('conversations.everyone')" :icon="UserRound" @update:model-value="(member) => update({ member })" />
      <Choice :model-value="String(search.days)" :options="periods" :label="t('term.period')" :icon="CalendarDays" @update:model-value="(days) => update({ days: Number(days) as typeof search.days })" />
    </template>

    <Alert variant="info">
      <Eye />
      <AlertDescription>{{ t('conversations.audit') }}</AlertDescription>
    </Alert>

    <Panel :title="t('conversations.sessions')" flush>
      <DataTable :collection="list" name="conversations" :columns="columns" @open="open">
        <template #empty>
          {{ placeholder }}
        </template>
      </DataTable>
    </Panel>

    <Transcript v-if="target" :key="target" :session="target" :open="search.session !== ''" @update:open="(value) => value || close()" />
  </Page>
</template>
