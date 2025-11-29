-- +migrate Up

create table leader_lock (
    id integer primary key check(id = 1),
    owner text,
    expires_utc text
);

insert into leader_lock (id, owner, expires_utc) values (1, null, null);

-- +migrate Down
