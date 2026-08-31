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

    foreign key (vm_id) references vms (id) deferrable initially deferred,
    foreign key (microvm_id) references microvms (id) deferrable initially deferred,
    foreign key (container_id) references containers (id) deferrable initially deferred,
    foreign key (network_id) references networks (id) deferrable initially deferred,
    unique (adapter_key),
    unique (vm_id, network_id)
);


-- +migrate Down

drop table network_adapters;