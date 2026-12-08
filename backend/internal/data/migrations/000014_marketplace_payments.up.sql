ALTER TABLE pl_products
    ADD COLUMN category VARCHAR(80) NOT NULL DEFAULT '',
    ADD COLUMN license_term VARCHAR(120) NOT NULL DEFAULT '',
    ADD COLUMN support VARCHAR(1000) NOT NULL DEFAULT '';

ALTER TABLE pl_channel_projects
    ADD COLUMN preferred_product_id BIGINT UNSIGNED NULL,
    ADD COLUMN preferred_product_name VARCHAR(150) NOT NULL DEFAULT '',
    ADD CONSTRAINT pl_project_preferred_product FOREIGN KEY (preferred_product_id) REFERENCES pl_products(id);

ALTER TABLE pl_retail_orders
    MODIFY COLUMN reseller_id BIGINT UNSIGNED NULL,
    MODIFY COLUMN source ENUM('promotion','assisted','direct') NOT NULL;

CREATE TABLE pl_channel_order_payments (
    order_id BIGINT UNSIGNED NOT NULL,
    leg ENUM('customer','channel') NOT NULL,
    reference VARCHAR(100) COLLATE utf8mb4_bin NOT NULL,
    submitted_by BIGINT UNSIGNED NOT NULL,
    submitted_at DATETIME(6) NOT NULL,
    received_by BIGINT UNSIGNED NULL,
    received_at DATETIME(6) NULL,
    PRIMARY KEY (order_id, leg),
    FOREIGN KEY (order_id) REFERENCES pl_channel_orders(id),
    FOREIGN KEY (submitted_by) REFERENCES pl_users(id),
    FOREIGN KEY (received_by) REFERENCES pl_users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
