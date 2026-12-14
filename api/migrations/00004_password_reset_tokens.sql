-- +goose Up
-- SCRUM-44: "Wachtwoord vergeten". One reset link per user at a time; a new
-- request replaces the old link. Only the SHA-256 of the token is stored, and
-- the row is deleted when the link is used.
CREATE TABLE public.password_reset_tokens (
    user_id uuid NOT NULL PRIMARY KEY REFERENCES public.users(id) ON DELETE CASCADE,
    token_hash character varying(64) NOT NULL UNIQUE,
    expires_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);

-- +goose Down
DROP TABLE public.password_reset_tokens;
