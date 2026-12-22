-- A qcow2 disk that boots its own kernel, such as a nix-dummie-vm image.
ALTER TABLE osimages DROP CONSTRAINT osimages_source_check;
ALTER TABLE osimages ADD CONSTRAINT osimages_source_check
    CHECK (source IN ('upload', 'oci', 'disk'));
