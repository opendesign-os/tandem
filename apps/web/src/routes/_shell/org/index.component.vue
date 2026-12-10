<script setup lang="ts">
import type { Bar, Series } from '@tandem/components'
import type { Figure, Rank } from '@tandem/models/api'
import { Share2 } from '@lucide/vue'
import { bounds } from '@tandem/common'
import { Bars, Breakdown, Chart, Funnel, Heatmap, Metric, Page, palette, Panel, Strip, Summary } from '@tandem/components'
import { useCopy, useFormats, usePanel } from '@tandem/composables'
import { useGetOrgOverview } from '@tandem/queries/api'
import { Button } from '@tandem/shadcn/components/button'
import { Skeleton } from '@tandem/shadcn/components/skeleton'
import { keepPreviousData } from '@tanstack/vue-query'
import { getRouteApi } from '@tanstack/vue-router'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Range } from '../../../components'
import { useCompare, useEfforts, useFigures, useHours, useModels, useSources } from '../../../composables'
import { Project, Scope } from './-components'

const route = getRouteApi('/_shell/org/')
const search = route.useSearch()
const navigate = route.useNavigate()
const update = (patch: Partial<typeof search.value>) => navigate({ search: (previous) => ({ ...previous, ...patch }), replace: true })
const rescope = (scope: string) => update(scope.startsWith('project:') ? { scope, project: '' } : { scope })

const { t } = useI18n()
const formats = useFormats()
const copy = useCopy()
const link = () => copy(window.location.href)

const { data: overview, error, isPlaceholderData } = useGetOrgOverview(
  () => ({ scope: search.value.scope || undefined, project: search.value.project || undefined, range: search.value.range }),
  { query: { placeholderData: keepPreviousData } },
)

const { tiles, figure, labels, titles, partial, label, hint, format, tick, series, trend, alternate } = useFigures(overview)
const compare = useCompare()
const { mix, costs } = useModels(() => overview.value?.models)
const hours = useHours(overview)
const efforts = useEfforts(() => overview.value?.efforts)
const sources = useSources(() => overview.value?.sources, true)

const scope = computed(() => search.value.scope || overview.value?.scope || '')
const { loading, failure, message } = usePanel(overview, error)

const seats = computed(() => formats.integer(overview.value?.funnel.seats))
const headline = computed(() =>
  alternate(
    (['users', 'active_days_per_user', 'turns', 'tokens', 'cost', 'cost_per_user'] as const).flatMap((name) => {
      const tile = tiles.value[name]
      return tile ? [tile] : []
    }),
  ),
)
const rates = computed(() => {
  const funnel = overview.value?.funnel
  const { new_users: fresh, active_rate: active, coverage, cache_hit_rate: cache } = tiles.value
  const users = figure('users')?.value ?? 0
  const newcomers = figure('new_users')?.value ?? 0
  const hit = figure('cache_hit_rate')
  if (!funnel || !fresh || !active || !coverage || !cache || !hit) return []
  return [
    {
      ...fresh,
      trend: undefined,
      parts: [
        { label: t('overview.scale.fresh'), value: newcomers, color: palette[1], detail: formats.integer(newcomers) },
        { label: t('overview.scale.returning'), value: Math.max(0, users - newcomers), color: palette[0], detail: formats.integer(Math.max(0, users - newcomers)) },
      ],
    },
    { ...active, ratio: undefined, quota: { value: funnel.active, total: funnel.seats, color: palette[0], labels: [t('overview.scale.active', { n: formats.integer(funnel.active) }), t('overview.scale.seats', { n: seats.value })] as [string, string] } },
    { ...coverage, ratio: undefined, ticks: { value: funnel.bound, total: funnel.seats, color: palette[2], labels: [t('overview.scale.bound', { n: formats.integer(funnel.bound) }), t('overview.scale.seats', { n: seats.value })] as [string, string] } },
    { ...cache, ratio: undefined, trend: trend(hit) },
  ]
})
const description = computed(() =>
  overview.value ? t('overview.description', { range: t(`range.${search.value.range}`), users: formats.integer(figure('users')?.value), turns: formats.integer(figure('turns')?.value) }) : undefined,
)

