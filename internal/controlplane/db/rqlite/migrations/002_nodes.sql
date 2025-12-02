-- +migrate Up

create table nodes (
    id text primary key,

    machine_id text not null unique,
    address text not null unique,
    node_pool text not null,
    arch text not null,

    cpu_count int not null,
    ram_bytes bigint not null,
    disk_bytes bigint not null
);

-- +migrate Down
