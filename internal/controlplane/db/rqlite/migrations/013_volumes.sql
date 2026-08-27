-- +migrate Up

create table volumes
(
    id           text primary key,
    version      int    not null,

    name         text   not null,
    serial       text   not null,

    pool_id      text   not null references pools (id),
    node_id      text   null references nodes (id),

    size_bytes   bigint not null,
    content      text   not null,

    status       text   not null,
    status_error text   null,

    attached_instance_id text null references instances (id),
    destination          text null,

    unique (name)
);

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
