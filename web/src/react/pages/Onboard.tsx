// Onboard.tsx —— 接入页（T-0430 入口归位：broker 接入卡自复盘页第三卡挪
// 顶导航「接入」语义位——venue 接入与复盘语义不搭，业主「完全错误」判；
// venue 板块/侦察榜仍在复盘页不动）。O-60950：凭据入仓表单卡同页——
// 凭据永不走文件（inbox 凭据类文件名已禁），通用件径=POST /cred/ingest
// owner token 鉴权；broker 向导=verify-then-write 专用径并存。
import { BrokerOnboardCard } from "../components/brokerboard";
import { CredIngestCard } from "../components/credingest";

export function OnboardPage() {
  return (
    <div className="page v2">
      <section className="v2-hero">
        <div className="v2-eyebrow">
          <span className="v2-livedot" />
          怎么接进来
        </div>
        <h1 className="v2-title">平台接入</h1>
      </section>
      <BrokerOnboardCard />
      <CredIngestCard />
    </div>
  );
}
