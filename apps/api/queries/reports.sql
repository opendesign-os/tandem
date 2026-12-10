-- name: Totals :many
with picked as (
    select t.session, t.started, t.interrupted, t.subagents, s.member,
        width_bucket(t.started, sqlc.arg(bounds)::timestamptz[]) as bin
    from turns t
    join sessions s on s.organization = t.organization and s.id = t.session
    where t.organization = sqlc.arg(organization)::uuid and s.member = any(sqlc.arg(members)::uuid[])
        and (not sqlc.arg(filtered)::boolean or t.project is not distinct from sqlc.narg(project)::bigint)
        and t.started >= (sqlc.arg(bounds)::timestamptz[])[1]
        and t.started < (sqlc.arg(bounds)::timestamptz[])[cardinality(sqlc.arg(bounds)::timestamptz[])]
),
counted as (
    select member, bin,
        count(*) as turns,
        count(distinct session) as sessions,
        count(distinct (started at time zone sqlc.arg(timezone)::text)::date) as days,
        count(*) filter (where interrupted) as interruptions,
        sum(subagents) as subagents
    from picked
    group by member, bin
),
spent as (
    select s.member, width_bucket(t.started, sqlc.arg(bounds)::timestamptz[]) as bin,
        sum(u.input) as input, sum(u.output) as output, sum(u.cache_read) as cache_read,
        sum(u.cache_write_5m + u.cache_write_1h) as cache_write, sum(u.cost) as cost
    from usage u
    join turns t on t.organization = u.organization and t.session = u.session and t.number = u.turn
    join sessions s on s.organization = t.organization and s.id = t.session
    where u.organization = sqlc.arg(organization)::uuid and s.member = any(sqlc.arg(members)::uuid[])
        and (not sqlc.arg(filtered)::boolean or t.project is not distinct from sqlc.narg(project)::bigint)
        and t.started >= (sqlc.arg(bounds)::timestamptz[])[1]
        and t.started < (sqlc.arg(bounds)::timestamptz[])[cardinality(sqlc.arg(bounds)::timestamptz[])]
    group by s.member, 2
)
select c.member, c.bin::integer as bin, c.turns, c.sessions, c.days,
    coalesce(u.input, 0)::bigint as input,
    coalesce(u.output, 0)::bigint as output,
    coalesce(u.cache_read, 0)::bigint as cache_read,
    coalesce(u.cache_write, 0)::bigint as cache_write,
    coalesce(u.cost, 0)::float8 as cost,
    c.interruptions,
    coalesce(c.subagents, 0)::bigint as subagents
from counted c
left join spent u on u.member = c.member and u.bin = c.bin
order by c.bin, c.member;

-- name: ProjectTotals :many
with picked as (
    select t.project, s.member,
        width_bucket(t.started, sqlc.arg(bounds)::timestamptz[]) as bin
    from turns t
    join sessions s on s.organization = t.organization and s.id = t.session
    where t.organization = sqlc.arg(organization)::uuid and s.member = any(sqlc.arg(members)::uuid[])
        and (not sqlc.arg(filtered)::boolean or t.project is not distinct from sqlc.narg(project)::bigint)
        and t.started >= (sqlc.arg(bounds)::timestamptz[])[1]
        and t.started < (sqlc.arg(bounds)::timestamptz[])[cardinality(sqlc.arg(bounds)::timestamptz[])]
),
counted as (
    select project, bin, count(*) as turns, count(distinct member) as users
    from picked
    group by project, bin
),
spent as (
    select t.project, width_bucket(t.started, sqlc.arg(bounds)::timestamptz[]) as bin,
        sum(u.input + u.output + u.cache_read + u.cache_write_5m + u.cache_write_1h) as tokens, sum(u.cost) as cost
    from usage u
    join turns t on t.organization = u.organization and t.session = u.session and t.number = u.turn
    join sessions s on s.organization = t.organization and s.id = t.session
    where u.organization = sqlc.arg(organization)::uuid and s.member = any(sqlc.arg(members)::uuid[])
        and (not sqlc.arg(filtered)::boolean or t.project is not distinct from sqlc.narg(project)::bigint)
        and t.started >= (sqlc.arg(bounds)::timestamptz[])[1]
        and t.started < (sqlc.arg(bounds)::timestamptz[])[cardinality(sqlc.arg(bounds)::timestamptz[])]
    group by t.project, 2
)
select c.project, c.bin::integer as bin, c.turns, c.users,
    coalesce(u.tokens, 0)::bigint as tokens,
    coalesce(u.cost, 0)::float8 as cost
from counted c
left join spent u on u.project is not distinct from c.project and u.bin = c.bin
order by c.bin, c.project;

