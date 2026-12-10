-- name: CreateTurn :execrows
insert into turns (organization, session, number, started, interrupted, subagents, effort, model, labels, project, token)
values (
    sqlc.arg(organization)::uuid, sqlc.arg(session), sqlc.arg(number), sqlc.arg(started)::timestamptz,
    sqlc.arg(interrupted), sqlc.arg(subagents), nullif(sqlc.arg(effort)::text, '')::effort, nullif(sqlc.arg(model)::text, ''), sqlc.arg(labels)::jsonb,
    attribute(sqlc.arg(organization)::uuid, sqlc.arg(labels)::jsonb, sqlc.arg(started)::timestamptz), sqlc.narg(token)
)
on conflict (organization, session, number) do nothing;

-- name: CreateUsage :exec
insert into usage (organization, session, turn, model, input, output, cache_read, cache_write_5m, cache_write_1h, cost)
select sqlc.arg(organization)::uuid, x.session, x.turn, x.model, x.input, x.output, x.cache_read, x.cache_write_5m, x.cache_write_1h, nullif(x.cost, -1)
from (
    select unnest(sqlc.arg(sessions)::text[]) as session,
        unnest(sqlc.arg(turns)::integer[]) as turn,
        unnest(sqlc.arg(models)::text[]) as model,
        unnest(sqlc.arg(costs)::float8[]) as cost,
        unnest(sqlc.arg(inputs)::bigint[]) as input,
        unnest(sqlc.arg(outputs)::bigint[]) as output,
        unnest(sqlc.arg(cache_reads)::bigint[]) as cache_read,
        unnest(sqlc.arg(cache_writes_5m)::bigint[]) as cache_write_5m,
        unnest(sqlc.arg(cache_writes_1h)::bigint[]) as cache_write_1h
) as x;

-- name: CreateTools :exec
insert into tools (organization, session, turn, number, category, name, target, ok, duration)
select sqlc.arg(organization)::uuid, x.session, x.turn, x.number, x.category::category, x.name, nullif(x.target, ''), x.ok, nullif(x.duration, -1)
from (
    select unnest(sqlc.arg(sessions)::text[]) as session,
        unnest(sqlc.arg(turns)::integer[]) as turn,
        unnest(sqlc.arg(numbers)::integer[]) as number,
        unnest(sqlc.arg(categories)::text[]) as category,
        unnest(sqlc.arg(names)::text[]) as name,
        unnest(sqlc.arg(targets)::text[]) as target,
        unnest(sqlc.arg(oks)::boolean[]) as ok,
        unnest(sqlc.arg(durations)::integer[]) as duration
) as x;

-- name: Attributions :many
select t.session, t.number, t.project, u.path
from turns t
join sessions s on s.organization = t.organization and s.id = t.session
left join projects p on p.organization = t.organization and p.id = t.project
left join units u on u.id = p.unit
where t.organization = sqlc.arg(organization)::uuid and s.member = sqlc.arg(member)::uuid
    and (sqlc.narg(session)::text is null or t.session = sqlc.narg(session)::text)
    and t.started >= sqlc.arg(since)::timestamptz;

-- name: DeleteTurns :execrows
delete from turns t
using sessions s
where s.organization = sqlc.arg(organization) and s.member = sqlc.arg(member)
    and (sqlc.narg(session)::text is null or s.id = sqlc.narg(session)::text)
    and t.organization = s.organization and t.session = s.id;

-- name: PurgeTurns :execrows
delete from turns where started < sqlc.arg(before)::timestamptz;
