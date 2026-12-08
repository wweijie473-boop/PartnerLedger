CREATE TABLE pl_retail_storefronts (
    manufacturer_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
    draft JSON NOT NULL,
    live JSON NULL,
    FOREIGN KEY (manufacturer_id) REFERENCES pl_organizations(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
