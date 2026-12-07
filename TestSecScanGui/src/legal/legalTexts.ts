/**
 * src/legal/legalTexts.ts —— 用户协议与隐私政策全文（2026-10-04 新增）
 *
 * 双形态共用一份事实来源：
 *   - 首次启动合规同意层（LegalConsent.vue）勾选同意；
 *   - 「关于」弹窗（AboutDialog.vue）随时回看全文。
 *
 * 撰写依据（内容必须与软件实际行为一致，改数据流必须同步改这里）：
 *   - 扫描任务/结果/日志/证书/配置默认保存在用户自部署的设备上，官方无法访问；
 *   - 四端间通信为用户自建 TCP(TLS) 链路，不经官方服务器；
 *   - 升级检查（可选、可关闭）：向配置的升级服务发送当前版本号、操作系统类型、
 *     架构与语言代码，用于返回升级清单；
 *   - 插件商店 / POC 商店（可选、可自建）：向商店服务器请求清单与文件；
 *   - 本地功能无手机号/位置/通讯录收集、无广告与第三方统计 SDK；
 *   - 可选账号体系由 TestSecVulnService 提供（2026-11-07 增补）：收集注册账号名/邮箱，
 *     支持注销（15 天宽限、登录撤销、VIP 须先取消资格），详见隐私政策第 1.4 节与第六章。
 *
 * 版本规则：任一文本发生实质变更（数据流变化 / 条款变化）时必须递增对应版本号，
 * LegalConsent 依据版本号判断"需要重新征求同意"（见 LEGAL_CONSENT_VERSION）。
 */

/** 《用户协议》当前版本 */
export const USER_AGREEMENT_VERSION = '1.1.0'
/** 《隐私政策》当前版本 */
export const PRIVACY_POLICY_VERSION = '1.1.0'

/**
 * 合规同意整体版本：两份协议版本的拼接。
 * 同意记录存 config.legal.agreedVersion，与此值不一致 → 首启重新弹同意层。
 */
export const LEGAL_CONSENT_VERSION = `${USER_AGREEMENT_VERSION}+${PRIVACY_POLICY_VERSION}`

export type LegalLang = 'zh' | 'en'

/* ================================================================
 * 用户协议（中文完整版）
 * ================================================================ */
