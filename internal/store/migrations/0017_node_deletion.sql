alter table nodes add column if not exists deleted_at timestamptz;
create index if not exists nodes_deleted_idx on nodes (deleted_at);
