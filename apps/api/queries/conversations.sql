-- name: Conversations :many
select s.id, s.member, m.name, m.email, coalesce(s.labels ->> 'folder', '')::text as folder, s.content,
    case when s.labels ->> 'runtime' = 'cloud' then 'cloud' else 'local' end::text as runtime,
    min(t.started)::timestamptz as started,
    greatest(max(t.started), coalesce(s.ended, max(t.started)))::timestamptz as ended,
    count(distinct t.number) as turns,
    coalesce(sum(u.input + u.output + u.cache_read + u.cache_write_5m + u.cache_write_1h), 0)::bigint as tokens,
    coalesce(sum(u.cost), 0)::float8 as cost,
    array_remove(array_agg(distinct p.name), null)::text[] as projects
from sessions s
join members m on m.id = s.member
left join units mu on mu.id = m.unit
join turns t on t.organization = s.organization and t.session = s.id
left join projects p on p.organization = t.organization and p.id = t.project
left join units pu on pu.id = p.unit
left join usage u on u.organization = t.organization and u.session = t.session and u.turn = t.number
where s.organization = sqlc.arg(organization)::uuid
    and t.started >= sqlc.arg(since)::timestamptz
    and (sqlc.arg(whole)::boolean or mu.path <@ sqlc.arg(paths)::text[]::ltree[] or s.member = any(sqlc.arg(members)::uuid[])
        or t.project = any(sqlc.arg(projects)::bigint[]) or pu.path <@ sqlc.arg(paths)::text[]::ltree[])
    and (sqlc.narg(people)::uuid[] is null or s.member = any(sqlc.narg(people)::uuid[]))
    and (sqlc.narg(slugs)::text[] is null or p.slug = any(sqlc.narg(slugs)::text[]))
    and (sqlc.narg(pattern)::text is null or s.id ilike sqlc.narg(pattern)::text or m.name ilike sqlc.narg(pattern)::text
        or m.email ilike sqlc.narg(pattern)::text or s.labels ->> 'folder' ilike sqlc.narg(pattern)::text)
group by s.id, s.member, m.name, m.email, s.labels, s.content, s.ended
order by
    case when sqlc.arg(sort)::text = 'started_at' then min(t.started) end asc,
    case when sqlc.arg(sort)::text = '-started_at' then min(t.started) end desc,
    case when sqlc.arg(sort)::text = 'duration' then greatest(max(t.started), coalesce(s.ended, max(t.started))) - min(t.started) end asc,
    case when sqlc.arg(sort)::text = '-duration' then greatest(max(t.started), coalesce(s.ended, max(t.started))) - min(t.started) end desc,
    case when sqlc.arg(sort)::text = 'turns' then count(distinct t.number) end asc,
    case when sqlc.arg(sort)::text = '-turns' then count(distinct t.number) end desc,
    case when sqlc.arg(sort)::text = 'tokens' then sum(u.input + u.output + u.cache_read + u.cache_write_5m + u.cache_write_1h) end asc nulls first,
    case when sqlc.arg(sort)::text = '-tokens' then sum(u.input + u.output + u.cache_read + u.cache_write_5m + u.cache_write_1h) end desc nulls last,
    case when sqlc.arg(sort)::text = 'cost' then sum(u.cost) end asc nulls first,
    case when sqlc.arg(sort)::text = '-cost' then sum(u.cost) end desc nulls last,
    s.id
limit sqlc.arg(size)::bigint offset sqlc.arg(skip)::bigint;

-- name: CountConversations :one
select count(distinct s.id)
from sessions s
join members m on m.id = s.member
left join units mu on mu.id = m.unit
join turns t on t.organization = s.organization and t.session = s.id
left join projects p on p.organization = t.organization and p.id = t.project
left join units pu on pu.id = p.unit
where s.organization = sqlc.arg(organization)::uuid
    and t.started >= sqlc.arg(since)::timestamptz
    and (sqlc.arg(whole)::boolean or mu.path <@ sqlc.arg(paths)::text[]::ltree[] or s.member = any(sqlc.arg(members)::uuid[])
        or t.project = any(sqlc.arg(projects)::bigint[]) or pu.path <@ sqlc.arg(paths)::text[]::ltree[])
    and (sqlc.narg(people)::uuid[] is null or s.member = any(sqlc.narg(people)::uuid[]))
    and (sqlc.narg(slugs)::text[] is null or p.slug = any(sqlc.narg(slugs)::text[]))
    and (sqlc.narg(pattern)::text is null or s.id ilike sqlc.narg(pattern)::text or m.name ilike sqlc.narg(pattern)::text
        or m.email ilike sqlc.narg(pattern)::text or s.labels ->> 'folder' ilike sqlc.narg(pattern)::text);

-- name: ConversationFacets :many
select 'project'::text as field, p.slug as value, count(distinct s.id) as count
from sessions s
join members m on m.id = s.member
left join units mu on mu.id = m.unit
join turns t on t.organization = s.organization and t.session = s.id
join projects p on p.organization = t.organization and p.id = t.project
left join units pu on pu.id = p.unit
where s.organization = sqlc.arg(organization)::uuid
    and t.started >= sqlc.arg(since)::timestamptz
    and (sqlc.arg(whole)::boolean or mu.path <@ sqlc.arg(paths)::text[]::ltree[] or s.member = any(sqlc.arg(members)::uuid[])
        or t.project = any(sqlc.arg(projects)::bigint[]) or pu.path <@ sqlc.arg(paths)::text[]::ltree[])
    and (sqlc.narg(people)::uuid[] is null or s.member = any(sqlc.narg(people)::uuid[]))
    and (sqlc.narg(pattern)::text is null or s.id ilike sqlc.narg(pattern)::text or m.name ilike sqlc.narg(pattern)::text
        or m.email ilike sqlc.narg(pattern)::text or s.labels ->> 'folder' ilike sqlc.narg(pattern)::text)
group by p.slug;

-- name: Conversation :one
select member, case when labels ->> 'runtime' = 'cloud' then 'cloud' else 'local' end::text as runtime
from sessions where organization = $1 and id = $2;

-- name: MarkContent :exec
update sessions set content = true
where organization = sqlc.arg(organization) and member = sqlc.arg(member) and id = any(sqlc.arg(sessions)::text[]) and not content;