export const USER_AGREEMENT_ZH = `TestSecScan 用户协议

版本：1.0.0　　生效日期：2026 年 10 月 4 日

引言
欢迎您使用 TestSecScan（以下简称"本软件"或"本平台"）。本协议是您与 TestSecScan 开发方（以下简称"开发方"）之间就下载、安装、使用本软件及相关服务所订立的协议。请您在使用前仔细阅读本协议，**尤其是以粗体标注的条款**。您勾选"我已阅读并同意"或实际使用本软件，即表示您已充分阅读、理解并接受本协议的全部内容。

一、软件说明
1.1 TestSecScan 是一套开源的分布式安全测试平台，由四个组成部分构成：图形界面（GUI）、控制器（Controller）、扫描节点（ScanNode）与 AI 渗透代理（AiAgent）。
1.2 本软件的功能包括但不限于：Web 漏洞扫描、代码审计、AI 辅助渗透测试、POC 管理与插件扩展。上述功能均属于安全测试工具，**只能用于获得合法授权的安全测试场景**。
1.3 本软件各组成部分可以部署在同一台设备（单机部署），也可以由您自行部署在不同设备（分布式部署）。所有组件的运行数据默认保存在您自行部署、自行控制的设备上。

二、许可授予与开源
2.1 本软件依据其附带的开源许可证授权您使用。您可以在遵守对应开源许可证及本协议的前提下，出于合法目的使用、复制、修改和分发本软件。
2.2 开源许可证与本协议不一致的，对源代码的权利义务以对应开源许可证为准，对您使用行为的约束以本协议为准。

三、合规使用与授权前提（核心条款）
3.1 **本软件仅可用于您已获得目标系统所有者或其他有权主体明确书面授权的安全测试、渗透测试、漏洞评估、安全研究与教学场景。**
3.2 **未经授权对任何计算机信息系统实施扫描、渗透测试、漏洞利用或其他侵入、干扰、破坏行为，均属违法乃至犯罪行为。本软件严禁用于任何此类用途。**
3.3 您承诺在使用本软件过程中，遵守您所在国家/地区的全部适用法律法规，包括但不限于：
（1）《中华人民共和国网络安全法》《中华人民共和国数据安全法》《中华人民共和国个人信息保护法》；
（2）《中华人民共和国刑法》第二百八十五条（非法侵入计算机信息系统罪、非法获取计算机信息系统数据罪等）、第二百八十六条（破坏计算机信息系统罪）及其他相关规定；
（3）您所在国家/地区具有同等效力的其他法律，以及目标系统所在地的强制性法律。
3.4 对目标系统进行测试前，您应当确认已取得覆盖测试范围、测试方式与测试时间窗口的有效授权，并遵守授权范围，不得超范围测试。
3.5 您不得利用本软件从事下列行为：
（1）扫描、攻击任何未获授权的目标；
（2）窃取、买卖、非法提供他人个人信息或商业秘密；
（3）植入木马、后门，实施勒索、破坏或拒绝服务攻击；
（4）干扰目标系统的正常运行或损害其合法权益；
（5）传播违法信息或为上述行为提供帮助；
（6）其他任何违反法律法规、公序良俗或本协议的用途。

四、您的数据与隐私
4.1 您的扫描任务、扫描结果、数据包、日志、证书与配置信息默认保存在您自行部署的设备上，开发方无法访问这些数据。
4.2 本软件的可选联网功能（升级检查、插件商店、POC 商店等）涉及的信息处理规则，详见《隐私政策》。《隐私政策》是本协议的组成部分。
4.3 可选的账号与会员服务：您可自愿注册 TestSecVulnService 平台账号（账号名称、注册邮箱与密码凭据由该平台按《隐私政策》处理），用于 POC/插件商店、VIP 权益与激活服务。您有权依据《隐私政策》第六章申请注销账号（注销有 15 天宽限期，期间登录即自动撤销；VIP 账号须先申请取消 VIP 资格并经审核）。不注册账号不影响本软件本地功能的使用。
4.4 若您将本软件用于处理他人个人信息的场景（如受委托的安全评估），您应确保已履行相应的合规义务（包括取得合法授权与必要的个人信息处理同意），该等义务由您独立承担。

五、知识产权
5.1 本软件的源代码依开源许可证提供；相关商标、标识与官方发布物（如签名安装包、官方升级服务）的权利归开发方或其权利人所有。
5.2 未经许可，任何人不得移除或篡改本软件上的权利声明，不得利用开发方名义从事任何活动。

六、免责声明与责任限制
6.1 本软件按"现状"提供。在适用法律允许的最大范围内，开发方不对本软件的适用性、无错误、不中断或安全性作出任何明示或默示的保证。
6.2 安全测试具有固有风险（如影响目标系统可用性、触发安全设备告警等）。**您应自行评估测试方案并在授权范围内谨慎操作，因您使用或不当使用本软件造成的一切后果由您自行承担。**
6.3 在适用法律允许的最大范围内，对于因使用或无法使用本软件产生的任何直接、间接、附带、特殊或后果性损失，开发方不承担责任。
6.4 因不可抗力、第三方服务（如您配置的升级服务器）故障或法律法规调整导致的服务中断或损失，开发方不承担责任。

七、协议的变更与终止
7.1 开发方有权根据法律法规变化与产品需要修订本协议，修订后的协议通过软件内公告或随版本发布等方式通知您。**若您在协议变更后继续使用本软件，视为接受修订后的协议；不同意时请停止使用并卸载本软件。**
7.2 您可随时停止使用并卸载本软件以终止本协议。
7.3 若您违反本协议任何条款（尤其是第三条），开发方有权终止向您提供官方更新与支持，您应立即停止使用并删除本软件全部副本。协议终止后，第三条、第五条、第六条的效力不受影响。

八、法律适用与争议解决
8.1 本协议的订立、履行与解释适用中华人民共和国法律（不含港澳台地区法律），同时尊重您所在地法律的强制性规定。
8.2 因本协议产生的争议，双方应友好协商解决；协商不成的，任何一方可向开发方所在地有管辖权的人民法院提起诉讼（法律另有强制性规定的除外）。

九、联系方式
如您对本协议或本软件有任何疑问、意见或建议，可通过以下渠道联系开发方：
官方网站：https://www.xsssql.com
（此外，本软件为开源软件，您亦可经由其公开代码仓库提交 Issue。）`

