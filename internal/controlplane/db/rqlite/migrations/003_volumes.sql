-- +migrate Up

create table volumes
(
    id                   text primary key,
    version              int    not null,

    name text not null,

    serial               text   not null,

    attached_instance_id text   references instances (id) on delete set null,
    size_bytes           bigint not null,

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

-- +migrate Down
