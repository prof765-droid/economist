-- +goose Up

-- NUMERIC(7, 4) повторяет формат rate.Rate: до 3 цифр целой части и ровно
-- 4 знака дробной. Точность колонки равна точности типа, поэтому Postgres
-- ничего не округлит молча (то же правило, что для Money в PHP).
CREATE TABLE key_rate (
    date  DATE          PRIMARY KEY,
    value NUMERIC(7, 4) NOT NULL
);

-- Период [period_start, period_end): конец не включается (дизайн 9.2).
-- Ключ — начало периода: у ЦБ одна запись на декаду, и повторная загрузка
-- той же декады должна обновить строку, а не добавить вторую.
CREATE TABLE deposit_rate (
    period_start DATE          PRIMARY KEY,
    period_end   DATE          NOT NULL,
    value        NUMERIC(7, 4) NOT NULL,
    CONSTRAINT deposit_rate_period_check CHECK (period_start < period_end)
);

-- +goose Down

DROP TABLE deposit_rate;
DROP TABLE key_rate;
