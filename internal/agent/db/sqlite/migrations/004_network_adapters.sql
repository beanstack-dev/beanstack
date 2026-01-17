-- +migrate Up

create table network_adapters (
    id text not null primary key,
    version int not null,

    vm_id int not null,
    network_id int not null,

    adapter_name text not null,

    mac_address text not null,

    foreign key (vm_id) references vms (id),
    foreign key (network_id) references networks (id),
    unique (adapter_name),
    unique (vm_id, network_id)
);


-- +migrate Down

drop table network_adapters;