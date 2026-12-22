-- +goose Up
-- +goose StatementBegin

ALTER TABLE pending_requests
    ADD COLUMN http_method TEXT NOT NULL DEFAULT 'GET'
    CHECK (http_method IN ('GET', 'POST'));

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE pending_requests
    DROP COLUMN http_method;

-- +goose StatementEnd
