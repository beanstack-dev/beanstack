-- +migrate Up

create trigger nodes_version_check
    before update on nodes
    for each row
    when new.version <> old.version + 1
begin
select raise(fail, 'optimistic lock failed: version mismatch');
end;

create trigger instances_version_check
    before update on instances
    for each row
    when new.version <> old.version + 1
begin
    select raise(fail, 'optimistic lock failed: version mismatch');
end;

-- +migrate Down