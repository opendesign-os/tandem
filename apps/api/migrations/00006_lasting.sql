-- +goose Up
alter table keys drop constraint keys_check2;
