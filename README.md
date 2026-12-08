# PartnerLedger

渠智链 AI 是以软件二级代理商为核心的渠道协作平台：客户提出采购需求，代理商组织询价与对客方案，软件厂商负责供给，三方按权限跟进同一个项目直至验收。

- [团队分工与开发计划](团队分工与开发计划.md)
- [启动前端与体验三个工作台](frontend/README.md)
- [Go 后端启动说明](backend/README.md)
- [表格工作台与嵌入接口](docs/table-workspace.md)
- [首批 OpenAPI 契约](backend/openapi.yaml)
- [三端项目协作接口提案与联调样例](docs/channel-contract.md)
- [商机拾遗 · 给后端伙伴的交班文档](docs/opportunity-handoff.md)
- [三端协作与商机拾遗演示脚本](docs/demo-walkthrough.md)
- [蓝色企业界面改版与验收交接](docs/interface-redesign-handoff.md)
- [项目全功能思维导图](docs/features-mindmap.md) · [交互版](docs/features-mindmap.html) · [完整矢量图](docs/features-mindmap.svg)

默认入口是公开门户。三种角色均可使用组织账号登录，共同办理建项、询价、报价、下单、供货和验收。正式代理商工作台已接通团队商机、伙伴、引荐跟进和个人拜访草稿同步。三个工作台另有免账号的本地演示，包含 ERP 采购样例。

**体验商机拾遗：** 启动前端后访问 `/experience/dealer?view=opportunities`。打开预置的 ERP → MES 需求，可看到团队里谁能引荐、过去做过什么、还需要核实什么。登记引荐和跟进结果不会改变主订单。该模块当前只使用本地虚构数据。

**厂商直购与佣金：** 代理商可生成推广二维码或代客下单，客户向厂商付款。厂商登记收款后形成应结佣金，代理商可在资金往来中催办，厂商登记转账后两端同步更新。 [正式办理和演示入口](frontend/README.md#厂商直购与佣金)

**软件商城与项目付款。** 从首页进入 `/retail-store`，按厂商、软件名称和类别选品。已开通直购的软件可立即订购，发布的软件也可带入项目询价。旧推广二维码仍进入对应厂商专区，扫码订单保留代理商归属。项目订单详情分别登记客户向代理商付的款和代理商向厂商付的款，按角色显示金额、收款方和收款状态。
