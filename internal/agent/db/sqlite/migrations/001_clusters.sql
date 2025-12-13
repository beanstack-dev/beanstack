-- +migrate Up

create table clusters(
    id text not null primary key,
    version int not null,
    address text not null
);

-- +migrate Down

drop table clusters;
