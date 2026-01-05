-- +migrate Up

create table dirty_instances
(
    instance_id         text primary key,
    last_reconciled_version    int     not null,

    foreign key (instance_id) references instances(id) on delete cascade
);

-- +migrate Down
