-- +migrate Up

create table networks
(
    id                   text primary key,
    version              int    not null,

    vni                  int    not null,

    unique (vni)
);

create trigger network_version_check
    before update
    on networks
    for each row
    when new.version <> old.version + 1
begin
select raise(fail, 'optimistic lock failed: version mismatch');
end;

-- +migrate Down
