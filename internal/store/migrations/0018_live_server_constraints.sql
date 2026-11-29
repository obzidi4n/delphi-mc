-- A deleted server keeps its row for the seven-day purge window. Its name and
-- port are free for reuse immediately; uniqueness applies to live rows only.
alter table servers drop constraint if exists servers_node_id_port_key;
alter table servers drop constraint if exists servers_node_id_name_key;
create unique index if not exists servers_node_id_port_live_key
    on servers (node_id, port) where deleted_at is null;
create unique index if not exists servers_node_id_name_live_key
    on servers (node_id, name) where deleted_at is null;
