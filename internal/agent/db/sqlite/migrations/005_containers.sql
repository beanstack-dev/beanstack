-- +migrate Up

create table containers
(
    id      text not null primary key,
    version int  not null,

    cpu_quota_us int not null,
    cpu_period_us bigint not null,
    memory_limit_bytes bigint not null,

    readonly_root boolean not null,

    image text not null,
    image_metadata text not null,

    network_order text not null,

    hostname text not null,

    user_json text,
    process_json text,

    state text not null,

    placement_status text not null,
    placement_error text null,

    serial_number text not null
);

-- +migrate Down

drop table containers;
