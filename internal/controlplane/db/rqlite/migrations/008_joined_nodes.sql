-- +migrate Up

create table joined_nodes
(
    id                      text primary key
);

-- +migrate Down
