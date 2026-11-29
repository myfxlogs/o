// routes.ts —— 路由表单源（O-46130 IA 定案：6 主导航+onboard 隐藏链；
// main.tsx 挂载与 navtabs-domtest 同吃本表——表外复制=测试假绿禁另立）。
import type { RouteDef } from "./router";
import { HomePage } from "./pages/Home";
import { BookPage } from "./pages/Book";
import { ActPage } from "./pages/Act";
import { DevicePage } from "./pages/Device";
import { TrxPage } from "./pages/Trx";
import { OnboardPage } from "./pages/Onboard";
import { InboxPage } from "./pages/Inbox";

export const ROUTES: RouteDef[] = [
  { path: "/", label: "机赚如何", el: <HomePage /> },
  { path: "/book", label: "账怎么走的", el: <BookPage /> },
  { path: "/act", label: "要我办啥", el: <ActPage /> },
  { path: "/sys", label: "它怎样", el: <DevicePage /> },
  { path: "/trx", label: "TRX盘怎样", el: <TrxPage /> },
  { path: "/inbox", label: "递东西", el: <InboxPage /> },
  { path: "/onboard", label: "怎么接进来", el: <OnboardPage />, nav: false },
];
