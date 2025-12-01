-- +migrate Up

create table cluster(
    id text primary key,
    address text
);

-- +migrate Down
