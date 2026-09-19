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
    init_mode   text not null,
    
    constraint uq_images_type_name unique (type, name)
);

create trigger images_version_check
    before update
    on images
    for each row
    when new.version <> old.version + 1
begin
select raise(fail, 'optimistic lock failed: images(' || old.id || ') version mismatch');
end;

-- +migrate Down
