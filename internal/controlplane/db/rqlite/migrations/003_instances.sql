-- +migrate Up

alter table nodes add column cpu_count_reserved int;
alter table nodes add column ram_bytes_reserved bigint;
alter table nodes add column disk_bytes_reserved bigint;

create table instances(
    id text primary key,
    reservation_status text not null,

    node_pool text not null,
    arch text not null,
    scheduling_group text not null,

    cpu_count int not null,
    ram_bytes bigint not null,
    disk_bytes bigint not null
);

-- +migrate Down
