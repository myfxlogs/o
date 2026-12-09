-- depends_on: fin_0254_desk_lifecycle.sql
CREATE TABLE IF NOT EXISTS fin_econ_digest_state (
    organ      text NOT NULL,
    ticket     text NOT NULL,
    state      jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (organ,ticket)
);

COMMENT ON TABLE fin_econ_digest_state IS
  '经济器官 digest 窗持久检查点（O-81410——跨重启恢复聚合窗，防合法高频重启致功能证据链假死；单行 UPSERT 机制态非事实账）';

INSERT INTO fin_surface_lifecycle(surface,accumulates,consumer_ref,terminal_path) VALUES
  ('fin_econ_digest_state', false,
   'internal/earn digest checkpoint 写读；排查/复审直读',
   '单行原地 UPSERT 无积存——digest 窗重置即覆盖；退役=器官契约迁代时 DROP')
ON CONFLICT (surface) DO NOTHING;

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='o_fin_ro') THEN
        EXECUTE 'GRANT SELECT ON fin_econ_digest_state TO o_fin_ro';
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='review_rw') THEN
        EXECUTE 'GRANT SELECT ON fin_econ_digest_state TO review_rw';
    END IF;
END $$;