/* ================================================================
 * 用户协议（英文版）
 * ================================================================ */
export const USER_AGREEMENT_EN = `TestSecScan User Agreement

Version 1.0.0　Effective Date: October 4, 2026

Introduction
Welcome to TestSecScan (the "Software" or the "Platform"). This Agreement is concluded between you and the TestSecScan developer (the "Developer") regarding your download, installation and use of the Software. Please read it carefully, **especially the bold clauses**. By checking "I have read and agree" or by actually using the Software, you accept the entire Agreement.

1. About the Software
1.1 TestSecScan is an open-source distributed security testing platform consisting of a GUI, a Controller, Scan Nodes and an AI Penetration Agent.
1.2 Its features include web vulnerability scanning, code auditing, AI-assisted penetration testing, POC management and plugin extensibility. All of these are security testing tools and **may only be used in legally authorized testing scenarios**.
1.3 The components may run on one machine (standalone deployment) or across machines you deploy (distributed deployment). All runtime data is stored on machines deployed and controlled by you.

2. License and Open Source
2.1 The Software is licensed under its accompanying open-source license. You may use, copy, modify and distribute the Software for lawful purposes under that license together with this Agreement.
2.2 Where the open-source license and this Agreement conflict, rights and obligations over the source code follow the license, and restrictions over your conduct follow this Agreement.

3. Compliant Use and Authorization (Essential Terms)
3.1 **The Software may only be used for security testing, penetration testing, vulnerability assessment, and security research or education against systems for which you have obtained explicit written authorization from the owner or other entitled party.**
3.2 **Scanning, penetration testing, exploitation or any other intrusion, interference or destruction against any computer system without authorization is unlawful in virtually every jurisdiction and may constitute a criminal offense. The Software must never be used for such purposes.**
3.3 You agree to comply with all applicable laws and regulations in your jurisdiction and in the jurisdiction where any target system is located, including but not limited to: computer crime and misuse laws (unauthorized access to, or interference or impairment of, computer systems and data); data protection and privacy laws; telecommunications regulations; and applicable export control and sanctions rules.
3.4 Before testing any target, confirm that you hold valid authorization covering the scope, methods and time window of the test, and do not exceed it.
3.5 You must not use the Software to: scan or attack any unauthorized target; steal, trade or illegally provide others' personal information or trade secrets; plant trojans or backdoors; conduct extortion, sabotage or denial-of-service; interfere with the normal operation of any system; spread unlawful information; or any other use violating laws, public order or this Agreement.

4. Your Data and Privacy
4.1 Your scan tasks, results, packets, logs, certificates and configurations are stored by default on machines deployed by you; the Developer cannot access them.
4.2 Information handling in optional online features (update checks, plugin store, POC store) is described in the Privacy Policy, which forms part of this Agreement.
4.3 Optional account and membership services: you may voluntarily register a TestSecVulnService platform account (the account name, registered e-mail and password credentials are processed by that platform under the Privacy Policy) for the POC/plugin stores, VIP benefits and activation services. You may request account deletion as described in Chapter 6 of the Privacy Policy (a 15-day grace period applies; signing in during the period cancels the request; VIP accounts must first apply for VIP cancellation and pass review). Registering an account is optional and not required for local features of the Software.
4.4 If you use the Software to process others' personal information (e.g. commissioned security assessments), you are solely responsible for the corresponding compliance obligations (lawful authorization and necessary consent for personal-information processing).

5. Intellectual Property
5.1 Source code is provided under the open-source license; trademarks, logos and official artifacts (signed installers, official update service) belong to the Developer or their respective owners.
5.2 No one may remove or alter rights notices, or act in the name of the Developer without permission.

6. Disclaimer and Limitation of Liability
6.1 The Software is provided "AS IS". To the maximum extent permitted by law, the Developer makes no warranties, express or implied, regarding merchantability, fitness, absence of errors, uninterrupted operation or security.
6.2 Security testing carries inherent risks (e.g. affecting target availability, triggering security alerts). **You shall assess your test plan and operate carefully within the authorized scope; you bear all consequences of using or misusing the Software.**
6.3 To the maximum extent permitted by law, the Developer is not liable for any direct, indirect, incidental, special or consequential damages arising from use of or inability to use the Software.
6.4 The Developer is not liable for interruption or losses caused by force majeure, third-party services you configured (such as your update server), or changes of law.

7. Changes and Termination
7.1 The Developer may revise this Agreement as laws and the product evolve, announcing changes in-app or with a release. **Continued use after a change means acceptance; otherwise stop using and uninstall the Software.**
7.2 You may terminate this Agreement at any time by ceasing use and uninstalling.
7.3 If you breach any term (especially Article 3), the Developer may terminate updates and support, and you shall immediately stop using and delete all copies. Articles 3, 5 and 6 survive termination.

8. Governing Law and Disputes
8.1 This Agreement is governed by the laws of the Developer's principal place of business, without prejudice to the mandatory laws and consumer protections of your jurisdiction.
8.2 Disputes shall be resolved through friendly negotiation; failing that, either party may submit the dispute to a competent court or arbitration body as determined by applicable law.

9. Contact
Official website: https://www.xsssql.com
(As open-source software, you may also file issues in the public code repository.)`