const steps = computed(() => {
  const funnel = overview.value?.funnel
  return funnel ? (['seats', 'bound', 'active', 'heavy'] as const).map((step) => ({ label: t(`funnel.${step}`), value: funnel[step] })) : []
})
const drops = computed(() => {
  const funnel = overview.value?.funnel
  if (!funnel) return []
  return [
    { label: t('overview.drops.unbound'), value: formats.integer(Math.max(0, funnel.seats - funnel.bound)) },
    { label: t('overview.drops.unused'), value: formats.integer(Math.max(0, funnel.bound - funnel.active)) },
    { label: t('overview.drops.light'), value: formats.integer(Math.max(0, funnel.active - funnel.heavy)) },
  ]
})

const distribution = computed(() => {
  const buckets = overview.value?.distribution ?? []
  return {
    labels: buckets.map(bounds),
    titles: buckets.map((bucket) => t('report.bucket', { range: bounds(bucket) })),
    series: [{ key: 'headcount', label: t('overview.headcount'), color: palette[0], mark: 'bar', values: buckets.map((bucket) => bucket.count) }] satisfies Series[],
  }
})

const definitions: Array<[Figure['name'], ...Figure['name'][]]> = [
  ['users', 'new_users'],
  ['active_rate'],
  ['coverage'],
  ['turns'],
  ['tokens'],
  ['active_days_per_user'],
  ['cost'],
  ['cost_per_user'],
  ['cache_hit_rate'],
]
const trends = computed(() =>
  definitions.map((names) => ({
    key: names[0],
    title: label(names[0]),
    description: hint(names[0]),
    format: format(names[0]),
    tick: tick(names[0]),
    series: names.flatMap((name, index) => {
      const item = figure(name)
      return item ? [series(name, item.series, palette[index], index ? 'line' : 'area')] : []
    }),
  })),
)

const counting = { format: formats.integer, polarity: 1, count: true } as const
const calls = ['skills', 'connectors'] as const
const rank = (items: Rank[]): Bar[] =>
  items.slice(0, 10).map((item) => ({
    label: item.name,
    value: item.count,
    detail: t('count.members', { n: formats.integer(item.users) }, item.users),
    change: compare(item.count, item.previous, counting),
  }))
function summarize(items: Rank[], total: string) {
  const count = items.reduce((sum, item) => sum + item.count, 0)
  const previous = items.reduce((sum, item) => sum + item.previous, 0)
  const top = items[0]
  return [
    { label: total, value: formats.integer(count), change: compare(count, previous, counting) },
    { label: t('report.summary.distinct'), value: formats.integer(items.length) },
    ...(top && count ? [{ label: t('report.summary.top'), value: `${top.name} ${formats.ratio(top.count / count)}` }] : []),
  ]
}
const paired = computed(() => tops.value.skills.items.length === tops.value.connectors.items.length)
const tops = computed(() => {
  const value = overview.value
  return {
    skills: { items: rank(value?.skills ?? []), summary: summarize(value?.skills ?? [], t('report.summary.calls')) },
    connectors: { items: rank(value?.connectors ?? []), summary: summarize(value?.connectors ?? [], t('report.summary.calls')) },
    folders: { items: rank(value?.folders ?? []), summary: summarize(value?.folders ?? [], t('report.summary.turns')) },
  }
})
</script>

