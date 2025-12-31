-- +migrate Up

create table vnis
(
    id         text primary key,
    version    int     not null,

    vni        int,

    network_id text    references networks (id) on delete set null,
    -- TODO: add a timestamp here and a cronjob to clean up unconfirmed vnis after a while
    confirmed  boolean not null default false,

    unique (vni)
);

-- +migrate Down
