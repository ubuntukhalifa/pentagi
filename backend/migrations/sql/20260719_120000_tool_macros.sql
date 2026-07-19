-- +goose Up
-- +goose StatementBegin

-- Global library of agent-synthesized tools ("macros"). When the agent notices a
-- recurring (tool, args) sequence, a synthesizer produces a parameterized command
-- template stored here; it is validated in the sandbox, then offered to future
-- executors as a single callable tool to replace repeated LLM round-trips.
CREATE TYPE TOOL_MACRO_STATUS AS ENUM ('draft', 'validated', 'active', 'disabled');

CREATE TABLE tool_macros (
  id                    BIGINT              PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
  name                  TEXT                NOT NULL,
  description           TEXT                NOT NULL DEFAULT '',
  params_schema         JSON                NOT NULL DEFAULT '{}',
  command_template      TEXT                NOT NULL,
  source_pattern        JSON                NOT NULL DEFAULT '{}',
  status                TOOL_MACRO_STATUS   NOT NULL DEFAULT 'draft',
  usage_count           BIGINT              NOT NULL DEFAULT 0,
  success_count         BIGINT              NOT NULL DEFAULT 0,
  created_from_flow_id  BIGINT              NULL REFERENCES flows(id) ON DELETE SET NULL,
  created_at            TIMESTAMPTZ         DEFAULT CURRENT_TIMESTAMP,
  updated_at            TIMESTAMPTZ         DEFAULT CURRENT_TIMESTAMP,

  CONSTRAINT tool_macros_name_unique UNIQUE (name)
);

CREATE INDEX tool_macros_status_idx ON tool_macros(status);
CREATE INDEX tool_macros_name_idx ON tool_macros(name);
CREATE INDEX tool_macros_created_from_flow_id_idx ON tool_macros(created_from_flow_id);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS tool_macros;
DROP TYPE IF EXISTS TOOL_MACRO_STATUS;

-- +goose StatementEnd
