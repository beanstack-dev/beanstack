-- +migrate Up

create table container_uid_ranges
(
    id      text not null primary key,
    version int  not null,

    block int  not null,

    container_id text,

    constraint uq_container_uid_ranges_block unique (block),
    constraint fk_container_uid_ranges_container_id foreign key (container_id) references containers (id)
);

-- +migrate StatementBegin
create trigger container_uid_ranges_references_insert
    before insert
    on container_uid_ranges
    for each row
begin
    select raise(abort, 'missing reference: fk_container_uid_ranges_container_id')
    where new.container_id is not null and not exists (select 1 from containers where id = new.container_id);
end;
-- +migrate StatementEnd

-- +migrate StatementBegin
create trigger container_uid_ranges_references_update
    before update of container_id
    on container_uid_ranges
    for each row
begin
    select raise(abort, 'missing reference: fk_container_uid_ranges_container_id')
    where new.container_id is not null and not exists (select 1 from containers where id = new.container_id);
end;
-- +migrate StatementEnd

-- +migrate StatementBegin
create trigger container_uid_ranges_container_delete
before delete on containers
begin
update container_uid_ranges
set
    container_id = null
where container_id = old.id;
end;
-- +migrate StatementEnd

-- +migrate Down

drop trigger container_uid_ranges_references_update;
drop trigger container_uid_ranges_references_insert;
drop trigger container_uid_ranges_container_delete;
drop table container_uid_ranges;
