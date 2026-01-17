-- +migrate Up

create table instance_reconciliation_states
(
    instance_id         text primary key,
    last_reconciled_version    int     not null,

    foreign key (instance_id) references instances(id) on delete cascade
);

-- +migrate Down
