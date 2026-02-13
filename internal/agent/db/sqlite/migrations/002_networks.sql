-- +migrate Up

create table networks (
    id text not null primary key,
    version int not null,

    vni int not null,

    bridge_name text not null,
    vxlan_adapter_name text not null
);


-- +migrate Down

drop table networks;