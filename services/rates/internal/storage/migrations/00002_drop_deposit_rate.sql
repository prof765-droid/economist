-- +goose Up

-- Ставку по вкладам убрали из сервиса: на странице «Ставка ЦБ» только
-- ключевая, других потребителей нет (дизайн 9.2, 2026-12-04). Отдельной
-- миграцией, а не правкой 00001: та уже применена к базам и опубликована.
DROP TABLE deposit_rate;

-- +goose Down

-- Схема — как в 00001, данные при откате не возвращаются: их заново
-- загрузила бы синхронизация, которой для вкладов больше нет.
CREATE TABLE deposit_rate (
    period_start DATE          PRIMARY KEY,
    period_end   DATE          NOT NULL,
    value        NUMERIC(7, 4) NOT NULL,
    CONSTRAINT deposit_rate_period_check CHECK (period_start < period_end)
);
