-- +migrate Up

create table nodes (
    id text primary key,
    version int not null,

    machine_id text not null,
    certificate_fingerprint text not null,
    address text not null,
    mgmt_port int not null,
    health_port int not null,

    node_pool text not null,
    arch text not null,

    cpu_count int not null,
    ram_bytes bigint not null,
    disk_bytes bigint not null,

    cpu_count_reserved int not null default 0,
    ram_bytes_reserved bigint not null default 0,
    disk_bytes_reserved bigint not null default 0,

    constraint uq_nodes_machine_id unique (machine_id),
    constraint uq_nodes_address unique (address)
);

create trigger nodes_version_check
    before update on nodes
    for each row
    when new.version <> old.version + 1
begin
select raise(fail, 'optimistic lock failed: nodes(' || old.id || ') version mismatch');
end;

-- +migrate Down
