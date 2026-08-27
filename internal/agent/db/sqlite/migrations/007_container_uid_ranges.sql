-- +migrate Up

create table container_uid_ranges
(
    id      text not null primary key,
    version int  not null,

    block int  not null,

    container_id text,

    unique (block),
    foreign key (container_id) references containers (id) deferrable initially deferred
);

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

drop trigger container_uid_ranges_container_delete;
drop table container_uid_ranges;
