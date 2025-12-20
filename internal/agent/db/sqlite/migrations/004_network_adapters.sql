-- +migrate Up

create table network_adapters (
    id text not null primary key,
    version int not null,

    instance_id int not null,
    network_id int not null,

    adapter_name text not null,

    mac_address text not null,

    foreign key (instance_id) references instances (id),
    foreign key (network_id) references networks (id),
    unique (adapter_name),
    unique (instance_id, network_id)
);


-- +migrate Down

drop table network_adapters;