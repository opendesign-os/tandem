-- +goose Up
alter table tokens add column account_uuid uuid;
create index tokens_account_uuid_index on tokens (organization, account_uuid) where account_uuid is not null and revoked is null;
