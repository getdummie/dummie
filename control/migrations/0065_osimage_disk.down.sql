ALTER TABLE osimages DROP CONSTRAINT osimages_source_check;
ALTER TABLE osimages ADD CONSTRAINT osimages_source_check
    CHECK (source IN ('upload', 'oci'));
