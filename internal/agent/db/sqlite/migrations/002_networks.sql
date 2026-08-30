-- +migrate Up

create table networks (
    id text not null primary key,
    version int not null,

    kind text not null,
    details text not null,

    nat_enabled boolean not null,
    subnet text not null,

    ipam_mode text not null,

    dns_mode text not null,
    dns_nameservers text not null,

    config_version int not null
);


-- +migrate Down

drop table networks;