-- fin_0402 在修登记册（O-100017 告警失忆根修——DOGE 295.4/$13.89 实证：
-- 差裁定散文判词在 ops_event 在案~10h+修票在飞，告警链零消费照发业主）。
--
-- 机理：差裁定+修票在飞 → 机读行（scope/venue/ccy/金额/票/有效期）；
-- diff 类告警火前必查本册，在册=抑制渡海（票结/超时 expires_at 自动失效）。
--
-- 双写径（裁定动作不可分割部分）：ops_event 处置行 note 载结构化标记
-- 「告警册|k=v;k=v;…」→ 本触发器同事务落册行——散文判词行+机读册行
-- 原子双写，任一写径（会话 psql/工具）同律；标记缺席=不落册=告警照火
-- （fail-open 方向=多报非漏报）。字段：scope(必)/ticket(必)/venue/ccy/
-- amt(USD)/ttl(缺省72h,interval字面量或纯小时数)/reason。
CREATE TABLE IF NOT EXISTS fin_inflight_fix (
    id         bigserial PRIMARY KEY,
    scope      text NOT NULL,
    venue      text NOT NULL DEFAULT '',
    ccy        text NOT NULL DEFAULT '',
    amount_usd numeric NOT NULL DEFAULT 0,
    ticket_ref text NOT NULL,
    reason     text NOT NULL DEFAULT '',
    seat       text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    state      text NOT NULL DEFAULT 'active'
);
CREATE INDEX IF NOT EXISTS fin_inflight_fix_active_idx
    ON fin_inflight_fix(scope) WHERE state = 'active';

CREATE OR REPLACE FUNCTION fin_inflight_fix_trg() RETURNS trigger AS $$
DECLARE
    m      text[];
    k      text;
    v      text;
    v_scope text := '';
    v_ticket text := '';
    v_ttl   text := '72 hours';
    v_amt   numeric := 0;
    v_reason text := '';
    v_venue text := '';
    v_ccy   text := '';
    v_dead  timestamptz;
BEGIN
    -- 裁定动词面=裁决（sem 矩阵合法对）+处置（说明类判词行）——标记
    -- 「告警册|」opt-in，词外事件不碰。
    IF NEW.event IS NULL OR NEW.event NOT IN ('裁决','处置')
        OR NEW.note NOT LIKE '%告警册|%' THEN
        RETURN NEW;
    END IF;
    FOR m IN SELECT regexp_matches(NEW.note, '([a-zA-Z_]+)=([^;|]+)', 'g') LOOP
        k := m[1];
        v := btrim(m[2]);
        CASE k
            WHEN 'scope'  THEN v_scope  := v;
            WHEN 'ticket' THEN v_ticket := v;
            WHEN 'ttl'    THEN v_ttl    := v;
            WHEN 'amt'    THEN
                BEGIN v_amt := v::numeric;
                EXCEPTION WHEN OTHERS THEN v_amt := 0;
                END;
            WHEN 'reason' THEN v_reason := v;
            WHEN 'venue'  THEN v_venue  := v;
            WHEN 'ccy'    THEN v_ccy    := v;
        END CASE;
    END LOOP;
    IF v_scope = '' OR v_ticket = '' THEN
        RETURN NEW; -- 必备字段缺席=不落册（散文行原样保留，告警照火）
    END IF;
    IF v_ttl ~ '^[0-9]+$' THEN
        v_ttl := v_ttl || ' hours';
    END IF;
    BEGIN
        v_dead := now() + v_ttl::interval;
    EXCEPTION WHEN OTHERS THEN
        v_dead := now() + interval '72 hours';
    END;
    INSERT INTO fin_inflight_fix(scope, venue, ccy, amount_usd, ticket_ref,
                                 reason, seat, expires_at)
    VALUES (v_scope, v_venue, v_ccy, v_amt, v_ticket, v_reason,
            COALESCE(NEW.seat, ''), v_dead);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS fin_inflight_fix_trg ON ops_event;
CREATE TRIGGER fin_inflight_fix_trg
    AFTER INSERT ON ops_event
    FOR EACH ROW EXECUTE FUNCTION fin_inflight_fix_trg();

-- 积面出生闸登记（fin_0254）：行集=裁定事件×1（量级=裁定频率非流水），
-- expires_at 超期查询面自动失效+票结可 state='closed' 提前终态。
INSERT INTO fin_surface_lifecycle(surface,accumulates,consumer_ref,terminal_path) VALUES
  ('fin_inflight_fix', true, 'ledger.inflightHit→alertLedgerDiff owner三闸',
   'expires_at 超期自动失效（active 查询过滤）+裁定票结 state=closed')
ON CONFLICT (surface) DO NOTHING;
