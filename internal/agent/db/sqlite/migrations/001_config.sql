-- +migrate Up

create table config(
    id text not null primary key,
    version int not null,
    controlplane_address text not null,
    vxlan_port int not null,
    vxlan_source_addr string not null
);

-- +migrate Down

drop table config;