-- name: LabelTotals :many
with picked as (
    select t.session, t.number, s.member,
        coalesce(l.key, '')::text as key, coalesce(t.labels ->> l.key, '')::text as value
    from turns t
    join sessions s on s.organization = t.organization and s.id = t.session
    left join lateral (
        select k.key from unnest(sqlc.arg(keys)::text[]) with ordinality as k (key, position)
        where t.labels ->> k.key <> ''
        order by k.position
        limit 1
    ) l on true
    where t.organization = sqlc.arg(organization)::uuid and s.member = any(sqlc.arg(members)::uuid[])
        and (not sqlc.arg(filtered)::boolean or t.project is not distinct from sqlc.narg(project)::bigint)
        and t.started >= sqlc.arg(since)::timestamptz and t.started < sqlc.arg(until)::timestamptz
),
counted as (
    select key, value, count(*) as turns, count(distinct member) as users
    from picked
    group by key, value
),
spent as (
    select p.key, p.value,
        sum(u.input + u.output + u.cache_read + u.cache_write_5m + u.cache_write_1h) as tokens, sum(u.cost) as cost
    from usage u
    join picked p on p.session = u.session and p.number = u.turn
    where u.organization = sqlc.arg(organization)::uuid
    group by p.key, p.value
)
select c.key, c.value, c.turns, c.users,
    coalesce(u.tokens, 0)::bigint as tokens,
    coalesce(u.cost, 0)::float8 as cost
from counted c
left join spent u on u.key = c.key and u.value = c.value;

-- name: Categories :many
select width_bucket(t.started, sqlc.arg(bounds)::timestamptz[])::integer as bin, c.category,
    count(*) as calls,
    count(*) filter (where not c.ok) as failures,
    count(c.duration) as timed,
    coalesce(percentile_cont(0.5) within group (order by c.duration), 0)::float8 as median,
    coalesce(percentile_cont(0.9) within group (order by c.duration), 0)::float8 as p90
from tools c
join turns t on t.organization = c.organization and t.session = c.session and t.number = c.turn
join sessions s on s.organization = t.organization and s.id = t.session
where t.organization = sqlc.arg(organization)::uuid and s.member = any(sqlc.arg(members)::uuid[])
    and (not sqlc.arg(filtered)::boolean or t.project is not distinct from sqlc.narg(project)::bigint)
    and t.started >= (sqlc.arg(bounds)::timestamptz[])[1]
    and t.started < (sqlc.arg(bounds)::timestamptz[])[cardinality(sqlc.arg(bounds)::timestamptz[])]
group by bin, c.category
order by bin, calls desc, c.category;

-- name: Models :many
select width_bucket(t.started, sqlc.arg(bounds)::timestamptz[])::integer as bin, u.model,
    sum(u.input + u.output + u.cache_read + u.cache_write_5m + u.cache_write_1h)::bigint as tokens,
    coalesce(sum(u.cost), 0)::float8 as cost,
    count(u.cost) as priced
from usage u
join turns t on t.organization = u.organization and t.session = u.session and t.number = u.turn
join sessions s on s.organization = t.organization and s.id = t.session
where t.organization = sqlc.arg(organization)::uuid and s.member = any(sqlc.arg(members)::uuid[])
    and (not sqlc.arg(filtered)::boolean or t.project is not distinct from sqlc.narg(project)::bigint)
    and t.started >= (sqlc.arg(bounds)::timestamptz[])[1]
    and t.started < (sqlc.arg(bounds)::timestamptz[])[cardinality(sqlc.arg(bounds)::timestamptz[])]
group by bin, u.model
order by bin, u.model;

-- name: Hours :many
select extract(isodow from t.started at time zone sqlc.arg(timezone)::text)::integer as weekday,
    extract(hour from t.started at time zone sqlc.arg(timezone)::text)::integer as hour,
    count(*) as turns
from turns t
join sessions s on s.organization = t.organization and s.id = t.session
where t.organization = sqlc.arg(organization)::uuid and s.member = any(sqlc.arg(members)::uuid[])
    and (not sqlc.arg(filtered)::boolean or t.project is not distinct from sqlc.narg(project)::bigint)
    and t.started >= sqlc.arg(since)::timestamptz and t.started < sqlc.arg(until)::timestamptz
group by weekday, hour;

-- name: Lengths :many
select count(*) as turns
from turns t
join sessions s on s.organization = t.organization and s.id = t.session
where t.organization = sqlc.arg(organization)::uuid and s.member = any(sqlc.arg(members)::uuid[])
    and (not sqlc.arg(filtered)::boolean or t.project is not distinct from sqlc.narg(project)::bigint)
    and t.started >= sqlc.arg(since)::timestamptz and t.started < sqlc.arg(until)::timestamptz
