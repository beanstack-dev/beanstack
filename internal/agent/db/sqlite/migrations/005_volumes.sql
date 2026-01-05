-- +migrate Up

create table volumes
(
    id          text not null primary key,
    version     int  not null,

    instance_id int  not null,

    serial      text not null,

    rbd_pool    text not null,
    rbd_name    text not null,

    foreign key (instance_id) references instances (id),
    unique (serial, instance_id)
);


-- +migrate Down

drop table volumes;