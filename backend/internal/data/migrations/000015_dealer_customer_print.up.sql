CREATE TABLE pl_dealer_print_seals (
    organization_id BIGINT UNSIGNED NOT NULL,
    image MEDIUMBLOB NULL,
    consultant_can_stamp BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at DATETIME(6) NOT NULL,
    PRIMARY KEY (organization_id),
    FOREIGN KEY (organization_id) REFERENCES pl_organizations(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE pl_dealer_customer_prints (
    organization_id BIGINT UNSIGNED NOT NULL,
    request_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    created_by BIGINT UNSIGNED NOT NULL,
    created_at DATETIME(6) NOT NULL,
    seal_digest CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    payload_digest CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    selection JSON NOT NULL,
    PRIMARY KEY (organization_id, request_id),
    INDEX idx_dealer_customer_prints_recent (organization_id, created_at DESC, request_id DESC),
    FOREIGN KEY (organization_id) REFERENCES pl_organizations(id),
    FOREIGN KEY (created_by) REFERENCES pl_users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
