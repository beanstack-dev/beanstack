-- +migrate Up

create table images
(
    id          text primary key,
    version     int         not null,
    
    sha256      text unique not null,
    type        text        not null,
    size        int         not null,
    name        text unique null,
    description text        null
);

-- +migrate Down