group by t.session;

-- name: Targets :many
select s.member, c.category, c.target, count(*) as calls
from tools c
join turns t on t.organization = c.organization and t.session = c.session and t.number = c.turn
join sessions s on s.organization = t.organization and s.id = t.session
where t.organization = sqlc.arg(organization)::uuid and s.member = any(sqlc.arg(members)::uuid[])
    and (not sqlc.arg(filtered)::boolean or t.project is not distinct from sqlc.narg(project)::bigint)
    and c.category in ('skill', 'mcp') and c.target is not null
    and t.started >= sqlc.arg(since)::timestamptz and t.started < sqlc.arg(until)::timestamptz
group by s.member, c.category, c.target;

-- name: Folders :many
select s.member, coalesce(t.labels ->> 'folder', '')::text as folder, count(*) as turns
from turns t
join sessions s on s.organization = t.organization and s.id = t.session
where t.organization = sqlc.arg(organization)::uuid and s.member = any(sqlc.arg(members)::uuid[])
    and (not sqlc.arg(filtered)::boolean or t.project is not distinct from sqlc.narg(project)::bigint)
    and t.started >= sqlc.arg(since)::timestamptz and t.started < sqlc.arg(until)::timestamptz
group by s.member, folder
order by turns desc, folder;

-- name: Efforts :many
select coalesce(t.model, '')::text as model, coalesce(t.effort::text, '')::text as effort, count(*) as turns,
    coalesce(sum(u.tokens), 0)::bigint as tokens,
    coalesce(sum(u.cost), 0)::float8 as cost
from turns t
join sessions s on s.organization = t.organization and s.id = t.session
left join lateral (
    select sum(input + output + cache_read + cache_write_5m + cache_write_1h) as tokens, sum(cost) as cost
    from usage
    where organization = t.organization and session = t.session and turn = t.number
) u on true
where t.organization = sqlc.arg(organization)::uuid and s.member = any(sqlc.arg(members)::uuid[])
    and (not sqlc.arg(filtered)::boolean or t.project is not distinct from sqlc.narg(project)::bigint)
    and t.started >= sqlc.arg(since)::timestamptz and t.started < sqlc.arg(until)::timestamptz
group by t.model, t.effort
order by t.model nulls last, t.effort nulls last;

-- name: Sources :many
select case when t.labels ->> 'runtime' = 'cloud' then 'cloud' else 'local' end::text as runtime,
    coalesce(t.labels ->> 'entrypoint', '')::text as entrypoint, coalesce(t.labels ->> 'origin', '')::text as origin,
    count(*) as turns, count(distinct s.member) as users,
    coalesce(sum(u.tokens), 0)::bigint as tokens,
    coalesce(sum(u.cost), 0)::float8 as cost
from turns t
join sessions s on s.organization = t.organization and s.id = t.session
left join lateral (
    select sum(input + output + cache_read + cache_write_5m + cache_write_1h) as tokens, sum(cost) as cost
    from usage
    where organization = t.organization and session = t.session and turn = t.number
) u on true
where t.organization = sqlc.arg(organization)::uuid and s.member = any(sqlc.arg(members)::uuid[])
    and (not sqlc.arg(filtered)::boolean or t.project is not distinct from sqlc.narg(project)::bigint)
    and t.started >= sqlc.arg(since)::timestamptz and t.started < sqlc.arg(until)::timestamptz
group by 1, 2, 3
order by turns desc, 1, 2, 3;

-- name: Spans :many
select s.member, min(t.started)::timestamptz as first, max(t.started)::timestamptz as last
from turns t
join sessions s on s.organization = t.organization and s.id = t.session
where t.organization = sqlc.arg(organization)::uuid and s.member = any(sqlc.arg(members)::uuid[])
    and (not sqlc.arg(filtered)::boolean or t.project is not distinct from sqlc.narg(project)::bigint)
group by s.member;

-- name: Issued :many
select member, created, revoked
from tokens
where organization = sqlc.arg(organization)::uuid and member = any(sqlc.arg(members)::uuid[]);

-- name: MemberSessions :many
select (t.started at time zone sqlc.arg(timezone)::text)::date as day, t.session, coalesce(s.labels ->> 'folder', '')::text as folder,
    case when s.labels ->> 'runtime' = 'cloud' then 'cloud' else 'local' end::text as runtime,
    min(t.started)::timestamptz as started,
    count(distinct t.number)::bigint as turns,
    coalesce(sum(u.input + u.output + u.cache_read + u.cache_write_5m + u.cache_write_1h), 0)::bigint as tokens,
    coalesce(sum(u.cost), 0)::float8 as cost
