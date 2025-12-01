-- +migrate Up

create table clusters(
    id text primary key,
    address text
);

-- +migrate Down
