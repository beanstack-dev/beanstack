-- +migrate Up

create table instance_reconciliation_states
(
    instance_id         text primary key,
    last_reconciled_version    int     not null,

    constraint fk_instance_reconciliation_states_instance_id foreign key (instance_id) references instances (id) on delete cascade
);

create trigger instance_reconciliation_states_references_insert
    before insert
    on instance_reconciliation_states
    for each row
begin
    select raise(abort, 'missing reference: fk_instance_reconciliation_states_instance_id')
    where new.instance_id is not null and not exists (select 1 from instances where id = new.instance_id);
end;

create trigger instance_reconciliation_states_references_update
    before update of instance_id
    on instance_reconciliation_states
    for each row
begin
    select raise(abort, 'missing reference: fk_instance_reconciliation_states_instance_id')
    where new.instance_id is not null and not exists (select 1 from instances where id = new.instance_id);
end;

-- +migrate Down
