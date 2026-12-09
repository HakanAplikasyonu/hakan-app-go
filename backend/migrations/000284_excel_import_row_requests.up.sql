-- #1053: an Excel row of a locked period waits in a change request. The row
-- keeps the request so rolling the import back closes it.
ALTER TABLE excel_import_rows ADD COLUMN change_request_uuid UUID NULL;
