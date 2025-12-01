-- +migrate Up

create table cluster(
    id text primary key,
    ip text
);

-- +migrate Down
