-- Reading library: a material can now carry an uploaded file (a PDF stored in Backblaze B2).
-- Forward migration only: reading_materials and its constraints are untouched.
-- Rename this file to the next number in your migrations folder.

ALTER TABLE reading_materials
    ADD COLUMN file_key     text,
    ADD COLUMN file_name    text,
    ADD COLUMN file_size    bigint,
    ADD COLUMN content_type text,
    ADD CONSTRAINT reading_materials_file_consistent CHECK (
           (file_key IS NULL AND file_name IS NULL AND file_size IS NULL AND content_type IS NULL)
        OR (file_key IS NOT NULL AND file_name IS NOT NULL AND file_size BETWEEN 1 AND 52428800 AND content_type IS NOT NULL)
    ),
    ADD CONSTRAINT reading_materials_file_key_len  CHECK (file_key  IS NULL OR char_length(file_key)  <= 300),
    ADD CONSTRAINT reading_materials_file_name_len CHECK (file_name IS NULL OR char_length(file_name) <= 255);

CREATE UNIQUE INDEX reading_materials_file_key_uidx ON reading_materials (file_key) WHERE file_key IS NOT NULL;
CREATE INDEX reading_materials_files_idx
    ON reading_materials (group_id, created_at DESC)
    WHERE archived_at IS NULL AND file_key IS NOT NULL;
