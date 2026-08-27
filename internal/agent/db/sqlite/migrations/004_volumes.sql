-- +migrate Up

create table volumes
(
    id          text not null primary key,
    version     int  not null,

    vm_id int  not null,

    serial      text not null,

    rbd_pool    text not null,
    rbd_name    text not null,

    foreign key (vm_id) references vms (id) deferrable initially deferred,
    unique (serial, vm_id)
);


-- +migrate Down

drop table volumes;