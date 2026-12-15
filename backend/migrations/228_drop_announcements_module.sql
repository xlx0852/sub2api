-- Announcements module is fully retired: admin/user handlers, service, repos,
-- ent schemas and frontend UI were removed. Drop the storage tables now that no
-- code path references them.
DROP TABLE IF EXISTS announcement_reads;
DROP TABLE IF EXISTS announcements;
