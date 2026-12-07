// credingest.tsx —— O-60950 凭据入仓表单卡（业主令 2026-12-04④ 前端
// 去填写——杀文件管道：inbox 传文件→scp→docker exec stdin→shred 每跳
// 明文窗口+容器可写层建筑陷阱，改 POST /cred/ingest 直进内存）。
//
//   · venue 下拉=ListBrokerOnboard 名册行（fin_venue_roster 真源——
//     已录账户生命周期面）+「新 venue」手填支（token 形闸后端同裁）；
//   · 凭据两框+passphrase 选填——type=password 不回显，提交成功即弃
//     （React state 清+DOM 值清——localStorage/console/URL 零触碰同
//     brokerboard 钉）；
//   · owner token=Bearer 鉴权件——sessionStorage 会话级暂存（关页即
//     焚，禁 localStorage 持久面）；不入任何请求字段外泄面；
//   · 提交=裸 fetch POST /cred/ingest（不入 Connect 合并窗——写非
//     幂等同 submitBrokerCred 律）；回包只显键名+fp8——值永不回显；
//   · 败因即回显形留步返改（401=token 错/缺引导重输，429=率限，
//     503=鉴权面未配置引导 owner 落 owner.ui_token_sha256）。
import { useState, type FormEvent, type ChangeEvent } from "react";
import { client } from "../api";
import { Card, EmptyState } from "./ui";

const TOKEN_KEY = "o.owner_ui_token"; // sessionStorage 键——会话级暂存非持久面

export type CredIngestVenue = { venue: string; proto: string };

export type CredIngestForm = {
	venue: string;
	proto: string;
	isNew: boolean;
	apiKey: string;
	apiSecret: string;
	passphrase: string;
	token: string;
	remember: boolean;
};

