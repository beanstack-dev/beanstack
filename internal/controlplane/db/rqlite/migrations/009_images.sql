-- +migrate Up

create table images
(
    id          text primary key,
    version     int  not null,

    sha256      text not null,
    arch        text not null,
    type        text not null,
    size        int  not null,
    name        text null,
    description text null,
    metadata    text null,
    
    unique (type, name)
);

-- +migrate Down
