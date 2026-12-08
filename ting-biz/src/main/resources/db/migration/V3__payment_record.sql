CREATE TABLE payment_record (
    id              BIGINT PRIMARY KEY AUTO_INCREMENT,
    order_id        BIGINT         NOT NULL,
    passenger_id    BIGINT         NOT NULL,
    amount          DECIMAL(12,2)  NOT NULL,
    status          TINYINT        NOT NULL COMMENT '1成功 2失败',
    idempotent_key  VARCHAR(64)    NOT NULL,
    created_at      DATETIME       NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_idempotent_key (idempotent_key),
    KEY idx_order (order_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='支付流水（幂等键防重复扣款）';
