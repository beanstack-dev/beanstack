-- +migrate Up

create table network_adapters
(
    id         text primary key,
    version    int     not null,

    instance_id text,
    network_id text,

    mac_address    text,
    aliases        text not null,
    config_version int  not null,

    constraint fk_network_adapters_instance_id foreign key (instance_id) references instances (id),
    constraint fk_network_adapters_network_id foreign key (network_id) references networks (id)
);

create trigger network_adapters_references_insert
    before insert
    on network_adapters
    for each row
begin
    select raise(abort, 'missing reference: fk_network_adapters_instance_id')
    where new.instance_id is not null and not exists (select 1 from instances where id = new.instance_id);
    select raise(abort, 'missing reference: fk_network_adapters_network_id')
    where new.network_id is not null and not exists (select 1 from networks where id = new.network_id);
end;

create trigger network_adapters_references_update
    before update of instance_id, network_id
    on network_adapters
    for each row
begin
    select raise(abort, 'missing reference: fk_network_adapters_instance_id')
    where new.instance_id is not null and not exists (select 1 from instances where id = new.instance_id);
    select raise(abort, 'missing reference: fk_network_adapters_network_id')
    where new.network_id is not null and not exists (select 1 from networks where id = new.network_id);
end;


create trigger network_adapters_version_check
    before update
    on network_adapters
    for each row
    when new.version <> old.version + 1
begin
select raise(fail, 'optimistic lock failed: network_adapters(' || old.id || ') version mismatch');
end;

-- +migrate Down