from sessions s
join turns t on t.organization = s.organization and t.session = s.id
left join usage u on u.organization = t.organization and u.session = t.session and u.turn = t.number
where s.organization = sqlc.arg(organization)::uuid and s.member = sqlc.arg(member)::uuid
    and (not sqlc.arg(filtered)::boolean or t.project is not distinct from sqlc.narg(project)::bigint)
    and t.started >= sqlc.arg(since)::timestamptz and t.started < sqlc.arg(until)::timestamptz
group by day, t.session, folder, runtime
order by day desc, min(t.started) desc, t.session;

-- name: Roster :many
select m.id, m.email, m.name, m.unit, u.path, m.account, m.status,
    exists (
        select 1 from tokens k where k.member = m.id and k.revoked is null
    ) as bound,
    exists (
        select 1 from tokens k
        where k.member = m.id and k.revoked is null and k.seen >= sqlc.arg(fresh)::timestamptz
    ) as fresh,
    exists (select 1 from silences x where x.member = m.id) as silent
from members m
left join units u on u.id = m.unit
where m.organization = sqlc.arg(organization)::uuid
    and (sqlc.arg(whole)::boolean or u.path <@ sqlc.arg(paths)::text[]::ltree[] or m.id = any(sqlc.arg(members)::uuid[]))
order by m.name, m.email;

-- name: Participants :many
select distinct s.member
from turns t
join sessions s on s.organization = t.organization and s.id = t.session
where t.organization = sqlc.arg(organization)::uuid and t.project = sqlc.arg(project)::bigint
    and t.started >= sqlc.arg(since)::timestamptz and t.started < sqlc.arg(until)::timestamptz;

-- name: Viewable :many
select m.id, m.email, m.name, m.unit, u.path
from members m
left join units u on u.id = m.unit
where m.organization = sqlc.arg(organization)::uuid
    and (sqlc.arg(whole)::boolean or u.path <@ sqlc.arg(paths)::text[]::ltree[] or m.id = any(sqlc.arg(members)::uuid[])
        or exists (
            select 1
            from turns t
            join sessions s on s.organization = t.organization and s.id = t.session
            join projects p on p.organization = t.organization and p.id = t.project
            left join units pu on pu.id = p.unit
            where s.organization = m.organization and s.member = m.id
                and (p.id = any(sqlc.arg(projects)::bigint[]) or pu.path <@ sqlc.arg(paths)::text[]::ltree[])
        ))
order by m.name, m.email;

-- name: Platform :one
select
    count(*) filter (where o.active) as active_organizations,
    count(*) as organizations,
    (select count(*) from members m join organizations x on x.id = m.organization where m.status = 'active' and x.active) as active_members,
    (select count(*) from members) as members,
    (select count(*) from members m join organizations x on x.id = m.organization
        where m.status = 'active' and x.active
            and exists (select 1 from tokens t where t.member = m.id and t.revoked is null)) as holders
from organizations o;

-- name: Consumption :many
with picked as (
    select t.organization, t.session, t.number, s.member,
        width_bucket(t.started, sqlc.arg(bounds)::timestamptz[]) as bin
    from turns t
    join sessions s on s.organization = t.organization and s.id = t.session
    where t.started >= (sqlc.arg(bounds)::timestamptz[])[1]
        and t.started < (sqlc.arg(bounds)::timestamptz[])[cardinality(sqlc.arg(bounds)::timestamptz[])]
),
spent as (
    select u.organization, u.session, u.turn,
        sum(u.input + u.output + u.cache_read + u.cache_write_5m + u.cache_write_1h) as tokens, sum(u.cost) as cost
    from usage u
    join picked p on p.organization = u.organization and p.session = u.session and p.number = u.turn
    group by u.organization, u.session, u.turn
)
select p.organization, p.bin::integer as bin,
    count(*) as turns,
    count(distinct p.member) as users,
    coalesce(sum(x.tokens), 0)::bigint as tokens,
    coalesce(sum(x.cost), 0)::float8 as cost
from picked p
left join spent x on x.organization = p.organization and x.session = p.session and x.turn = p.number
group by p.organization, p.bin
order by p.organization, p.bin;

-- name: Mix :many
select u.model,
    count(*) as turns,
    sum(u.input + u.output + u.cache_read + u.cache_write_5m + u.cache_write_1h)::bigint as tokens,
    coalesce(sum(u.cost), 0)::float8 as cost,
    count(*) filter (where u.cost is null and u.input + u.output + u.cache_read + u.cache_write_5m + u.cache_write_1h > 0) as unpriced
from usage u
join turns t on t.organization = u.organization and t.session = u.session and t.number = u.turn
where t.started >= sqlc.arg(since)::timestamptz and t.started < sqlc.arg(until)::timestamptz
group by u.model
order by tokens desc, u.model;
