-- +migrate Up

create table vnis
(
    id         text primary key,
    version    int     not null,

    vni        int,

    network_id text,
    -- TODO: add a timestamp here and a cronjob to clean up unconfirmed vnis after a while
    confirmed  boolean not null,

    unique (vni)
);

create trigger vnis_network_delete
    after delete
    on networks
begin
update vnis
set
    network_id = null,
    confirmed = false
where network_id = old.id;
end;

-- +migrate Down