/* ================================================================
 * 隐私政策（中文完整版）
 * ================================================================ */
export const PRIVACY_POLICY_ZH = `TestSecScan 隐私政策

版本：1.1.0　　更新日期：2026 年 11 月 7 日

引言
TestSecScan 开发方（以下简称"我们"）深知个人信息对您的重要性，我们将按照法律法规要求，以"最小必要"原则处理您的信息，并采取相应安全保护措施。请您在使用本软件前仔细阅读并充分理解本政策。您勾选同意或开始使用本软件，即表示您已理解并同意本政策所述的信息处理规则。

本政策将帮助您了解：
1. 我们处理的信息与处理方式；
2. 信息的使用、存储与保护；
3. 信息的共享与披露；
4. 您的权利；
5. 政策的变更与联系方式。

特别说明：**本软件是一款部署在您自己设备上的安全测试平台。您的扫描任务、扫描结果、日志、证书与配置默认全部保存在您自行部署、自行控制的设备上，我们无法访问这些数据。**本软件的本地功能不内置任何广告、数据统计或行为追踪 SDK；可选的账号与会员服务由开发方运营的 TestSecVulnService 平台提供，相关信息处理规则见本章第 4 节与第六章。

一、我们处理的信息
根据您的使用方式，本软件可能处理以下信息：

1. 本地存储的信息（不出您的设备）
（1）扫描任务与扫描结果：目标地址、请求/响应数据包、发现的漏洞与报告；
（2）运行日志：各组件运行日志、界面操作日志；
（3）安全凭据：组件间 TLS 通信证书、引导令牌、访问凭据；
（4）配置信息：界面语言、主题、节点配置、功能开关等偏好设置。
上述信息均保存在您自行部署的设备（本机磁盘与您自建数据库）上，用于软件的核心功能实现。您可随时在软件内或文件系统中查看、导出或删除它们；卸载并删除安装目录即随之删除。

2. 您在软件中输入的信息
您在软件中输入的目标网址、测试参数、报告内容、备注等信息，保存在您本地组件中，仅用于向您提供对应功能。除本政策第 1 条所述情形外，我们不收集、不传输、不存储这些信息。

3. 组件间通信信息
单机部署时，GUI、控制器、扫描节点与 AiAgent 通过本机（127.0.0.1）加密链路通信；分布式部署时，各组件通过您自建的网络加密链路通信。这些通信发生在您部署的组件之间，不经由我们的服务器。

4. 账号服务信息（可选，仅当您注册 TestSecVulnService 平台账号时）
（1）注册信息：您注册时填写的**账号名称**与**注册邮箱**，以及登录密码（我们仅保存 bcrypt 单向加密后的哈希值，无法还原明文）；
（2）账号状态信息：VIP 资格与到期时间、积分、激活码与机器绑定记录、邮箱验证码记录；
（3）注销记录：您申请注销账号的时间与预约删除时间；
（4）处理目的：账号鉴权与登录、找回密码、VIP 权益与激活服务、账号注销管理；
（5）不注册账号不影响本软件全部本地功能的使用；您也可以随时依据第六章注销账号。

二、可选联网功能涉及的信息
以下功能默认关闭或需您主动触发，且服务器地址可由您自行配置（包括指向您自建的服务）：

1. 升级检查与自动更新
（1）当您触发检查更新或软件按配置定时检查时，软件会向您配置的升级服务器发送：当前软件版本号、操作系统类型与处理器架构（如 windows/amd64）、界面语言代码；
（2）上述信息仅用于判断是否存在可用更新并返回对应升级包；服务器会产生包含来源 IP 地址的网络访问日志，用于服务质量与安全防护，我们不将其用于用户画像；
（3）您可在「设置 → 升级」中关闭自动检查或修改服务器地址。

2. 插件商店与 POC 商店
（1）当您浏览或下载插件/POC 时，软件向对应商店服务器请求清单与文件；
（2）请求本身不含您的个人身份信息；商店服务器会产生包含来源 IP 的网络访问日志；
（3）商店地址可配置，您可将其指向自建服务。

3. 反连平台等测试辅助服务
安全测试中常用反连（DNSLog/HTTP 回连）等辅助服务。若您使用我们提供的默认反连平台，平台会记录回连请求内容用于向您展示测试结果；**请勿将真实敏感数据作为反连载荷**。您亦可自建反连服务并在软件中配置。

三、信息的使用
1. 本地信息仅用于实现您正在使用的功能（执行扫描、展示结果、生成报告等）；
2. 联网功能传输的信息仅用于提供对应服务（版本比对、文件下载等）；
3. 我们不会将您的信息用于用户画像、行为分析或广告投放；
4. 我们不会出售您的任何信息。

四、信息的存储与保护
1. 存储位置：本地信息保存在您部署的设备上；联网功能涉及的信息按相应服务的策略存储；
2. 存储期限：本地信息由您自行管理生命周期；卸载软件并删除安装目录与用户数据目录即彻底删除；
3. 安全措施：组件间通信默认采用 TLS 加密与令牌鉴权；软件对敏感配置（如私钥、证书）提供独立的存储目录；我们建议您在多机部署时使用隔离网络环境；
4. 您也应采取基本的安全措施（如及时更新软件、不将引导令牌泄露给他人），以共同保护您的数据安全。

五、信息的共享与披露
1. 我们不会与任何第三方共享您的扫描数据、日志或配置；
2. 除非下列情形，我们不会对外披露您的信息：
（1）事先获得您的明确同意；
（2）根据法律法规、司法或行政机关的强制性要求；
（3）为维护我们的合法权益（如应对恶意攻击、违法行为）而不得不披露，且在法律允许的范围内。

六、您的权利
按照您所在地的适用法律，您通常享有以下权利：
1. 查阅与导出：您的数据保存在您本机，您可随时在软件内或文件系统中查阅、导出；
2. 更正与删除：您可随时修改或删除本地数据（删除安装目录与用户数据目录即可彻底删除）；
3. 撤回同意：您可随时关闭可选联网功能（升级检查、商店访问）或卸载软件以停止相应信息处理；撤回同意不影响此前基于同意进行的信息处理的效力；
4. 注销：本软件的本地功能无需注销，删除本地数据即完成。若您注册了 TestSecVulnService 平台账号，可在该平台「用户信息」面板申请注销账号：
（1）注销需再次验证账号密码；
（2）申请后账号进入 **15 天宽限期**，到期自动删除账号及账号相关数据；宽限期内使用该账号登录即**自动撤销注销**，账号恢复原状；
（3）**VIP 账号不能直接注销**：需先在「用户信息」面板申请「取消VIP资格」（同样需验证密码），经管理员审核同意、账号变为普通账号后，方可申请注销；
（4）注销完成后，账号名称、邮箱等账号信息将被删除。

七、未成年人的信息保护
本软件是面向专业安全从业人员的工具，不面向未成年人提供，我们不主动收集未成年人的任何信息。若您是未成年人的监护人且发现相关情形，请与我们联系。

八、政策的变更
1. 本政策可能适时修订。未经您明确同意，我们不会削减您依据本政策所享有的权利；
2. 对于重大变更，我们会通过软件内公告、随版本发布等明显方式通知您；
3. 政策更新后继续使用本软件，视为您接受修订后的政策；不同意时请停止使用并卸载软件。

九、如何联系我们
如对本政策有任何疑问、意见或建议，或需要行使您的权利，请通过以下方式联系我们：
官方网站：https://www.xsssql.com
一般情况下，我们将在收到您的诉求后 15 个工作日内予以回复。`

