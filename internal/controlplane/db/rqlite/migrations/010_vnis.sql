-- +migrate Up

create table vnis
(
    id         text primary key,
    version    int  not null,

    vni        int  not null,
    network_id text,

    unique (vni),
    foreign key (network_id) references networks (id)
);

create trigger vnis_version_check
    before update
    on vnis
    for each row
    when new.version <> old.version + 1
begin
select raise(fail, 'optimistic lock failed: vnis(' || old.id || ') version mismatch');
end;

create trigger vnis_network_delete
    before delete
    on networks
begin
update vnis
set network_id = null,
    version    = version + 1
where network_id = old.id;
end;

-- +migrate Down