<template>
  <Page :title="t('shell.pages.org.overview')" :description="description">
    <template #actions>
      <Button variant="outline" size="sm" class="font-normal" @click="link">
        <Share2 class="text-muted-foreground" />
        {{ t('ui.share') }}
      </Button>
    </template>

    <template #filters>
      <Scope :model-value="scope" @update:model-value="rescope" />
      <Project v-if="!scope.startsWith('project:')" :model-value="search.project" @update:model-value="(project) => update({ project })" />
      <Range :model-value="search.range" :span="overview?.range" @update:model-value="(range) => update({ range })" />
    </template>

    <div class="flex flex-col gap-4 transition-opacity" :class="{ 'opacity-60': isPlaceholderData }">
      <template v-if="!failure">
        <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-6">
          <template v-if="overview">
            <Metric v-for="tile in headline" :key="tile.label" v-bind="tile" />
          </template>
          <template v-else>
            <Skeleton v-for="index in 6" :key="index" class="h-32 rounded-xl bg-foreground/5" />
          </template>
        </div>
        <Strip v-if="overview" :items="rates" />
        <Skeleton v-else class="h-24 rounded-xl bg-foreground/5" />
      </template>

      <div class="grid gap-4 lg:grid-cols-2">
        <Panel :title="t('overview.funnel')" :description="t('overview.adoption')" :loading="loading" :message="message(!steps[0]?.value)" lazy>
          <Funnel :steps="steps" :label="t('overview.headcount')" :format="formats.integer" />
          <template #footer>
            <Summary :items="drops" />
          </template>
        </Panel>
        <Panel :title="t('overview.distribution')" :description="t('overview.spread')" :loading="loading" :message="message(!distribution.series[0]?.values.some(Boolean))" lazy>
          <Chart v-bind="distribution" :format="formats.integer" :height="180" />
        </Panel>
      </div>

      <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3 [&>*:last-child:nth-child(odd)]:md:max-xl:col-span-2">
        <Panel v-for="item in trends" :key="item.key" :title="item.title" :description="item.description" :loading="loading" :message="message(!item.series.length)" lazy>
          <Chart :labels="labels" :titles="titles" :series="item.series" :partial="partial" :format="item.format" :tick="item.tick" :height="150" />
        </Panel>
      </div>

      <div class="grid gap-4 xl:grid-cols-3">
        <Panel class="xl:col-span-2" :title="t('report.models')" :description="t('report.mix')" :loading="loading" :message="message(!mix.length)" lazy>
          <Chart :labels="labels" :titles="titles" :series="mix" :partial="partial" :format="formats.tokens" :height="220" />
        </Panel>
        <Panel :title="t('report.costs')" :description="t('report.pricing')" :loading="loading" :message="message(!costs.length)" lazy>
          <Breakdown :items="costs" :label="label('cost')" :format="formats.currency" />
        </Panel>
      </div>

      <Panel :title="t('report.hours')" :description="t('report.rhythm')" :loading="loading" :message="message(!hours.values.some(Boolean))" lazy>
        <Heatmap v-bind="hours" :format="formats.integer" />
      </Panel>

      <div class="grid gap-4" :class="{ 'lg:grid-cols-2': paired }">
        <Panel v-for="key in calls" :key="key" :title="t(`overview.${key}`)" :description="t('overview.ranking')" :loading="loading" :message="message(!tops[key].items.length)" lazy>
          <Bars :items="tops[key].items" :label="t('report.calls')" :format="formats.integer" />
          <template v-if="tops[key].items.length > 1" #footer>
            <Summary :items="tops[key].summary" />
          </template>
        </Panel>
      </div>

      <div class="grid gap-4 lg:grid-cols-3">
        <Panel class="lg:col-span-2 lg:row-span-2" :title="t('overview.folders')" :description="t('overview.ranking')" :loading="loading" :message="message(!tops.folders.items.length)" lazy>
          <Bars :items="tops.folders.items" :label="label('turns')" :format="formats.integer" :columns="tops.folders.items.length > 4 ? 2 : 1" />
          <template v-if="tops.folders.items.length > 1" #footer>
            <Summary :items="tops.folders.summary" />
          </template>
        </Panel>
        <Panel :title="t('report.efforts')" :description="t('report.levels')" :loading="loading" :message="message(!efforts.length)" lazy>
          <Breakdown :items="efforts" :label="label('turns')" :format="formats.integer" />
        </Panel>
        <Panel :title="t('report.sources')" :description="t('report.where')" :loading="loading" :message="message(!sources.length)" lazy>
          <Breakdown :items="sources" :label="label('turns')" :format="formats.integer" />
        </Panel>
      </div>
    </div>
  </Page>
</template>
