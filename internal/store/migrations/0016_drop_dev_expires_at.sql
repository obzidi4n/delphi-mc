-- Clones persist until explicitly deleted; expiry is no longer enforced.

alter table servers drop column if exists dev_expires_at;
