-- +migrate Up

create table network_adapters (
    id text not null primary key,
    version int not null,

    vm_id text null,
    microvm_id text null,
    container_id text null,
    network_id text not null,

    adapter_key text not null,

    mac_address text not null,

    fixed_addresses text not null,
    floating_addresses text not null,

    config_version int not null,

    constraint fk_network_adapters_vm_id foreign key (vm_id) references vms (id),
    constraint fk_network_adapters_microvm_id foreign key (microvm_id) references microvms (id),
    constraint fk_network_adapters_container_id foreign key (container_id) references containers (id),
    constraint fk_network_adapters_network_id foreign key (network_id) references networks (id),
    constraint uq_network_adapters_adapter_key unique (adapter_key),
    constraint uq_network_adapters_vm_id_network_id unique (vm_id, network_id)
);

-- +migrate StatementBegin
create trigger network_adapters_references_insert
    before insert
    on network_adapters
    for each row
begin
    select raise(abort, 'missing reference: fk_network_adapters_vm_id')
    where new.vm_id is not null and not exists (select 1 from vms where id = new.vm_id);
    select raise(abort, 'missing reference: fk_network_adapters_microvm_id')
    where new.microvm_id is not null and not exists (select 1 from microvms where id = new.microvm_id);
    select raise(abort, 'missing reference: fk_network_adapters_container_id')
    where new.container_id is not null and not exists (select 1 from containers where id = new.container_id);
    select raise(abort, 'missing reference: fk_network_adapters_network_id')
    where not exists (select 1 from networks where id = new.network_id);
end;
-- +migrate StatementEnd

-- +migrate StatementBegin
create trigger network_adapters_references_update
    before update of vm_id, microvm_id, container_id, network_id
    on network_adapters
    for each row
begin
    select raise(abort, 'missing reference: fk_network_adapters_vm_id')
    where new.vm_id is not null and not exists (select 1 from vms where id = new.vm_id);
    select raise(abort, 'missing reference: fk_network_adapters_microvm_id')
    where new.microvm_id is not null and not exists (select 1 from microvms where id = new.microvm_id);
    select raise(abort, 'missing reference: fk_network_adapters_container_id')
    where new.container_id is not null and not exists (select 1 from containers where id = new.container_id);
    select raise(abort, 'missing reference: fk_network_adapters_network_id')
    where not exists (select 1 from networks where id = new.network_id);
end;
-- +migrate StatementEnd


-- +migrate Down

drop trigger network_adapters_references_update;
drop trigger network_adapters_references_insert;
drop table network_adapters;