/* ================================================================
 * 隐私政策（英文版）
 * ================================================================ */
export const PRIVACY_POLICY_EN = `TestSecScan Privacy Policy

Version 1.1.0　Updated: November 7, 2026

Introduction
The TestSecScan developer ("we") understands the importance of personal information to you. We process information on the principle of minimum necessity as required by applicable laws, and take appropriate security measures. Please read this Policy carefully before using the Software. By checking your consent or starting to use the Software, you acknowledge and agree to the information-handling rules described herein.

This Policy helps you understand:
1. What information is processed and how;
2. How information is used, stored and protected;
3. Sharing and disclosure;
4. Your rights;
5. Changes to this Policy and how to contact us.

Special note: **TestSecScan is a security testing platform deployed on YOUR machines. Your scan tasks, results, logs, certificates and configurations are stored by default entirely on machines deployed and controlled by you — we cannot access them.** Local features of the Software embed no advertising, analytics or tracking SDKs; the optional account and membership services are provided by the TestSecVulnService platform operated by the Developer (see Section 1.4 below and Chapter 6).

1. Information We Process
Depending on how you use the Software, the following information may be processed:

1.1 Information stored locally (never leaves your devices)
(1) Scan tasks and results: target addresses, request/response packets, discovered vulnerabilities and reports;
(2) Runtime logs: component logs, UI operation logs;
(3) Security credentials: TLS certificates between components, enrollment tokens, access credentials;
(4) Configurations: language, theme, node settings, feature switches.
All of the above are stored on machines deployed by you (local disk and your own database) and are used solely to implement core functionality. You may view, export or delete them at any time; uninstalling and deleting the installation directory removes them.

1.2 Information you enter
Targets, test parameters, report contents, notes and other input are kept in your local components and used only to provide the corresponding features. Except as described in Section 1.1, we do not collect, transmit or store such information.

1.3 Inter-component communication
In standalone deployment the GUI, Controller, Scan Nodes and AiAgent communicate over an encrypted local (127.0.0.1) link; in distributed deployment over encrypted links of your own network. Such communication occurs between components you deploy and never passes through our servers.

2. Optional Online Features
The features below are off by default or require your explicit action, and their server addresses can be reconfigured (including to self-hosted services):

2.1 Update checks and auto-update
(1) When you check for updates (or the Software checks on schedule), it sends to your configured update server: the current software version, operating system type and CPU architecture (e.g. windows/amd64), and UI language code;
(2) This is used solely to determine available updates and deliver the matching package; the server keeps network access logs containing your source IP for service quality and security, not for profiling;
(3) You can disable scheduled checks or change the server address under "Settings → Update".

2.2 Plugin store and POC store
(1) Browsing/downloading plugins or POCs sends requests for listings and files to the corresponding store server;
(2) Requests contain no personal identity information; store servers keep access logs with source IP;
(3) Store addresses are configurable and may point to self-hosted services.

2.3 Interactation services (reverse platform etc.)
Security testing often uses callback services (DNSLog / HTTP callback). If you use the default platform we provide, it records callback requests to display test results to you; **do not put real sensitive data into callback payloads**. You may also self-host and configure your own.

1.4 Account service information (optional, only if you register a TestSecVulnService account)
(1) Registration data: the **account name** and **registered e-mail** you fill in at registration, plus your login password (only a one-way bcrypt hash is stored; the plaintext cannot be recovered);
(2) Account status: VIP entitlement and expiry, points, activation codes and machine binding records, e-mail verification code records;
(3) Deletion records: the time you requested account deletion and the scheduled deletion time;
(4) Purposes: authentication and sign-in, password recovery, VIP benefits and activation services, account deletion management;
(5) Registering an account is optional and not required for local features; you may delete your account at any time as described in Chapter 6.

3. Use of Information
1. Local information is used only to implement features you are using (scanning, results, reports);
2. Information transmitted by online features is used only to provide those services (version comparison, downloads);
3. We do not use your information for profiling, behavioral analysis or advertising;
4. We do not sell your information.

4. Storage and Protection
1. Location: local information stays on your machines; information in online features follows the respective service's policy;
2. Retention: you manage the lifecycle of local data; uninstalling and deleting installation and user-data directories deletes everything;
3. Measures: inter-component communication uses TLS encryption and token authentication by default; sensitive configurations (private keys, certificates) have dedicated storage directories; we recommend isolated networks for multi-machine deployments;
4. You should also take basic precautions (keep the Software updated, do not disclose enrollment tokens) to jointly protect your data.

5. Sharing and Disclosure
1. We do not share your scan data, logs or configurations with any third party;
2. We disclose your information only when:
(1) you give explicit prior consent;
(2) mandatory requirements of laws, courts or administrative authorities apply;
(3) disclosure is necessary to protect our legitimate rights (e.g. against attacks or unlawful acts), within the scope permitted by law.

6. Your Rights
Subject to applicable law in your jurisdiction, you generally have:
1. Access and export: your data resides on your machines; view or export it anytime in the app or on disk;
2. Correction and deletion: modify or delete local data anytime (deleting installation and user-data directories removes everything);
3. Withdrawal of consent: disable optional online features (update checks, store access) or uninstall at any time; withdrawal does not affect processing already carried out based on consent;
4. Account deletion: local features of the Software need no account deletion — deleting local data completes removal. If you registered a TestSecVulnService platform account, you may request account deletion in its "Account" panel:
(1) deletion requires re-verifying your account password;
(2) after the request the account enters a **15-day grace period**; when it expires the account and account-related data are automatically deleted; **signing in during the grace period automatically cancels** the deletion request and restores the account;
(3) **VIP accounts cannot be deleted directly**: you must first apply for "VIP cancellation" in the Account panel (password verified again); only after an administrator approves — turning the account into a normal one — can you request deletion;
(4) after deletion, account data such as the account name and e-mail are removed.

7. Minors
The Software is a tool for security professionals and is not directed to minors; we do not knowingly collect information from minors. If you are a guardian and become aware of such a situation, please contact us.

8. Changes to This Policy
1. This Policy may be revised from time to time. We will not reduce your rights under this Policy without your explicit consent;
2. For material changes we will notify you through prominent in-app announcements or releases;
3. Continued use after an update means acceptance; otherwise stop using and uninstall the Software.

9. Contact Us
For questions, comments or requests regarding this Policy:
Official website: https://www.xsssql.com
We generally respond within 15 business days of receiving your request.`

/* ================================================================
 * 取用辅助
 * ================================================================ */

/** 按界面语言取《用户协议》全文 */
export function userAgreementText(lang: LegalLang): string {
  return lang === 'en' ? USER_AGREEMENT_EN : USER_AGREEMENT_ZH
}

/** 按界面语言取《隐私政策》全文 */
export function privacyPolicyText(lang: LegalLang): string {
  return lang === 'en' ? PRIVACY_POLICY_EN : PRIVACY_POLICY_ZH
}
