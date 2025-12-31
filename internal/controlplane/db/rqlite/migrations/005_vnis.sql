-- +migrate Up

create table vnis
(
    id         text primary key,
    version    int     not null,

    vni        int,

    network_id text,

    unique (vni)
);

create trigger vnis_network_delete
    after delete
    on networks
begin
update vnis
set
    network_id = null
where network_id = old.id;
end;

create trigger vni_version_check
    before update
    on vnis
    for each row
    when new.version <> old.version + 1
begin
select raise(fail, 'optimistic lock failed: version mismatch');
end;

-- +migrate Down
