CREATE TABLE pl_manufacturer_media (
    id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY,
    manufacturer_id BIGINT UNSIGNED NOT NULL,
    content_type VARCHAR(32) NOT NULL,
    bytes BIGINT UNSIGNED NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    INDEX pl_manufacturer_media_owner (manufacturer_id),
    FOREIGN KEY (manufacturer_id) REFERENCES pl_organizations(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

ALTER TABLE pl_products ADD COLUMN media JSON NULL;
