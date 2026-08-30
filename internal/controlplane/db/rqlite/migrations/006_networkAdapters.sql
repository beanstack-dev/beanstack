-- +migrate Up

create table network_adapters
(
    id         text primary key,
    version    int     not null,

    instance_id text,
    network_id text,

    mac_address    text,
    aliases        text not null,
    config_version int  not null,

    foreign key (instance_id) references instances (id),
    foreign key (network_id) references networks (id)
);


create trigger network_adapters_version_check
    before update
    on network_adapters
    for each row
    when new.version <> old.version + 1
begin
select raise(fail, 'optimistic lock failed: network_adapters(' || old.id || ') version mismatch');
end;

-- +migrate Down
