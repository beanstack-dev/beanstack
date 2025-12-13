-- +migrate Up

create table instances
(
    id      text not null primary key,
    version int  not null,

    cpu_count int not null,
    ram_bytes bigint not null,
    disk_bytes bigint not null


);

-- +migrate Down

drop table instances;
