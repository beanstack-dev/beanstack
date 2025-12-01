-- +migrate Up

create table clusters(
    id text primary key,
    version int,
    address text
);

-- +migrate Down
