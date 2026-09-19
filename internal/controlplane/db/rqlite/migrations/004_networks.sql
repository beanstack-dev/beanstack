-- +migrate Up

create table networks
(
    id                   text primary key,
    version              int    not null,

    name                 text   not null,

    kind                 text    not null,
    details              text    not null,

    nat_enabled          boolean not null,
    subnet               text    not null,

    ipam_mode            text    not null,

    dns_mode             text    not null,
    dns_nameservers      text    not null,

    status               text    not null,
    status_error         text,

    node_id              text,

    constraint fk_networks_node_id foreign key (node_id) references nodes (id),

    constraint uq_networks_name unique (name)
);

create trigger networks_references_insert
    before insert
    on networks
    for each row
begin
    select raise(abort, 'missing reference: fk_networks_node_id')
    where new.node_id is not null and not exists (select 1 from nodes where id = new.node_id);
end;

create trigger networks_references_update
    before update of node_id
    on networks
    for each row
begin
    select raise(abort, 'missing reference: fk_networks_node_id')
    where new.node_id is not null and not exists (select 1 from nodes where id = new.node_id);
end;

create trigger networks_version_check
    before update
    on networks
    for each row
    when new.version <> old.version + 1
begin
select raise(fail, 'optimistic lock failed: networks(' || old.id || ') version mismatch');
end;

-- +migrate Down
