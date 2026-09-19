-- +migrate Up

create table vnis
(
    id         text primary key,
    version    int  not null,

    vni        int  not null,
    network_id text,

    constraint uq_vnis_vni unique (vni),
    constraint fk_vnis_network_id foreign key (network_id) references networks (id)
);

create trigger vnis_references_insert
    before insert
    on vnis
    for each row
begin
    select raise(abort, 'missing reference: fk_vnis_network_id')
    where new.network_id is not null and not exists (select 1 from networks where id = new.network_id);
end;

create trigger vnis_references_update
    before update of network_id
    on vnis
    for each row
begin
    select raise(abort, 'missing reference: fk_vnis_network_id')
    where new.network_id is not null and not exists (select 1 from networks where id = new.network_id);
end;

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
