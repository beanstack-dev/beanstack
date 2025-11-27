-- +migrate Up

create table instances (
    id text primary key
);

-- +migrate Down
