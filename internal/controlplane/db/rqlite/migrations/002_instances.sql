-- +migrate Up

create table instances(
    id text primary key,
    version int not null,

    kind text not null,

    name text not null,

    desired_state text not null,
    current_state text not null,

    node_id text not null,
    reservation_status text not null,
    reservation_error text null,

    image_id text null,

    node_pool text not null,
    arch text not null,
    scheduling_group text not null,

    cpu_count int not null,
    ram_bytes bigint not null,
    disk_bytes bigint not null,

    readonly_disk boolean not null,

    network_order text not null,

    details text not null,

    serial_number text not null,

    constraint fk_instances_node_id foreign key (node_id) references nodes (id),
    constraint fk_instances_image_id foreign key (image_id) references images (id) on delete set null,
    constraint uq_instances_name unique (name)
);

create trigger instances_references_insert
    before insert
    on instances
    for each row
begin
    select raise(abort, 'missing reference: fk_instances_node_id')
    where new.node_id is not null and not exists (select 1 from nodes where id = new.node_id);
    select raise(abort, 'missing reference: fk_instances_image_id')
    where new.image_id is not null and not exists (select 1 from images where id = new.image_id);
end;

create trigger instances_references_update
    before update of node_id, image_id
    on instances
    for each row
begin
    select raise(abort, 'missing reference: fk_instances_node_id')
    where new.node_id is not null and not exists (select 1 from nodes where id = new.node_id);
    select raise(abort, 'missing reference: fk_instances_image_id')
    where new.image_id is not null and not exists (select 1 from images where id = new.image_id);
end;

create trigger instances_version_check
    before update on instances
    for each row
    when new.version <> old.version + 1
begin
select raise(fail, 'optimistic lock failed: instances(' || old.id || ') version mismatch');
end;

-- +migrate Down
