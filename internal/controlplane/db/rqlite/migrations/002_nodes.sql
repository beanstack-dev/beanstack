-- +migrate Up

create table nodes (
    id integer primary key check(id = 1)
);

-- +migrate Down
