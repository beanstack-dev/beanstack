-- +migrate Up

create table volumes
(
    id           text primary key,
    version      int    not null,

    name         text   not null,
    serial       text   not null,

    pool_id      text   not null,
    node_id      text   null,

    size_bytes   bigint not null,
    content      text   not null,

    status       text   not null,
    status_error text   null,

    attached_instance_id text null,
    destination          text null,

    constraint fk_volumes_pool_id foreign key (pool_id) references pools (id),
    constraint fk_volumes_node_id foreign key (node_id) references nodes (id),
    constraint fk_volumes_attached_instance_id foreign key (attached_instance_id) references instances (id),

    constraint uq_volumes_name unique (name)
);

create trigger volumes_references_insert
    before insert
    on volumes
    for each row
begin
    select raise(abort, 'missing reference: fk_volumes_pool_id')
    where new.pool_id is not null and not exists (select 1 from pools where id = new.pool_id);
    select raise(abort, 'missing reference: fk_volumes_node_id')
    where new.node_id is not null and not exists (select 1 from nodes where id = new.node_id);
    select raise(abort, 'missing reference: fk_volumes_attached_instance_id')
    where new.attached_instance_id is not null and not exists (select 1 from instances where id = new.attached_instance_id);
end;

create trigger volumes_references_update
    before update of pool_id, node_id, attached_instance_id
    on volumes
    for each row
begin
    select raise(abort, 'missing reference: fk_volumes_pool_id')
    where new.pool_id is not null and not exists (select 1 from pools where id = new.pool_id);
    select raise(abort, 'missing reference: fk_volumes_node_id')
    where new.node_id is not null and not exists (select 1 from nodes where id = new.node_id);
    select raise(abort, 'missing reference: fk_volumes_attached_instance_id')
    where new.attached_instance_id is not null and not exists (select 1 from instances where id = new.attached_instance_id);
end;

create trigger volumes_version_check
    before update
    on volumes
    for each row
    when new.version <> old.version + 1
begin
    select raise(fail, 'optimistic lock failed: volumes(' || old.id || ') version mismatch');
end;

create trigger volumes_detach_on_instance_delete
    before delete
    on instances
    for each row
begin
    update volumes
    set attached_instance_id = null,
        destination          = null,
        version              = version + 1
    where attached_instance_id = old.id;
end;

-- +migrate Down
