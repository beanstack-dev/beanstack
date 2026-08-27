-- +migrate Up

create table pools
(
    id      text primary key,
    version int  not null,

    name    text not null,

    driver  text not null,
    details text not null,

    unique (name)
);

create trigger pool_version_check
    before update
    on pools
    for each row
    when new.version <> old.version + 1
begin
select raise(fail, 'optimistic lock failed: pools(' || old.id || ') version mismatch');
end;

-- +migrate Down
