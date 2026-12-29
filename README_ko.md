<div align="center">

[English](README.md) | **[简体中文](README_cn.md)** | [日本語](README_ja.md) | 한국어 | [Русский](README_ru.md) | [Español](README_es.md)

</div>

<div align="center">

# TestSecScan

**분산형 취약점 스캐닝 시스템**

웹 / 호스트 취약점 스캐닝 · AI 관통(펜트레이션) 에이전트 · 코드 감사 · SCA · MCP 자동화

[릴리스 다운로드](https://github.com/xsssql/TestSecScan/releases)
· [빠른 시작](#빠른-시작)
· [분산 배포](#분산-배포)
· [자동화 연동](#자동화-연동)
· [소스에서 빌드](#소스에서-빌드)

</div>

> 이 도구는 명시적인 서면 승인을 받은 보안 테스트 환경에서만 사용할 수 있습니다. 사용 전에 문서 끝의 [컴플라이언스 성명](#컴플라이언스-성명)을 읽어 주세요.
> 스크린샷의 스캔 대상은 모두 테스트 환경입니다.

## 목차

- [소개](#소개)
- [화면 미리보기](#화면-미리보기)
- [전체 아키텍처](#전체-아키텍처)
- [기능](#기능)
- [빠른 시작](#빠른-시작)
- [노드 및 컴포넌트 안내](#노드-및-컴포넌트-안내)
- [분산 배포](#분산-배포)
- [자동화 연동](#자동화-연동)
- [POC 템플릿](#poc-템플릿)
- [소스에서 빌드](#소스에서-빌드)
- [업그레이드](#업그레이드)
- [자주 묻는 질문](#자주-묻는-질문)
- [컴플라이언스 성명](#컴플라이언스-성명)

## 소개

TestSecScan은 **컨트롤러, 데스크톱 GUI, 스캔 노드, AI 관통 에이전트** 네 부분으로 구성된 분산형 취약점 스캐닝 시스템입니다.

웹 자산 수집, POC 기반 취약점 스캐닝, 호스트 포트 및 서비스 식별, 핑거프린팅, 코드 감사, SCA 컴포넌트 분석, AI 기반 관통 검증, 리포트 내보내기를 하나의 태스크 체계로 통합합니다. GUI는 상호작용과 표시를 담당하고, 컨트롤러는 스케줄링과 데이터를 담당하며, 스캔 노드와 AI 관통 에이전트가 실제 작업을 수행합니다. 세 가지는 서로 다른 머신에 배포하여 수평 확장이 가능합니다. 또한 HTTP API와 MCP(Model Context Protocol) 인터페이스를 제공하여 CI/CD 파이프라인에 통합하거나 LLM 에이전트로 구동하기 쉽습니다.

**주요 특징**

- **분산 아키텍처**: 컨트롤러가 통합 스케줄링하며, 스캔 노드와 AI 관통 에이전트는 여러 머신에 배포 가능합니다. 컴포넌트 간 통신은 mTLS(TLS 1.3 + HTTP/2 상호 인증)를 사용하며, 인증서는 자동 발급·자동 갱신됩니다.
- **다양한 POC 형식**: YAML, Go(핫 로드), WASM(샌드박스) 세 가지 템플릿을 지원하며, 수만 건 규모의 POC 라이브러리를 내장하고 있습니다. 온라인 편집, 단발 테스트, POC 스토어를 통한 배포를 지원합니다.
- **웹과 호스트 동시 스캐닝**: 웹 측은 능동적 POC 스캐닝, 크롤러, 패시브 트래픽 프록시 수집, 핑거프린팅과 버전 매칭을 커버하고, 호스트 측은 포트 스캐닝, 서비스 식별, 컴포넌트 취약점, 약한 자격 증명 탐지를 커버합니다.
- **AI 관통 에이전트**: 대규모 언어 모델이 구동하는 ReAct 방식의 관통 검증으로, "취약점 발견"을 "악용 가능성 확인"까지 진행하고 태스크 단위 관통 리포트를 생성합니다.
- **코드 감사 및 SCA**: 규칙 매칭 + AST 프로시저 간 테인트 분석 + 의존성 컴포넌트 취약점(SCA) 대조.
- **자동화 친화적**: HTTP API, CI/CD 스캔 게이트, MCP 서비스(200개 이상의 도구).
- **중영 이중 언어**: UI, 로그, CLI 도움말 모두 중국어와 영어를 제공합니다.

## 화면 미리보기

| | |
|---|---|
| <img src="docs/images/overview.png" alt="시스템 전체"> | <img src="docs/images/task-template.png" alt="새 웹 태스크: 스캔 템플릿"> |
| 시스템 전체 | 새 웹 태스크: 스캔 템플릿 선택 |
| <img src="docs/images/scan-result.png" alt="스캔 결과"> | <img src="docs/images/vuln-detail.png" alt="취약점 상세"> |
| 스캔 결과(실시간 매칭 결과 트리 + 태스크 상세) | 취약점 상세(요청 / 응답 메시지) |
| <img src="docs/images/host-scan.png" alt="호스트 스캔"> | <img src="docs/images/ai-agent.png" alt="AI 관통 에이전트"> |
| 호스트 스캔: 내장 스캔 템플릿 | AI 관통 에이전트: 세션 진행과 태스크 이력 |

<details>
<summary>더 많은 화면 (클릭하여 펼치기)</summary>

| | |
|---|---|
| <img src="docs/images/task-list.png" alt="태스크 목록"> | <img src="docs/images/task-advanced.png" alt="고급 설정"> |
| 태스크 목록 | 새 웹 태스크: 고급 설정 |
| <img src="docs/images/passive-proxy.png" alt="패시브 트래픽 프록시 설정"> | <img src="docs/images/poc-list.png" alt="POC 템플릿 목록"> |
| 패시브 트래픽 프록시, 포트 리스닝, 허용/차단 목록 | POC 템플릿 목록 |
| <img src="docs/images/host-vuln-template.png" alt="호스트 취약점 템플릿 편집"> | <img src="docs/images/poc-store.png" alt="POC 스토어"> |
| 호스트 취약점 템플릿 편집 | POC 스토어 |
| <img src="docs/images/fingerprint.png" alt="핑거프린팅"> | <img src="docs/images/ca-rules.png" alt="코드 감사 규칙"> |
| 핑거프린팅 | 코드 감사 규칙 |
| <img src="docs/images/sca-lib.png" alt="SCA 컴포넌트 라이브러리"> | <img src="docs/images/cve-lib.png" alt="CVE 취약점 라이브러리"> |
| SCA 컴포넌트 라이브러리 | CVE 취약점 라이브러리 |
| <img src="docs/images/ai-prompts.png" alt="프롬프트 그룹 설정"> | <img src="docs/images/mcp.png" alt="MCP 인터페이스"> |
| AI 관통 에이전트: 프롬프트 그룹 설정 | MCP 인터페이스 |
| <img src="docs/images/brute.png" alt="브루트 포스"> | <img src="docs/images/stress-report.png" alt="스트레스 테스트 리포트"> |
| 브루트 포스: 패킷과 변수 설정 | 스트레스 테스트 리포트 |
| <img src="docs/images/plugin-store.png" alt="플러그인 스토어"> | <img src="docs/images/plugin-config.png" alt="내장 플러그인 설정"> |
| 플러그인 스토어 | 내장 플러그인 설정 |
| <img src="docs/images/path-scan.png" alt="디렉터리 스캔 사전"> | <img src="docs/images/encoding.png" alt="인코딩 / 디코딩"> |
| 디렉터리 스캔 사전 | 인코딩 / 디코딩 |

</details>

## 전체 아키텍처

```
데스크톱 GUI   TestSecScanGui          태스크 오케스트레이션, 결과 표시, 시스템 설정. 컨트롤러에만 연결하고 스캔은 수행하지 않음
      │  mTLS (TLS 1.3 + HTTP/2 상호 인증), 기본 포트 8812
      ▼
컨트롤러       TestSecController       태스크 큐와 스케줄링, 취약점 DB와 결과, 인증서 발급, HTTP API, MCP 서비스
      │
      ├─ mTLS ──▶  스캔 노드 (TestSecScanClient, 여러 대 배포 가능)
      │            POC / 크롤러 / 패시브 프록시 / 호스트 스캔 실행
      │
      ├─ mTLS ──▶  AI 관통 에이전트 (TestSecScanAiAgent, 여러 대 배포 가능)
      │            LLM 기반 취약점 검증, 코드 감사, SCA
      │
      └─ HTTPS ─▶  공식 클라우드 서비스 (TestSecVulnService, 선택)
                   POC / 플러그인 스토어, 취약점 DB 동기화, 리버스 커넥션 플랫폼, 온라인 업그레이드
```

| 컴포넌트 | 프로젝트 디렉터리 | 실행 파일 | 역할 |
|---|---|---|---|
| 데스크톱 GUI | `TestSecScanGui` | `TestSecScan` | Electron + Vue 3 데스크톱 앱으로 상호작용과 표시를 담당. 단독 모드에서는 로컬 컨트롤러·스캔 노드·AI 에이전트를 실행 |
| 컨트롤러 | `TestSecController` | `TestSecController` | 시스템 허브: 등록 및 인증서, 태스크 큐와 스케줄링, 취약점과 결과 저장, POC 라이브러리, HTTP API, MCP 서비스 |
| 스캔 노드 | `TestSecScanClient` | `TestSecScanClient` | 실제 작업 수행: 웹 / 호스트 스캐닝, 크롤링, 패시브 프록시, 브루트 포스, 스트레스 테스트 |
| AI 관통 에이전트 | `TestSecScanAiAgent` | `TestSecScanAiAgent` | AI 관통 세션, 코드 감사, SCA 분석 실행 |
| 업데이터 | `TestSecScanUpdater` | `TestSecScanUpdater` | 포터블 버전과 온라인 업그레이드의 프로그램 교체 실행체 |

통신과 보안 메커니즘:

- 컨트롤러는 내장 CA를 겸합니다. 노드·GUI·AI 에이전트는 최초 등록 시 키를 자동 생성하고 인증서를 신청하므로 **컨트롤러에서 인증서를 복사할 필요가 없습니다**. 등록 후 각 컴포넌트는 자체 인증서로 통신합니다.
- 인증서 유효 기간: 노드 인증서 30일, CA 10년, 서버 인증서 5년. 잔여 기간이 7일 미만이면 자동 갱신됩니다.
- 등록 암호는 `tss1_`로 시작하며, 컨트롤러는 해시만 저장합니다. 등록 윈도우(기본 2시간, 최대 24시간)와 장기 등록 토큰(기본 90일, `gui` / `scan` / `ai` 역할로 제한 가능)을 지원합니다.
- "암호 불필요 등록 윈도우"(고정 10분)와 출발지 IP 허용 목록(`ctl.AllowSourceIPs`)을 지원합니다.

## 기능

### 웹 스캐닝

- **대상 수집**: URL( HTTP / WebSocket / SSE ) 수동 추가, 또는 패시브 트래픽 프록시로 브라우저 트래픽 수집. "패킷 가로채기" 탭에서 프록시된 요청을 가로채고 수정할 수 있습니다.
- **POC 스캐닝**: 스캔 템플릿 또는 선별된 POC 목록으로 실행하며, 특정 POC 제외를 지원합니다. 로컬 CVE 라이브러리 버전 매칭도 활성화할 수 있습니다.
- **크롤러와 증분**: 자동화 크롤러(깊이 1–10), 증분 스캐닝, 예약 태스크.
- **자산 식별**: 웹사이트 핑거프린트 필터링과 능동적 핑거프린트 탐지, 버전 매칭, 실시간 민감 정보 식별.
- **범위 제어**: 도메인 허용/차단 목록, 매치 앤 리플레이스 규칙, 쿠키와 커스텀 헤더, Hosts, 스캔 범위 제한, 스킵 설정.
- **스케줄링**: 멀티 노드 분산 스캐닝, 스캔 우선순위, 동시성 / 타임아웃 / 재시도 제어.

### 호스트 스캐닝

- 대상은 IP, 도메인, CIDR 대역, URL을 지원하며, 대상과 포트를 제외할 수 있습니다.
- TCP / SYN 포트 스캐닝, ping과 ARP 생존 탐지, 배너 수집과 서비스 식별.
- 내장 호스트 스캔 템플릿: TOP100 빠른 스캔, 자주 쓰는 포트 표준 스캔, 전체 포트 정밀 스캔, 웹 서비스 핑거프린트 스캔, 인트라넷 약한 자격 증명 전문 스캔, ping 차단 직접 스캔, TOP1000 표준 스캔 등.
- 호스트 컴포넌트 템플릿 탐지와 CVE 버전 구간 매칭. 선택적으로 약한 자격 증명 시도(Redis, FTP, MongoDB, Memcached, HTTP Basic)와 UDP 컴포넌트 탐지(DNS, SNMP, NTP)를 지원합니다.

### 핑거프린팅

독립된 핑거프린팅 태스크로, 홈페이지·`favicon.ico`·`robots.txt` 탐지는 고정이고 심층 탐지는 선택 사항입니다. 규칙 라이브러리는 `lang` / `app` / `server` / `os` / `waf` / `cdn` / `device` 7개 차원으로 구성되어 약 1.2만 건의 규칙을 내장하며, 커스텀 규칙 추가와 켜기/끄기 전환을 지원합니다.

### POC 템플릿

- 템플릿 목록, POC 스토어, 스캔 템플릿 관리.
- 내장 웹 템플릿 편집기, 호스트 템플릿 편집기, Go 템플릿과 WASM 템플릿 프로젝트, 단발 "테스트 검증"을 지원합니다.
- 심각도, CVE 번호, CWE, CVSS, 영향 컴포넌트, 다국어 텍스트 등의 메타데이터를 지원합니다. 템플릿은 서명 후 스토어를 통해 배포될 수 있습니다.

### 코드 감사 및 SCA

- 소스 패키지(`.zip` / `.rar` / `.7z` / `.tar.gz` / `.gz`)를 업로드하면 AI 관통 에이전트가 감사를 수행합니다.
- 규칙 매칭(정규식 / 다중 키워드 + 경로 필터) + AST 프로시저 간 테인트 분석. PHP, Python, Java, JavaScript / TypeScript, Go, C / C++, C#, Ruby 등의 언어를 지원합니다.
- SCA: 감사 패키지 내 의존성 매니페스트를 파싱하여 오프라인 SCA 취약점 라이브러리와 대조합니다.
- 감사 결과는 심각도와 상태 지정, 제외(억제) 목록 추가, AI 수정 제안 생성, POC 일괄 구축이 가능합니다.

### AI 관통 에이전트

- **노드 관리**: 온라인 AI 에이전트의 CPU / 메모리 부하를 확인하고, 자동 또는 지정 노드로 실행합니다.
- **세션**: 스캔 결과의 취약점을 우클릭하여 "AI 분석"으로 검증 세션을 시작합니다. 자유 대화와 설정 자가 점검을 지원하며, 세션 진행과 태스크 리포트를 확인할 수 있고 종료 후에도 추가 질문이 가능합니다.
- **설정 가능**: 프롬프트 그룹, 스킬 라이브러리, 내장 도구, 외부 도구 호출, 엔지니어링 플로우 차트.
- **안전 제약**: 세이프 모드, 위험 작업 확인, 외부 도구 서명.
- **모델 접속**: OpenAI Chat Completions, OpenAI Responses, Anthropic Messages 세 가지 프로토콜과 호환되며, BaseURL 커스터마이징을 지원합니다.

### 기타 도구

- **리버스 커넥션(OOB) 플랫폼**: DNSLog, ICMP, TCP, UDP 네 가지 콜백 기록을 지원하며, 임시 도메인과 포트 리스닝을 제공합니다.
- **패킷 재전송과 브루트 포스**: Intruder 방식의 HTTP 브루트 포스로, 클러스터 밤(데카르트 곱)과 피치포크 두 가지 모드, 히트 키워드 판정을 지원합니다.
- **스트레스 테스트**: 고정 동시성, 고정 속도, 지정 총량 세 가지 부하 모델. KPI, 오류 분포, 요청별 상세를 출력합니다.
- **디렉터리 스캐닝**: 디렉터리 사전 템플릿 관리와 스캐닝.
- **전역 Hook 설정**: 키워드별 트래픽 캡처 규칙을 설정하고, 히트한 트래픽을 확인할 수 있습니다.
- **동적 플러그인**: 플러그인 스토어, 플러그인 디렉터리별 샌드박스 권한, 컨트롤러 로컬 서명.
- **리포트 내보내기**: HTML / Markdown / Word / PDF.

## 빠른 시작

### 다운로드와 설치

[Releases](https://github.com/xsssql/TestSecScan/releases)에서 해당 플랫폼의 패키지를 다운로드하세요:

| 플랫폼 | 패키지 | 설명 |
|---|---|---|
| Windows x64 / x86 | `TestSecScan-<버전>-x64-setup.exe`, `-ia32-setup.exe` | NSIS 마법사형 설치 프로그램. 설치 디렉터리 선택 가능 |
| Windows | `TestSecScan-<버전>-windows-amd64-portable.zip` | 포터블 버전. 압축 해제 후 바로 사용 |
| Linux amd64 / arm64 | `TestSecScan-<버전>-linux-<아키텍처>-portable.zip` | 포터블 버전. 압축 해제 후 런처 `testsecscan.sh` 실행 |
| macOS amd64 / arm64 | `TestSecScan-<버전>-darwin-<아키텍처>-portable.zip` | 포터블 버전(서명되지 않은 패키지) |

파일명은 Releases 페이지의 실제 게시 기준을 따릅니다. 릴리스 패키지에는 컨트롤러·스캔 노드·AI 관통 에이전트·업데이터가 모두 포함되어 있어 별도 다운로드가 필요 없습니다. 설치 루트 구성:

```
<설치 루트>/
├─ TestSecScan                 # 데스크톱 GUI
├─ Controller/                 # 컨트롤러 (CtlConfig/ 설정과 데이터, log/ 로그)
├─ ScanNode/                   # 스캔 노드 (ScanConfig/ 설정)
├─ AiAgent/                    # AI 에이전트 (AiConfig/ 설정)
└─ TestSecScanUpdater          # 업데이터
```

실행 환경: Windows 10 이상 또는 주류 Linux / macOS 배포판. 데스크톱은 Electron 42 기반입니다.

### 단독 모드 (기본)

1. GUI를 시작하고 《사용자 약관》과 《개인정보 처리방침》을 읽고 동의합니다.
2. 기본값은 단독 모드로, GUI가 로컬의 컨트롤러·스캔 노드·AI 에이전트를 자동 실행하므로 수동 설정이 필요 없습니다.
3. 최초 실행 시 화면에 "빠른 시작" 가이드가 표시되며, 이후 언제든지 "정보" 메뉴에서 다시 열 수 있습니다.

### 첫 번째 웹 스캔 실행

제품에 내장된 추천 흐름(패시브 트래픽 수집 방식):

1. **패시브 트래픽 리스닝 시작**: "새 웹 태스크"를 열고 "태스크 설정 > 패시브 트래픽 포트 리스닝 설정"에서 "시작"을 클릭합니다.
2. **루트 인증서 설치**: "루트 인증서 자동 설치"를 클릭하여 MITM 루트 인증서를 스캔 노드가 있는 머신에 설치합니다. HTTPS 트래픽을 프록시하기 위한 전제 조건입니다.
3. **브라우저 프록시 설정**: 브라우저 프록시를 리스닝 주소(기본 포트 `8890`)로 지정합니다.
4. **스캔할 URL 체크**: "스캔 URL" 탭으로 전환하여 스캔할 URL을 체크합니다(여기서 직접 수동 추가도 가능).
5. **저장 후 시작**: "태스크 설정2"에서 스캔 템플릿을 선택하고, "고급 설정"에서 태스크 이름을 입력한 뒤 "저장 후 시작"을 클릭합니다.
6. **결과 확인**: "태스크 목록"을 열고 대상 태스크를 우클릭한 뒤 "스캔 결과 보기"를 선택합니다.

이미 알고 있는 URL만 스캔하려면 1~3단계를 건너뛰고 "스캔 URL" 탭에서 URL을 추가한 뒤 저장 후 시작하면 됩니다.

### 호스트 스캔 실행

"호스트·웹 스캔 > 호스트 스캔"을 열고 대상을 입력(IP / 대역 / 도메인 / URL 혼합, 여러 줄 붙여넣기 지원)한 뒤, 필요에 따라 내장 호스트 스캔 템플릿과 스캔 설정을 선택하고 "저장 후 시작" 또는 "예약 태스크 추가"를 클릭합니다.

### AI 관통 에이전트 사용

1. "AI 관통 에이전트 > 설정"에서 모델 공급자를 설정합니다(OpenAI / Anthropic 프로토콜 호환, BaseURL 커스터마이징 지원).
2. 패널 상단에 온라인 노드가 표시되는지 확인합니다.
3. "스캔 결과"의 취약점을 우클릭하여 "AI 분석"을 선택하면 해당 취약점에 대한 검증 세션을 시작할 수 있습니다. 세션 진행과 리포트는 "AI 관통 에이전트" 패널에서 확인할 수 있습니다.

## 노드 및 컴포넌트 안내

### 컨트롤러 `TestSecController`

컨트롤러는 시스템 허브로, GUI에 의존하지 않으며 명령줄 방식으로 단독 실행할 수 있습니다(서버나 컨테이너 배포에 적합).

```bash
TestSecController            # 인수 없이 시작
TestSecController --help     # 도움말 보기
```

인수 없이 시작하면 컨트롤러가 실행됩니다. 그 외 관리 명령은 아래 표와 같습니다(인수는 `--flag value` 또는 `--flag=value` 형식).

자주 쓰는 관리 명령:

| 명령 | 설명 |
|---|---|
| `TestSecController -reg` | 컨트롤러를 시작하고 10분간 "암호 불필요" 등록 윈도우를 엽니다(시작 시에만 열림. 이미 실행 중이면 그대로 종료) |
| `TestSecController enroll open [--hours 2] [--countdown 10] [--max-uses 0] [--no-start]` | 등록 윈도우를 열고 등록 암호를 생성합니다. `--hours`는 최대 24, `--countdown 0`은 대기 없음, `--max-uses`는 등록 가능 노드 수 제한, `--no-start`는 암호만 생성하고 시작하지 않음 |
| `TestSecController enroll close` | 등록 윈도우를 닫고 윈도우 암호를 폐기합니다(이미 등록된 노드에는 영향 없음) |
| `TestSecController token new [--role gui\|scan\|ai] [--days 90] [--countdown 10] [--max-uses 0] [--no-start]` | 장기 등록 토큰을 생성합니다. `--role`이 비어 있으면 역할 제한 없음 |
| `TestSecController token list` | 토큰 목록 표시(평문 미포함) |
| `TestSecController token revoke <ID>` | 토큰을 폐기합니다(이미 등록된 노드에는 영향 없음) |
| `TestSecController node list` | 노드 대장을 표시합니다 |
| `TestSecController node revoke <UUID>` | 노드 인증서를 폐기합니다. 해당 노드는 더 이상 갱신 / 재접속할 수 없습니다 |
| `TestSecController ca info` | CA 인증서 지문과 PKI 디렉터리를 표시합니다 |

설명:

- `enroll open`이 출력하는 등록 암호는 **한 번만 표시되므로** 즉시 복사하세요. 기본적으로 10초 카운트다운 후 컨트롤러가 시작됩니다. 컨트롤러가 이미 실행 중이라면 핫하게 적용되며 재시작이 필요 없습니다.
- CLI 언어는 환경 변수 `TSS_CLI_LANG=cn|en`으로 강제 지정할 수 있으며, 기본값은 설정 또는 시스템 언어를 따릅니다.

주요 설정 항목(`Controller/CtlConfig/CtlConfig.yaml`, 최초 시작 시 자동 생성되며 모든 항목에 중국어 설명이 포함됩니다. 시작 시 누락 항목만 보완하고, 이미 입력된 값은 절대 덮어쓰지 않습니다):

| 설정 키 | 기본값 | 설명 |
|---|---|---|
| `ctl.TcpSec.ListenPort` | `0.0.0.0:8812` | 노드 / GUI / AI 에이전트 접속 포트(mTLS). 포트가 사용 중이면 자동으로 위로 조정 |
| `ctl.api.enabled` | `false` | HTTP API 서비스 사용 여부 |
| `ctl.api.listen` | `:8443` | HTTP API / MCP 리스닝 주소 |
| `ctl.api.httpEnabled` | `false` | 같은 포트에서 HTTP 평문 접근도 허용할지 여부 |
| `ctl.api.mcp.enabled` | `false` | MCP 서비스 사용 여부(엔드포인트 기본값 `/mcp`) |
| `ctl.AllowSourceIPs` | 비어 있음 | 전역 출발지 IP 허용 목록(단일 IP 또는 CIDR). 노드 접속·패시브 트래픽·API가 공유하며, 비어 있으면 전체 허용 |
| `ctl.ScanningRange` | 비어 있음 | 기본 스캔 범위 제한으로, 범위 밖 스캐닝을 방지합니다 |
| `ctl.DBConf.DatabaseType` | `sqlite` | 데이터베이스 유형: `sqlite`(기본) / `mysql`(5.6.5+) / `postgres`(9.6+) |
| `ctl.intranetDeploy` | `false` | `true`는 인트라넷 배포: 공식 클라우드 서비스에 연결하지 않고 클라우드 콘텐츠도 가져오지 않습니다 |
| `Language` | 시스템 따름 | UI와 로그 언어: `cn` / `en` |

기타 관련 파일: 프롬프트 그룹 / 스킬 라이브러리 / 공급자 그룹은 `CtlConfig/ai/*.json`에 있습니다. 노드별 개별 설정은 `CtlConfig/nodes/<노드UUID>.yaml`에, 내장 CA와 인증서는 `certs/tcpsec`에 있습니다.

### 스캔 노드 `TestSecScanClient`

```bash
# 컨트롤러 주소와 등록 암호를 기록한 후 시작
TestSecScanClient -controller <컨트롤러IP>:8812 -token <등록 암호>
```

`ScanConfig/ScanConfig.yaml`에 정보를 기록한 후 직접 시작할 수도 있습니다: `scan.ControllerAddr`(컨트롤러 주소, 비어 있으면 `127.0.0.1:8812`로 폴백), `scan.TcpSec.EnrollToken`(등록 암호), `scan.TcpSec.CertDir`(인증서 디렉터리, 기본값 `certs/scannode`). `-controller`와 `-token` 외의 인수는 무시됩니다.

스캔 노드가 담당하는 실제 작업: POC 스캐닝, 크롤링, 패시브 프록시와 트래픽 가로채기, 호스트 포트와 컴포넌트 탐지, 핑거프린트 탐지, 브루트 포스와 스트레스 테스트.

### AI 관통 에이전트 `TestSecScanAiAgent`

```bash
TestSecScanAiAgent -controller <컨트롤러IP>:8812 -token <등록 암호>
```

설정 파일은 `AiConfig/AiAgent.yaml`입니다: `ai.ControllerAddr`, `ai.TcpSec.EnrollToken`, `ai.TcpSec.CertDir`(기본값 `certs/aiagent`). AI 관통 에이전트는 순수 Go 구현(`CGO_ENABLED=0`)으로 크로스 컴파일이 가능합니다. 자체적으로 모델을 내장하지 않으며, 모델은 설정된 공급자가 제공합니다.

### 데스크톱 GUI

GUI에는 두 가지 실행 모드가 있으며 `GuiConfig/config.yaml`의 `config.SingleModeConfig.RunMode`로 결정됩니다. 모드 변경은 다음 시작 시 적용됩니다:

| 모드 | 값 | 동작 |
|---|---|---|
| 단독 배포 (기본) | `single` | 시작 시 로컬의 컨트롤러·스캔 노드·AI 에이전트를 실행 |
| 분산 | `distributed` | 원격 컨트롤러에만 연결하고 로컬 컴포넌트를 실행하지 않음 |

자주 쓰는 시작 파라미터: `--help`는 도움말 표시. `--debug`(`-d`, `--no-components`, `--skip-components`, `--skip-nodes`, `--tss-debug`와 동등)는 디버그 모드로, 시작 시 로컬의 컨트롤러·스캔 노드·AI 에이전트를 실행하지 않아 UI만 조정하기 좋습니다. 전역 단축키 `Ctrl+Shift+I`로 개발자 도구를 전환할 수 있습니다.

## 분산 배포

### 적용 시나리오

- 스캔 노드가 서로 다른 네트워크 대역에 분포하여 대상에 가까운 위치에서 접근해야 하는 경우.
- 더 많은 노드로 동시성을 높이거나, AI 관통 에이전트를 LLM API에 접근 가능한 머신에 별도 배포하는 경우.
- 서버에서 GUI 없는 컨트롤러를 실행하고 여러 사람이 GUI로 원격 접속하는 경우.

### 포트 목록

| 포트 | 방향 | 용도 |
|---|---|---|
| 8812/TCP | 노드·GUI·AI 에이전트 → 컨트롤러 | 컨트롤러 접속(mTLS), `ctl.TcpSec.ListenPort`에 해당 |
| 8443/TCP | API / MCP 클라이언트 → 컨트롤러 | HTTP API와 MCP(기본 꺼짐, 활성화 시 리스닝) |
| 8890/TCP | 브라우저 → 스캔 노드 | 패시브 트래픽 프록시 리스닝(태스크 단위, 화면에서 변경 가능) |
| 443/TCP | 컨트롤러 → 공식 클라우드 서비스 | 스토어, 라이브러리 동기화, 온라인 업그레이드(선택. 인트라넷 배포 모드에서는 연결하지 않음) |

### 배포 절차

**1단계: 컨트롤러가 있는 머신에서 등록 암호 생성**

```bash
# 방법 A: 등록 윈도우를 열고 등록 암호 생성(기본 2시간 유효). 이후 컨트롤러 시작
TestSecController enroll open

# 방법 B: 컨트롤러를 시작하면서 10분간 "암호 불필요" 윈도우를 엽니다
# (윈도우 기간 중에는 노드가 컨트롤러 IP + 포트만으로 등록할 수 있습니다)
TestSecController -reg
```

터미널에 등록 암호(`tss1_`로 시작)와 노드 접속 명령이 먼저 출력되며, **암호는 한 번만 표시되므로** 즉시 복사하세요. 같은 암호는 유효 기간 내에 여러 노드를 등록할 수 있습니다.

**2단계: 노드 머신에서 등록 후 시작**

```bash
# 스캔 노드
TestSecScanClient -controller <컨트롤러IP>:8812 -token <등록 암호>

# AI 관통 에이전트
TestSecScanAiAgent -controller <컨트롤러IP>:8812 -token <등록 암호>
```

최초 등록 시 노드는 키를 자동 생성하고 인증서를 신청하므로 컨트롤러에서 인증서를 복사할 필요가 없습니다. 등록 성공 후 노드는 독립 인증서를 사용하며 더 이상 암호에 의존하지 않습니다.

**3단계: GUI 접속 (선택)**

GUI에서 "설정 > 실행 설정 > 실행 모드 설정 > 분산 모드"를 열어 컨트롤러 IP, 포트, 등록 암호를 입력하고 "컨트롤러에 등록"을 클릭합니다. GUI는 명령줄이 필요 없습니다.

**4단계: 검증**

```bash
TestSecController node list      # 노드 대장 확인
TestSecController ca info        # CA 인증서 지문 확인
```

### 일상 관리

- **장기 토큰**: 노드를 자주 등록해야 한다면 `token new`로 장기 등록 토큰을 생성(기본 90일)하고, `token list` / `token revoke <ID>`로 관리합니다. 장기 토큰은 GUI의 "컨트롤러에 등록"에도 사용할 수 있습니다.
- **노드 제거**: `node revoke <UUID>`로 노드 인증서를 폐기하면 해당 노드는 더 이상 갱신하거나 재접속할 수 없습니다.
- **출발지 제한**: `ctl.AllowSourceIPs`에 허용할 IP 또는 대역을 입력합니다. 비어 있으면 제한이 없습니다.
- **포트 변경**: `ctl.TcpSec.ListenPort`를 수정한 후 컨트롤러를 재시작하고, 노드 측의 `-controller`도 함께 수정합니다.

### GUI 없는 배포 (서버 / CI 시나리오)

컨트롤러는 GUI에 의존하지 않으며 단독 배포할 수 있습니다:

1. 컨트롤러 바이너리를 준비하고 `TestSecController`를 직접 실행합니다.
2. `CtlConfig/CtlConfig.yaml`에서 API를 활성화: `ctl.api.enabled: true`, 필요에 따라 `ctl.api.listen` 설정. MCP가 필요하면 `ctl.api.mcp.enabled`도 활성화합니다.
3. API 계정: 첫 관리자 계정은 `admin`이며, 초기 비밀번호는 무작위 생성되어 컨트롤러 **최초 시작 시** 빨간색 ERROR 로그로 한 번만 출력됩니다("已创建初始管理员账号" 검색). `ctl.api.auth.apiKeys`에 API Key를 미리 넣을 수도 있습니다(최초 시작 시에만 임포트).
4. 노드 등록 방법은 위와 같습니다. 이후 HTTP API 또는 MCP로 태스크를 만들고 결과를 읽습니다.

## 자동화 연동

### HTTP API

API 서비스는 기본적으로 꺼져 있습니다. 활성화 방법: `ctl.api.enabled: true`, 또는 GUI "설정 > API 설정"에서 활성화합니다. 리스닝 주소 기본값은 `:8443`(HTTPS, 자가 서명 인증서)입니다.

| 인증 방식 | 사용법 | 적용 시나리오 |
|---|---|---|
| JWT | `Authorization: Bearer <token>`, `POST /api/v1/auth/login`으로 획득 | 사람이 조작, 단기 스크립트 |
| API Key | `X-Api-Key: tss-xxxxx`, GUI "설정 > API 설정 > API Key"에서 생성. 평문은 생성 시 한 번만 반환 | 서비스 간 호출, 장기 자동화 |

각 엔드포인트는 독립된 권한 코드를 가지며, 권한 코드 목록은 GUI의 권한 그룹 편집 화면에서 볼 수 있습니다. 엔드포인트 목록은 `GET /api/v1/apidoc`으로 얻을 수 있으며, 모든 MCP 도구는 `POST /api/x/<도구명>`으로도 호출할 수 있습니다.

```bash
BASE=https://127.0.0.1:8443

# 로그인하여 JWT 획득 (자가 서명 인증서 환경에서는 -k 추가)
TOKEN=$(curl -sk $BASE/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"<비밀번호>"}' | jq -r .data.token)

# Word 리포트 내보내기
curl -sk "$BASE/api/report/export" -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"TaskIde":"<태스크ID>","Format":"docx","Lang":"cn"}' | jq -r .data.Data.Data | base64 -d > report.docx
```

### CI/CD 게이트

파이프라인을 위한 두 엔드포인트: `POST /api/v1/ci/scan`은 스캔 태스크를 만들고, `GET|POST /api/v1/ci/gate`는 게이트 판정을 수행합니다.

```bash
TSS_KEY=tss-xxxxxxxx

# 스캔 태스크 생성 (StartNow는 기본 true: 생성 즉시 큐에 넣어 시작)
TASK=$(curl -sk -X POST "$BASE/api/v1/ci/scan" -H "X-Api-Key: $TSS_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"Urls":["https://staging.example.com"],"TaskName":"ci-main-1234"}')
TASKIDE=$(echo "$TASK" | jq -r '.data.TaskIde')

# 게이트 판정: FailOn은 critical/high/medium/low를 쉼표로 구분. 기본값 critical,high
GATE=$(curl -sk "$BASE/api/v1/ci/gate" -H "X-Api-Key: $TSS_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"TaskIde":"'$TASKIDE'","FailOn":"critical,high"}')
echo "$GATE" | jq -r '.data.Finished, .data.Gate, .data.Reasons[]?'
# .data.Finished=true가 될 때까지 폴링. .data.Gate=pass가 통과
```

`Gate` 값은 `pass` / `fail` / `pending`: 태스크가 끝나지 않았으면 `pending`과 `Finished=false`를 반환하므로 잠시 후 재시도하면 됩니다. 전체 예제는 GUI "설정 > API 설정 > CI/CD 연동"에 있습니다.

### MCP

MCP 서비스는 Streamable HTTP(프로토콜 버전 `2025-06-18`) 기반으로, 시스템의 대부분 기능을 도구로 노출합니다. 태스크, 취약점, 코드 감사, 자산 매핑, AI 관통, 노드, POC, 핑거프린팅, 리버스 커넥션 플랫폼, 브루트 포스, 스트레스 테스트, 플러그인 등 20여 개 도메인을 아우르는 총 200개 이상의 도구를 제공합니다.

| 항목 | 값 |
|---|---|
| 엔드포인트 | `https://<컨트롤러IP>:8443/mcp` (자가 서명 인증서이므로 클라이언트는 인증서 검증을 건너뛰어야 함) |
| 인증 | `X-Api-Key: <API Key>` 또는 `Authorization: Bearer <JWT>` |
| 권한 | 호출자는 `mcp:read` / `mcp:write` 권한 코드가 필요하며, 쓰기 도구는 `mcp:write`가 필요합니다 |
| 전송 | SSE 다운스트림 지원(서버 푸시와 진행 알림) |

활성화 방법: GUI의 "MCP 인터페이스" 페이지에서 "MCP 서비스 활성화"를 켜고 "저장 후 서비스 재시작"을 클릭하거나, 설정에서 `ctl.api.mcp.enabled`를 활성화합니다. 클라이언트 설정 예시:

```json
{
  "mcpServers": {
    "testsecscan": {
      "url": "https://127.0.0.1:8443/mcp",
      "headers": { "X-Api-Key": "tss-xxxxxxxx" },
      "transport": "http"
    }
  }
}
```

## POC 템플릿

### 템플릿 유형

| 유형 | 위치(컨트롤러 디렉터리 기준) | 특징 |
|---|---|---|
| YAML | `poc/yaml/**/*.yaml` | 선언형으로 요청 단계와 매칭 규칙을 기술. 수량이 가장 많음 |
| Go | `poc/go/<VulnIde>.go` | 인터프리터가 핫 로드. 복잡한 검증 로직에 적합 |
| WASM | `poc/wasm/` | 샌드박스에서 실행. 서명 후 로드 필요 |

### YAML 템플릿 예시

내장 템플릿 "JBoss JMX Console 무인증 접근" 예시(발췌):

```yaml
VulnIde: vuln-cve-2010-0738
CVEId: CVE-2010-0738
ScanCategory: web
Level: high
Enabled: true
TestDepth: single-domain
RequestConfigs:
  - Method: GET
    Url: /jmx-console/
    Remark: JBoss 4/5/6의 JMX 관리 콘솔 진입점. 인증 미설정 시 바로 접근 가능
  - Method: GET
    Url: /web-console/
MatchRules:
  - MatchType: text             # text / regex / hex / status / expr / time / similarity / oob
    ResponseIndex: -100         # -100은 임의의 응답, -1은 마지막, 0..n은 n번째 요청의 응답
    Target: body
    Condition: contains_any     # contains / not_contains / equals / contains_any / regex 등
    Content: |-
      JMX Agent View
      JMX Management Console
      HtmlAdaptor
    Logic: and
```

`Url`에는 `{{BaseURL}}`, `{{scheme}}` / `{{host}}` / `{{port}}` 등의 플레이스홀더를 사용할 수 있습니다. 카테고리별로 웹 취약점 템플릿과 호스트 취약점 템플릿으로 나뉩니다(후자는 컴포넌트 프로브가 구동하며, 프로토콜 파싱과 CVE 버전 구간 규칙도 포함).

### 추천 워크플로

1. "POC 템플릿 목록"의 편집기에서 템플릿을 작성하거나, "POC 스토어"에서 기성 템플릿을 확보합니다.
2. "테스트 검증"으로 대상에 단발 테스트를 실행합니다.
3. 태스크 생성 시 선별한 POC를 골라 지정 스캐닝을 수행(API / MCP의 `PocIds` 파라미터)하거나, 스캔 템플릿으로 저장하여 재사용합니다.

## 소스에서 빌드

### 저장소 구성

| 디렉터리 | 설명 | 오픈소스 |
|---|---|---|
| `TestSecScanGui` | 데스크톱 GUI (Electron + Vue 3 + TypeScript) | 예 |
| `TestSecScanClient` | 스캔 노드 | 예 |
| `TestSecScanAiAgent` | AI 관통 에이전트 | 예 |
| `TestSecTcpSec` | 공용 라이브러리: mTLS 전송, 인증서, CLI 도움말 | 예 |
| `TestSecScanUpdater` | 업그레이드 교체 실행체 | 예 |
| `TestSecBuild` | 릴리스 빌드 도구 | 예 |
| `TestSecController` | 컨트롤러 | 아니오 (릴리스 패키지에 바이너리로 제공) |
| `TestSecVulnService` | 공식 클라우드 서비스 | 아니오 |

컨트롤러와 공식 클라우드 서비스는 오픈소스 저장소에 포함되어 있지 않습니다. 컨트롤러는 공식 릴리스 패키지에 바이너리 형태로 제공되며(GUI 설치 패키지에 번들됨), 따라서 **릴리스 패키지를 사용하면 전체 기능을 이용할 수 있습니다**. 오픈소스 저장소에서 직접 빌드할 경우 빌드 도구가 누락된 컴포넌트를 자동으로 건너뜁니다: 스캔 노드, AI 에이전트, 업데이터, GUI는 빌드할 수 있지만, 빌드한 GUI 패키지에는 컨트롤러가 번들되지 않습니다——완전한 단독 경험을 원하면 공식 릴리스 패키지를 사용하세요. 직접 빌드한 스캔 노드와 AI 에이전트는 기존 컨트롤러에 등록하여 접속할 수 있습니다.

### 빌드 환경

| 의존성 | 버전 | 설명 |
|---|---|---|
| Go | 1.26 이상 | 워크스페이스 `go.work`가 `go 1.26.0`을 선언합니다. 모든 컴포넌트는 순수 Go(`CGO_ENABLED=0`)이며 어떤 호스트에서든 크로스 컴파일 가능 |
| Node.js | ≥ 22.6 | GUI 빌드에만 필요 |
| pnpm | 11.22.0 | GUI 프로젝트의 패키지 매니저 |
| Xcode Command Line Tools | — | macOS 호스트에서 GUI를 빌드할 때만 필요 |

```bash
go env -w GOPROXY=https://goproxy.cn,direct   # 필요에 따라 모듈 프록시 설정
```

### TestSecBuild 사용 (권장)

`TestSecBuild`는 현재 디렉터리에서 위로 `go.work`를 찾아 저장소 루트를 특정하며, 컨트롤러·스캔 노드·AI 에이전트·업데이터의 바이너리와 GUI 설치 버전 / 포터블 버전의 빌드와 산출물 정리를 담당합니다.

```bash
cd TestSecBuild
go run . --version 1.4.0 --list                 # 이번에 빌드될 타깃을 먼저 확인(실제 빌드 없음)
go run . --version 1.4.0                       # 전체: 이 호스트에서 산출 가능한 모든 타깃
go run . --version 1.4.0 --skip-gui            # 스캔 노드 / AI 에이전트 / 업데이터 등 Go 바이너리만
go run . --version 1.4.0 --targets windows/amd64     # 해당 플랫폼 산출물만
go run . --version 1.4.0 --targets gui/windows/amd64 # GUI만 (해당 플랫폼의 Go 컴포넌트 자동 보완)
go run . --version 1.4.0 --out D:/out          # 산출물 루트 커스터마이즈
```

산출물 구성:

```
release/<버전>/<컴포넌트>/<os>/<arch>/<form>/
  controller/windows/amd64/binary/TestSecController.exe   # .sha256.txt 동봉
  gui/windows/amd64/portable/*.zip                         # 포터블 버전
  gui/windows/amd64/installer/*.exe                        # NSIS 설치 버전
```

Go 바이너리는 7개 타깃을 커버합니다: Windows amd64 / 386 / arm64, Linux amd64 / arm64, macOS amd64 / arm64. GUI의 Windows 산출물(설치 버전 + 포터블)과 Linux 포터블은 Windows 또는 Linux 호스트에서 빌드할 수 있습니다. **macOS 패키지는 macOS 호스트에서만 빌드 가능**하며, 다른 호스트에서는 마지막 SKIP 요약에 표시됩니다.

### 단일 컴포넌트 수동 빌드

```bash
# 스캔 노드
cd TestSecScanClient && CGO_ENABLED=0 go build -o TestSecScanClient ./cmd

# AI 관통 에이전트
cd TestSecScanAiAgent && CGO_ENABLED=0 go build -o TestSecScanAiAgent ./cmd
```

### GUI 개발

```bash
cd TestSecScanGui
pnpm install
pnpm dev      # 개발 모드로 시작
pnpm build    # vite build + electron-builder
pnpm test     # 유닛 테스트
```

개발 모드에서는 로컬의 세 컴포넌트를 실행하지 않으며 기본으로 개발자 도구를 엽니다("설정 > 실행 설정 > 개발자 모드"에서 끌 수 있습니다). 세 컴포넌트 연동을 디버깅하려면 `--components` / `--with-components` 시작 파라미터로 컴포넌트를 실행하거나, 환경 변수 `TSS_COMPONENTS_DIR`로 컴포넌트 디렉터리를 지정하세요.

## 업그레이드

- **온라인 업그레이드**: GUI "업그레이드" 페이지에서 업데이트를 확인하고 적용합니다. 업그레이드 매니페스트는 공식 클라우드 서비스에서 제공되며 서명 검증이 포함됩니다. 컨트롤러가 각 단말에 중계하고, GUI는 로컬 셀프 푸시 교체를 지원합니다(`selfpush.enabled: false`로 끌 수 있음).
- **오프라인 업그레이드**: 릴리스 패키지의 포터블 zip을 `TestSecScan-update.zip`으로 이름을 바꾸고, `.sha256.txt` 검증 파일과 함께 설치 루트에 놓으면 업데이터가 교체를 수행합니다.
- 데이터베이스는 1.4.2 버전(호스트 스캐닝 출시 전)에서 현재 버전으로 바로 업그레이드할 수 있습니다.

## 자주 묻는 질문

**노드가 "출발지 IP가 허용 목록에 없습니다"라고 표시함**
노드가 있는 IP(또는 대역)를 `ctl.AllowSourceIPs`에 추가하세요.

**노드가 등록되지 않음**
먼저 컨트롤러 로그의 "출발지 IP 허용 목록" 판정을 확인하세요: 허용 목록이 비어 있지 않으면 목록 내 IP만 허용되며, 목록에 없는 노드 IP는 `403 ip_not_allowed`를 받습니다. 이는 `-reg`가 적용되었는지와 무관합니다. 또한 등록 윈도우가 만료되지 않았는지 확인하고, 윈도우가 닫혔거나 만료되었다면 다시 `enroll open`을 실행하세요.

**새 배포에서 등록 암호를 찾을 수 없음**
새 배포의 최초 시작 시 컨트롤러가 자동으로 2시간 등록 윈도우를 한 번 열며, 암호는 해당 로그(`Ctl.TcpSec-70`)와 함께 한 번만 출력됩니다. GUI 설정 페이지의 "등록 개방"에서도 확인할 수 있습니다. 윈도우가 닫혔거나 만료되었다면 다시 `enroll open`을 실행하세요.

**같은 노드가 IP를 바꾼 후 접속하지 못함**
컨트롤러는 "같은 노드 식별자가 다른 출발지 IP로 접속"(`duplicate_identity`)을 거부합니다. 보통 노드 디렉터리 전체를 다른 머신에 복사했거나, 노드의 출구 IP가 바뀐 경우에 나타납니다. 이는 인증서 도용을 방지하는 보호 메커니즘입니다: 원래 출구 IP를 복원하거나, 컨트롤러에서 `node revoke <UUID>`를 실행한 뒤 노드를 다시 등록하세요.

**인증서 `altnames` 불일치**
최초 등록 시 노드가 접속 주소를 자동 학습하여 인증서 SAN에 기록합니다. 그래도 오류가 나면 중간 리버스 프록시가 Host를 덮어썼는지 확인하세요.

**포트가 이미 사용 중**
`ctl.TcpSec.ListenPort`를 수정한 후 컨트롤러를 재시작하고, 노드 측의 `-controller`도 함께 수정합니다.

**API / MCP에 기본적으로 접속하지 못함**
HTTP API와 MCP 서비스는 기본적으로 꺼져 있으므로 설정이나 GUI에서 먼저 켜야 합니다. MCP는 자가 서명 인증서를 사용하므로 클라이언트에서 "TLS 검증 무시"를 켜거나, "설정 > API 설정"에서 HTTP 평문 접근을 활성화하세요.

**데이터베이스 전환**
`ctl.DBConf.DatabaseType`을 `mysql` 또는 `postgres`로 바꾸고 연결 정보를 기입합니다. 데이터베이스가 없으면 자동으로 만들어지며, 계정에는 데이터베이스 생성 권한이 필요합니다.

**CLI 출력 언어**
기본값은 설정 또는 시스템 언어를 따르며, 환경 변수 `TSS_CLI_LANG=cn|en`으로 강제 지정할 수 있습니다.

## 컴플라이언스 성명

- 본 소프트웨어는 전문 보안 테스트 도구이며, **명시적인 서면 승인을 받은 보안 테스트 환경에서만 사용할 수 있습니다**(기업 내부 보안 평가, 승인된 관통 테스트, CTF와 교육 실습 등).
- 승인 없이 어떠한 컴퓨터 정보 시스템에도 스캐닝·탐지·관통 테스트를 수행하면 《중화인민공화국 사이버보안법》《중화인민공화국 데이터보안법》《중화인민공화국 형법》 등 관련 법률을 위반할 수 있습니다.
- 사용자는 승인된 범위 내에서 본 도구를 사용해야 하며 자신의 사용 행위에 책임을 집니다. 부적절한 사용으로 인한 결과는 사용자가 부담합니다.
- 최초 실행 시 《사용자 약관》과 《개인정보 처리방침》에 동의해야 하며, 약관 내용은 공식 웹사이트 <https://www.xsssql.com>에서 볼 수 있습니다.

## 라이선스

<!-- TODO: 저장소에 현재 LICENSE 파일이 포함되어 있지 않습니다. 실제 라이선스 조건을 여기에 기술하세요. -->
