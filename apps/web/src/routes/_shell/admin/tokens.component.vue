<script setup lang="ts">
import type { Bar } from '@tandem/components'
import type { Token } from '@tandem/models/api'
import { compare, midnight, outdated } from '@tandem/common'
import { Breakdown, Chart, columnHelper, Confirm, DataTable, Page, palette, Panel, Person, Strip } from '@tandem/components'
import { useAccess, useCollection, useFormats, usePlaceholder } from '@tandem/composables'
import { getListAdminTokensQueryKey, getListAdminTokensUrl, listAdminTokens, useGetMyConfig, useGetTokenReporting, useListAdminTokens, useRevokeAdminToken } from '@tandem/queries/api'
import { Button } from '@tandem/shadcn/components/button'
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '@tandem/shadcn/components/card'
import { ToggleGroup, ToggleGroupItem } from '@tandem/shadcn/components/toggle-group'
import { computed, h, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { TokenState } from '../../../components'
import { useNames } from '../../../composables'
import { counted } from '../../../utils'

const { t, d } = useI18n()
const formats = useFormats()
const { unit } = useNames()
const allows = useAccess()

const list = useCollection({ fetch: listAdminTokens, key: getListAdminTokensQueryKey, url: getListAdminTokensUrl, sort: [{ id: 'name', desc: false }] })
list.filters = [{ id: 'state', value: ['active'] }]

const since = (hours: number) => new Date(Date.now() - hours * 3_600_000).toISOString()
const active = ['active' as const]
const { data: summary } = useListAdminTokens(() => ({ limit: 1, state: active }))
const { data: fresh } = useListAdminTokens(() => ({ limit: 1, state: active, seen_at_from: since(72) }))
const { data: weekly } = useListAdminTokens(() => ({ limit: 1, state: active, seen_at_from: since(7 * 24) }))
const { data: seen } = useListAdminTokens(() => ({ limit: 1, state: active, seen_at_from: new Date(0).toISOString() }))
const { data: config } = useGetMyConfig()
const { mutate: revoke } = useRevokeAdminToken()

const placeholder = usePlaceholder({ isPending: computed(() => list.pending), error: computed(() => list.error) }, () => t('tokens.empty'))

const valid = computed(() => summary.value?.total ?? 0)
const revoked = computed(() => summary.value?.facets.state?.revoked ?? 0)
const waiting = computed(() => valid.value - (seen.value?.total ?? 0))
const reporting = computed(() => weekly.value?.total ?? 0)
const plugins = computed(() => Object.entries(summary.value?.facets.plugin_version ?? {}))
const newest = computed(() => plugins.value.map(([version]) => version).sort(compare).at(-1))
const minimum = computed(() => config.value?.min_plugin_version ?? newest.value)
const stale = computed(() => plugins.value.filter(([version]) => minimum.value && outdated(version, minimum.value)).reduce((sum, [, count]) => sum + count, 0))
const share = (part: number) => (valid.value ? part / valid.value : 0)

function distribution(facet: Record<string, number> | undefined, minimum?: string): Bar[] {
  return Object.entries(facet ?? {})
    .sort(([a], [b]) => compare(b, a))
    .map(([version, count], index) => ({ label: version, value: count, color: palette[index % palette.length], detail: minimum && outdated(version, minimum) ? t('plugin.upgrade') : undefined }))
}
const versions = computed(() => [
  { key: 'plugin', title: t('tokens.plugins'), items: distribution(summary.value?.facets.plugin_version, config.value?.min_plugin_version) },
  { key: 'client', title: t('tokens.clients'), items: distribution(summary.value?.facets.client_version) },
])

const metrics = computed(() => [
  {
    label: t('tokens.valid'),
    value: formats.integer(valid.value),
    detail: t('tokens.recent', { recent: formats.integer(fresh.value?.total ?? 0), waiting: formats.integer(waiting.value) }),
    ticks: { value: fresh.value?.total ?? 0, total: valid.value, labels: [t('tokens.fresh', { n: formats.integer(fresh.value?.total ?? 0) }), t('tokens.all', { n: formats.integer(valid.value) })] as [string, string] },
  },
  { label: t('tokens.weekly'), value: formats.integer(reporting.value), hint: t('tokens.seen'), detail: t('tokens.share', { rate: formats.ratio(share(reporting.value)) }), ticks: { value: reporting.value, total: valid.value, labels: [t('tokens.week', { n: formats.integer(reporting.value) }), t('tokens.all', { n: formats.integer(valid.value) })] as [string, string], color: 'var(--chart-2)' }, },
  {
    label: t('tokens.stale'),
    value: formats.integer(stale.value),
    hint: minimum.value ? t('tokens.below', { version: minimum.value }) : undefined,
    detail: stale.value ? t('tokens.upgrade', { version: minimum.value ?? '' }) : t('tokens.zero.stale'),
    parts: counted(versions.value[0]?.items ?? [], formats.integer, t('ui.other')),
  },
  {
    label: t('token.revoked'),
    value: formats.integer(revoked.value),
    detail: revoked.value ? t('tokens.history', { n: formats.integer(valid.value + revoked.value) }) : t('tokens.zero.revoked'),
    ticks: { value: revoked.value, total: valid.value + revoked.value, labels: [t('tokens.gone', { n: formats.integer(revoked.value) }), t('tokens.history', { n: formats.integer(valid.value + revoked.value) })] as [string, string], color: 'var(--chart-4)' },
  },
])

const days = ref<'7' | '30' | '90'>('30')
const measure = ref<'tokens' | 'users'>('tokens')
const { data: daily, isPending: loading } = useGetTokenReporting(() => ({ days: Number(days.value) as 7 | 30 | 90 }))
const labels = computed(() => (daily.value?.days ?? []).map((day) => d(midnight(day.date), 'week')))
const titles = computed(() => (daily.value?.days ?? []).map((day) => d(midnight(day.date), 'date')))
const trend = computed(() => [{ key: measure.value, label: t(`tokens.measures.${measure.value}`), color: palette[measure.value === 'tokens' ? 0 : 1], mark: 'area' as const, values: (daily.value?.days ?? []).map((day) => day[measure.value]) }])

const confirming = ref(false)
const target = ref<Token>()

function ask(token: Token) {
  target.value = token
  confirming.value = true
}

const time = (value: string | null) => (value ? d(new Date(value), 'time') : '—')

const column = columnHelper<Token>()
const columns = column.columns([
  column.accessor('name', {
    header: () => t('term.person'),
    cell: ({ row }) => h(Person, { name: row.original.name, detail: row.original.email }, () => h('span', { class: 'truncate text-xs text-muted-foreground @3xl/table:hidden' }, unit(row.original.unit))),
  }),
  column.accessor('unit', { header: () => t('term.unit'), cell: ({ getValue }) => unit(getValue()), meta: { muted: true, from: '3xl' } }),
  column.accessor('hint', { header: () => t('term.token'), cell: ({ getValue }) => h('code', { class: 'font-medium' }, `…${getValue()}`), enableSorting: false }),
  column.accessor('created_at', { header: () => t('term.issued'), cell: ({ getValue }) => time(getValue()), meta: { muted: true, from: '5xl' } }),
  column.accessor('seen_at', { header: () => t('term.seen'), cell: ({ getValue }) => time(getValue()) }),
  column.accessor('ip', { id: 'ip', header: 'IP', cell: ({ getValue }) => getValue() ?? '—', enableSorting: false, meta: { muted: true, hidden: true } }),
  column.accessor('account_uuid', { header: () => t('term.claude'), cell: ({ getValue }) => getValue() ?? '—', enableSorting: false, meta: { muted: true, hidden: true } }),
  column.accessor('plugin_version', { header: () => t('term.version'), cell: ({ getValue }) => getValue() ?? '—', meta: { from: '3xl', facet: (value: string) => value } }),
  column.accessor('client_version', { header: 'Claude Code', cell: ({ getValue }) => getValue() ?? '—', meta: { muted: true, from: '4xl', facet: (value: string) => value } }),
  column.display({ id: 'state', header: () => t('term.status'), cell: ({ row }) => h(TokenState, { token: row.original }), meta: { facet: (value: string) => t(`token.${value}`) } }),
  column.display({
    id: 'revoke',
    cell: ({ row }) => (row.original.revoked_at || !allows({ permission: 'tandem.tokens.revoke' }) ? null : h(Button, { variant: 'outline', size: 'xs', onClick: () => ask(row.original) }, () => t('ui.revoke'))),
    meta: { align: 'end' },
  }),
])
</script>

<template>
  <Page :title="t('shell.pages.admin.tokens')" :description="t('tokens.note')">
    <Strip :items="metrics" />

    <Card class="border-0 shadow-card">
      <CardHeader>
        <CardTitle>{{ t('tokens.daily') }}</CardTitle>
        <CardDescription>{{ t('tokens.reporting') }}</CardDescription>
        <CardAction class="flex gap-2">
          <ToggleGroup type="single" variant="segment" :spacing="1" :model-value="measure" @update:model-value="(value) => value && (measure = value as typeof measure)">
            <ToggleGroupItem v-for="key in ['tokens', 'users'] as const" :key="key" :value="key">{{ t(`tokens.measures.${key}`) }}</ToggleGroupItem>
          </ToggleGroup>
          <ToggleGroup type="single" variant="segment" :spacing="1" :model-value="days" @update:model-value="(value) => value && (days = value as typeof days)">
            <ToggleGroupItem v-for="key in ['7', '30', '90'] as const" :key="key" :value="key">{{ t(`period.${{ 7: 'week', 30: 'month', 90: 'quarter' }[key]}`) }}</ToggleGroupItem>
          </ToggleGroup>
        </CardAction>
      </CardHeader>
      <CardContent>
        <Chart v-if="!loading" :labels="labels" :titles="titles" :series="trend" :partial="true" :format="formats.integer" :height="200" />
      </CardContent>
    </Card>

    <div class="grid items-stretch gap-4 lg:grid-cols-2">
      <Panel v-for="item in versions" :key="item.key" lazy :title="item.title" :description="t('tokens.distribution')" :loading="!summary" :message="item.items.length ? undefined : t('tokens.unreported')">
        <Breakdown :items="item.items" :label="t('tokens.count')" :format="formats.integer" />
      </Panel>
    </div>

    <Panel :title="t('tokens.list')" flush>
      <DataTable
        :collection="list"
        name="tokens"
        :columns="columns"
      >
        <template #empty>
          {{ placeholder }}
        </template>
      </DataTable>
    </Panel>

    <Confirm v-model:open="confirming" :title="target ? t('tokens.revoke.title', { name: target.name, hint: target.hint }) : ''" :description="t('tokens.revoke.detail')" :action="t('ui.revoke')" @confirm="target && revoke({ id: target.id })" />
  </Page>
</template>