// CredIngestView 纯渲件（domtest 注面同 BrokerOnboardView 律——容器
// 喂 venues+回调，提交/取数零直连）。
export function CredIngestView(props: {
	venues: CredIngestVenue[];
	onSubmit?: (f: CredIngestForm) => Promise<void> | void;
	initialErr?: string | null;
}) {
	const [venue, setVenue] = useState("");
	const [isNew, setIsNew] = useState(false);
	const [newProto, setNewProto] = useState("cex"); // 新户 proto——cred_ns 推导段词表 cex|cfd
	const [apiKey, setApiKey] = useState("");
	const [apiSecret, setApiSecret] = useState("");
	const [passphrase, setPassphrase] = useState("");
	const [token, setToken] = useState(() => sessionStorage.getItem(TOKEN_KEY) ?? "");
	const [remember, setRemember] = useState(true);
	const [busy, setBusy] = useState(false);
	const [msg, setMsg] = useState<string | null>(props.initialErr ?? null);
	const set =
		(setter: (v: string) => void) =>
		(e: ChangeEvent<HTMLInputElement>) =>
			setter(e.target.value);
	const stepFull = Boolean(venue) && Boolean(apiKey && apiSecret);
	const submit = async (e: FormEvent<HTMLFormElement>) => {
		e.preventDefault();
		if (!props.onSubmit || busy || !stepFull) return;
		setBusy(true);
		setMsg(null);
		try {
			// proto 归一 broker_submit 同裁：名册面 mt5=显示词，cred_ns
			// 推导段词表=cfd|cex（brokerCredNS cfd→mt5 键段映射在后端）。
			const raw = isNew ? newProto : props.venues.find((v) => v.venue === venue)?.proto ?? "cex";
			await props.onSubmit({
				venue, proto: raw === "mt5" ? "cfd" : raw,
				isNew, apiKey, apiSecret, passphrase, token, remember,
			});
			// 凭据字段提交成功即弃（state 清——DOM 受控值随清；token 按
			// remember 位留 sessionStorage 会话级或同弃）。
			setApiKey(""); setApiSecret(""); setPassphrase("");
			setVenue(""); setIsNew(false);
			if (remember) sessionStorage.setItem(TOKEN_KEY, token);
			else { sessionStorage.removeItem(TOKEN_KEY); setToken(""); }
			setMsg("已入仓——app_secrets 落行+回环自验过+审计行在");
		} catch (er) {
			setMsg("败：" + (er instanceof Error ? er.message : String(er)));
		} finally {
			setBusy(false);
		}
	};
	return (
		<Card title="凭据入仓">
			<p className="dim" style={{ marginTop: 0 }}>
				POST /cred/ingest 直进内存——Seal+upsert+回环自验+审计行，
				凭据永不走文件（inbox 凭据类文件名已禁）。
			</p>
			{props.venues.length === 0 && !isNew ? (
				<EmptyState title="名册 venue 空"
					hint="下方「新 venue」手填 token——或先经 broker 向导接入" />
			) : null}
			<form onSubmit={submit}>
				<div style={{ display: "flex", gap: 6, flexWrap: "wrap", alignItems: "center" }}>
					{isNew ? (
						<input className="modal-input" value={venue} onChange={set(setVenue)}
							required autoComplete="off" placeholder="新 venue token（小写数线横）"
							style={{ width: 170 }}
							pattern="[a-z0-9_\-]+" title="venue token——凭据键命名空间前缀" />
					) : (
						<select className="modal-input" value={venue}
							onChange={(e) => {
								if (e.target.value === "__new__") { setIsNew(true); setVenue(""); }
								else setVenue(e.target.value);
							}}
							title="venue（fin_venue_roster 名册面）">
							<option value="">—选 venue—</option>
							{props.venues.map((v) => <option key={v.venue} value={v.venue}>{v.venue}（{v.proto}）</option>)}
							<option value="__new__">＋新 venue…</option>
						</select>
					)}
					{isNew && (
						<>
							<select className="modal-input" value={newProto} onChange={(e) => setNewProto(e.target.value)}
								title="接入类型——cred_ns 推导段（cfd=MT系/cfx=CEX）">
								<option value="cex">cex</option>
								<option value="cfd">cfd（MT系）</option>
							</select>
							<button type="button" className="btn" onClick={() => { setIsNew(false); setVenue(""); }}>
								回名册选
							</button>
						</>
					)}
				</div>
				<div style={{ display: "flex", gap: 6, flexWrap: "wrap", marginTop: 8 }}>
					<input className="modal-input" value={apiKey} onChange={set(setApiKey)}
						required type="password" autoComplete="new-password" placeholder="API Key"
						style={{ width: 200 }} title="凭据明文只进请求体——提交即弃不回显不落持久面" />
					<input className="modal-input" value={apiSecret} onChange={set(setApiSecret)}
						required type="password" autoComplete="new-password" placeholder="API Secret"
						style={{ width: 200 }} title="凭据明文只进请求体——提交即弃不回显不落持久面" />
					<input className="modal-input" value={passphrase} onChange={set(setPassphrase)}
						type="password" autoComplete="new-password" placeholder="Passphrase（选填）"
						style={{ width: 160 }} title="无 passphrase 概念的所留空（如 binance）" />
				</div>
				<div style={{ display: "flex", gap: 6, flexWrap: "wrap", alignItems: "center", marginTop: 8 }}>
					<input className="modal-input" value={token} onChange={set(setToken)}
						required type="password" autoComplete="off" placeholder="owner token（Bearer）"
						style={{ width: 260 }} title="owner.ui_token_sha256 对应明文 token——sessionStorage 会话级暂存" />
					<label className="dim" style={{ display: "flex", gap: 4, alignItems: "center" }}>
						<input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} />
						本会话记住
					</label>
					<button type="submit" className="btn-primary" disabled={busy || !stepFull}>
						{busy ? "入仓中…" : "提交入仓"}
					</button>
				</div>
			</form>
			{msg && <p className="dim">{msg}</p>}
		</Card>
	);
}

// CredIngestCard 容器件（venue 名册读面=ListBrokerOnboard 同源——
// roster+孤儿凭据族+候选并集行 venue 列即下拉源；proto 非空行=
// 名册/凭据族在册户优先位；裸 fetch 写径不入 Connect 合并窗）。
export function CredIngestCard() {
	const [venues, setVenues] = useState<CredIngestVenue[] | null>(null);
	const [err, setErr] = useState<string | null>(null);
	const load = async () => {
		try {
			const r = await client.listBrokerOnboard({});
			// proto 非空行=名册/凭据族在册户（cred_ns 推导段同源）；
			// proto 空行=裸 venue 候选——proto 缺省 cex 段由后端同裁。
			setVenues(r.rows
				.map((x) => ({ venue: x.venue, proto: x.proto || "cex" }))
				.filter((x) => x.venue));
		} catch (e) {
			setErr(e instanceof Error ? e.message : String(e));
		}
	};
	if (venues === null && !err) {
		void load();
	}
	return (
		<CredIngestView
			venues={venues ?? []}
			initialErr={err}
			onSubmit={async (f) => {
				const fields: Record<string, string> = { api_key: f.apiKey, api_secret: f.apiSecret };
				if (f.passphrase) fields.passphrase = f.passphrase;
				const r = await fetch("/cred/ingest", {
					method: "POST",
					headers: {
						"Content-Type": "application/json",
						Authorization: "Bearer " + f.token,
					},
					body: JSON.stringify({ venue: f.venue, proto: f.proto, fields }),
				});
				const j = await r.json().catch(() => ({}));
				if (!r.ok || !j.ok) {
					throw new Error(j.err ?? ("HTTP " + r.status));
				}
			}}
		/>
	);
}
