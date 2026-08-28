-- +migrate Up

create table microvms
(
    id      text not null primary key,
    version int  not null,

    cpu_count int not null,
    ram_bytes bigint not null,
    disk_bytes bigint not null,

    readonly_disk boolean not null,

    image text not null,

    network_order text not null,

    kernel text not null,

    init_mode text not null,

    state text not null,

    placement_status text not null,
    placement_error text null,

    serial_number text not null
);

-- +migrate Down

drop table microvms;
