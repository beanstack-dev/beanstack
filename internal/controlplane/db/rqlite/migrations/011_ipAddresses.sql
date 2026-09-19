-- +migrate Up

create table ip_addresses
(
    id                 text primary key,
    version            int  not null,

    kind               text not null,
    name               text,

    network_id                 text,
    network_adapter_id         text,
    desired_network_adapter_id text,

    address            text not null,

    status_error       text,

    constraint uq_ip_addresses_network_id_address unique (network_id, address),
    constraint uq_ip_addresses_name unique (name),
    constraint fk_ip_addresses_network_id foreign key (network_id) references networks (id),
    constraint fk_ip_addresses_network_adapter_id foreign key (network_adapter_id) references network_adapters (id),
    constraint fk_ip_addresses_desired_network_adapter_id foreign key (desired_network_adapter_id) references network_adapters (id)
);

create trigger ip_addresses_references_insert
    before insert
    on ip_addresses
    for each row
begin
    select raise(abort, 'missing reference: fk_ip_addresses_network_id')
    where new.network_id is not null and not exists (select 1 from networks where id = new.network_id);
    select raise(abort, 'missing reference: fk_ip_addresses_network_adapter_id')
    where new.network_adapter_id is not null and not exists (select 1 from network_adapters where id = new.network_adapter_id);
    select raise(abort, 'missing reference: fk_ip_addresses_desired_network_adapter_id')
    where new.desired_network_adapter_id is not null and not exists (select 1 from network_adapters where id = new.desired_network_adapter_id);
end;

create trigger ip_addresses_references_update
    before update of network_id, network_adapter_id, desired_network_adapter_id
    on ip_addresses
    for each row
begin
    select raise(abort, 'missing reference: fk_ip_addresses_network_id')
    where new.network_id is not null and not exists (select 1 from networks where id = new.network_id);
    select raise(abort, 'missing reference: fk_ip_addresses_network_adapter_id')
    where new.network_adapter_id is not null and not exists (select 1 from network_adapters where id = new.network_adapter_id);
    select raise(abort, 'missing reference: fk_ip_addresses_desired_network_adapter_id')
    where new.desired_network_adapter_id is not null and not exists (select 1 from network_adapters where id = new.desired_network_adapter_id);
end;

create unique index uq_ip_addresses_address
    on ip_addresses (address)
    where network_id is null;

create trigger ip_addresses_version_check
    before update
    on ip_addresses
    for each row
    when new.version <> old.version + 1
begin
select raise(fail, 'optimistic lock failed: ip_addresses(' || old.id || ') version mismatch');
end;

create trigger ip_addresses_network_adapter_delete
    before delete
    on network_adapters
begin
update ip_addresses
set network_adapter_id         = case when network_adapter_id = old.id then null else network_adapter_id end,
    desired_network_adapter_id = case when desired_network_adapter_id = old.id then null else desired_network_adapter_id end,
    version                    = version + 1
where network_adapter_id = old.id
   or desired_network_adapter_id = old.id;
end;

create trigger ip_addresses_network_delete
    before delete
    on networks
begin
delete
from ip_addresses
where network_id = old.id
  and kind = 'fixed';
end;

-- +migrate Down
