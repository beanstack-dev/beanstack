-- +migrate Up

alter table nodes add column cpu_count_reserved int not null default 0;
alter table nodes add column ram_bytes_reserved bigint not null default 0;
alter table nodes add column disk_bytes_reserved bigint not null default 0;

create table instances(
    id text primary key,
    version int not null,

    node_id text not null,
    reservation_status text not null,

    node_pool text not null,
    arch text not null,
    scheduling_group text not null,

    cpu_count int not null,
    ram_bytes bigint not null,
    disk_bytes bigint not null,

    network_order text not null,

    foreign key (node_id) references nodes (id)
);

create trigger instances_version_check
    before update on instances
    for each row
    when new.version <> old.version + 1
begin
select raise(fail, 'optimistic lock failed: version mismatch');
end;

-- +migrate Down
