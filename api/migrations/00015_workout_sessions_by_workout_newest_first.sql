-- +goose Up
-- A workout's sessions, newest first. The cycles read takes each cycle workout's
-- last performed day from the top of this index and stops at the first session
-- with a done movement. The index leads with workout_id, so it serves every
-- lookup by workout that the single-column index served, and that index goes.

CREATE INDEX workout_sessions_workout_performed_on_idx
    ON workout_sessions(workout_id, performed_on DESC);
DROP INDEX workout_sessions_workout_idx;

-- +goose Down
CREATE INDEX workout_sessions_workout_idx ON workout_sessions(workout_id);
DROP INDEX workout_sessions_workout_performed_on_idx;
