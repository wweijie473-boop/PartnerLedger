CREATE TABLE pl_retail_partnerships (
    manufacturer_id BIGINT UNSIGNED NOT NULL,
    reseller_id BIGINT UNSIGNED NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (manufacturer_id, reseller_id),
    INDEX pl_retail_partnerships_reseller (reseller_id, manufacturer_id),
    FOREIGN KEY (manufacturer_id) REFERENCES pl_organizations(id),
    FOREIGN KEY (reseller_id) REFERENCES pl_organizations(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
