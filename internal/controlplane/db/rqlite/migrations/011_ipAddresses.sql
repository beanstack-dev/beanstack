-- +migrate Up

create table ip_addresses
(
    id                 text primary key,
    version            int  not null,

    network_id         text not null,
    network_adapter_id text,

    address            text not null,

    unique (network_id, address),
    foreign key (network_id) references networks (id),
    foreign key (network_adapter_id) references network_adapters (id)
);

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
set network_adapter_id = null,
    version            = version + 1
where network_adapter_id = old.id;
end;

create trigger ip_addresses_network_delete
    before delete
    on networks
begin
delete
from ip_addresses
where network_id = old.id;
end;

-- +migrate Down
