<script setup lang="ts">
import type { GetMyReportParams, ListOrgMemberSessionsParams, SessionItem } from '@tandem/models/api'
import { Cloud, Folder, Trash2 } from '@lucide/vue'
import { midnight } from '@tandem/common'
import { Confirm, Panel } from '@tandem/components'
import { useAccess, useCollection, useFormats, usePlaceholder } from '@tandem/composables'
import {
  getListMySessionsQueryKey,
  getListMySessionsUrl,
  getListOrgMemberSessionsQueryKey,
  getListOrgMemberSessionsUrl,
  listMySessions,
  listOrgMemberSessions,
  useDeleteSession,
} from '@tandem/queries/api'
import { Button } from '@tandem/shadcn/components/button'
import { computed, defineAsyncComponent, ref, toRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'

const Transcript = defineAsyncComponent(() => import('./Transcript.vue'))

const props = withDefaults(defineProps<{ range: NonNullable<GetMyReportParams['range']>; member?: string; scope?: string }>(), { member: undefined, scope: undefined })

const { t, d } = useI18n()
const formats = useFormats()

const member = () => props.member ?? ''
const list = props.member === undefined
  ? useCollection({ fetch: listMySessions, key: getListMySessionsQueryKey, url: getListMySessionsUrl, params: () => ({ range: props.range }) })
  : useCollection({
      fetch: (params: ListOrgMemberSessionsParams | undefined, init?: RequestInit) => listOrgMemberSessions(member(), params, init),
      key: (params) => getListOrgMemberSessionsQueryKey(member(), params),
      url: (params) => getListOrgMemberSessionsUrl(member(), params),
      params: () => ({ scope: props.scope, range: props.range }),
    })

const days = computed(() => [...new Map(list.pages.flatMap((page) => page.days).map((day) => [day.date, day])).values()])
const groups = computed(() => days.value.map((day) => ({ ...day, items: list.items.filter((item) => item.date === day.date) })).filter((day) => day.items.length))

const placeholder = usePlaceholder({ isPending: toRef(list, 'pending'), error: toRef(list, 'error') }, () => t('report.quiet'))
const turns = (value: number) => t('count.turns', { n: formats.integer(value) }, value)

const allows = useAccess()
const readable = computed(() => allows({ permission: 'tandem.conversations.read' }))
const target = ref<string>()
const open = ref(false)

function show(session: string) {
  if (!readable.value) return
  target.value = session
  open.value = true
}

const removable = computed(() => allows({ permission: 'tandem.sessions.delete' }))
const doomed = ref<SessionItem>()
const confirming = ref(false)
const { mutate: remove } = useDeleteSession()

function ask(item: SessionItem) {
  doomed.value = item
  confirming.value = true
}

function erase() {
  if (doomed.value) remove({ session: encodeURIComponent(doomed.value.session) }, { onSuccess: () => toast.success(t('report.removed')) })
}
</script>

<template>
  <Panel :title="t('report.sessions')" :description="t('report.journal')" flush>
    <template v-if="groups.length">
      <section v-for="day in groups" :key="day.date" class="border-t first:border-t-0">
        <h3 class="flex items-center justify-between gap-4 bg-muted/50 px-5 py-2 text-xs">
          <span class="font-medium text-foreground/80">{{ d(midnight(day.date), 'day') }} {{ d(midnight(day.date), 'weekday') }}</span>
          <span class="text-muted-foreground tabular-nums">{{ t('count.sessions', { n: formats.integer(day.sessions) }, day.sessions) }} · {{ turns(day.turns) }}</span>
        </h3>
        <ul class="divide-y border-t">
          <li
            v-for="item in day.items"
            :key="item.session"
            class="group flex items-center gap-3 px-5 py-3"
            :class="readable && 'cursor-pointer transition-colors outline-none hover:bg-muted/50 focus-visible:bg-muted/50 focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:ring-inset'"
            :tabindex="readable ? 0 : undefined"
            @click="show(item.session)"
            @keydown.enter.self="show(item.session)"
          >
            <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-primary/10 text-primary" aria-hidden="true">
              <Cloud v-if="item.runtime === 'cloud'" class="size-4" />
              <Folder v-else class="size-4" />
            </span>
            <div class="min-w-0 flex-1">
              <p class="truncate font-medium">
                {{ item.folder ?? (item.runtime === 'cloud' ? t('runtime.cloud') : t('report.unfiled')) }}
              </p>
              <p class="text-xs whitespace-nowrap text-muted-foreground tabular-nums">
                {{ d(new Date(item.started_at), 'clock') }}<template v-if="item.runtime === 'cloud' && item.folder"> · {{ t('runtime.cloud') }}</template>
              </p>
            </div>
            <div class="shrink-0 text-right">
              <p class="font-medium tabular-nums">
                {{ turns(item.turns) }}
              </p>
              <p class="text-xs whitespace-nowrap text-muted-foreground tabular-nums">
                {{ t('count.tokens', { n: formats.tokens(item.tokens) }, item.tokens) }} · {{ t('report.cost', { value: formats.currency(item.cost) }) }}
              </p>
            </div>
            <Button
              v-if="removable"
              variant="ghost"
              size="icon-sm"
              class="shrink-0 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100 focus-visible:opacity-100"
              :aria-label="t('ui.delete')"
              :title="t('ui.delete')"
              @click.stop="ask(item)"
            >
              <Trash2 />
            </Button>
          </li>
        </ul>
      </section>
      <div v-if="list.more" class="border-t px-5 py-3 text-center">
        <Button variant="ghost" size="sm" :disabled="list.loading" @click="list.next()">
          {{ list.loading ? t('ui.loading') : t('ui.next') }}
        </Button>
      </div>
    </template>
    <p v-else class="px-5 py-8 text-center text-muted-foreground">
      {{ placeholder }}
    </p>
    <Transcript v-if="target" :key="target" v-model:open="open" :session="target" />
    <Confirm v-model:open="confirming" :title="t('report.remove.title', { folder: doomed?.folder ?? t('report.unfiled') })" :description="t('report.remove.detail')" :action="t('ui.delete')" @confirm="erase" />
  </Panel>
</template>
