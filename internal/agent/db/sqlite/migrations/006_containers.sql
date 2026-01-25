-- +migrate Up

create table containers
(
    id      text not null primary key,
    version int  not null,

    cpu_quota_us int not null,
    cpu_period_us bigint not null,
    memory_limit_bytes bigint not null,

    readonly_root boolean not null,

    image_url text not null,
    image_hash text not null,

    network_order text not null,

    hostname text not null,

    user_uid int not null,
    user_gid int not null,

    process_args text not null,
    process_cwd text not null,
    process_env text not null,
    process_terminal boolean not null,
    process_capabilities text not null,

    state text not null
);

-- +migrate Down

drop table containers;
