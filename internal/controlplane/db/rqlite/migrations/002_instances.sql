-- +migrate Up

create table instances(
    id text primary key,
    version int not null,

    name text not null,

    node_id text not null,
    reservation_status text not null,

    image_url text not null,
    image_hash text not null,

    node_pool text not null,
    arch text not null,
    scheduling_group text not null,

    cpu_count int not null,
    ram_bytes bigint not null,
    disk_bytes bigint not null,

    readonly_disk boolean not null,

    network_order text not null,

    cloud_init_meta_data text not null,
    cloud_init_vendor_data text not null,
    cloud_init_user_data text not null,
    cloud_init_network_config text not null,

    foreign key (node_id) references nodes (id),
    unique (name)
);

create trigger instances_version_check
    before update on instances
    for each row
    when new.version <> old.version + 1
begin
select raise(fail, 'optimistic lock failed: version mismatch');
end;

-- +migrate Down
