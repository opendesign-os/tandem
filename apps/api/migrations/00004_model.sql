-- +goose Up
alter table turns add column model text;
