-- +migrate Up

create table nodes (
    id text primary key
);

-- +migrate Down
