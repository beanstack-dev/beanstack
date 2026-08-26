-- +migrate Up

create table network_adapters (
    id text not null primary key,
    version int not null,

    vm_id text null,
    microvm_id text null,
    container_id text null,
    network_id text not null,

    adapter_name text not null,

    mac_address text not null,

    addresses text not null,

    foreign key (vm_id) references vms (id),
    foreign key (microvm_id) references microvms (id),
    foreign key (container_id) references containers (id),
    foreign key (network_id) references networks (id),
    unique (adapter_name),
    unique (vm_id, network_id)
);


-- +migrate Down

drop table network_adapters;