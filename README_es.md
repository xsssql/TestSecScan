<div align="center">

[English](README.md) | **[简体中文](README_cn.md)** | [日本語](README_ja.md) | [한국어](README_ko.md) | [Русский](README_ru.md) | Español

</div>

<div align="center">

# TestSecScan

**Sistema distribuido de escaneo de vulnerabilidades**

Escaneo de vulnerabilidades web y de hosts · Agente de penetración con IA · Auditoría de código · SCA · Automatización con MCP

[Descargar versión](https://github.com/xsssql/TestSecScan/releases)
· [Inicio rápido](#inicio-rápido)
· [Despliegue distribuido](#despliegue-distribuido)
· [Integración y automatización](#integración-y-automatización)
· [Compilar desde el código fuente](#compilar-desde-el-código-fuente)

</div>

> Esta herramienta solo puede usarse en escenarios de pruebas de seguridad con autorización explícita por escrito. Lea el [Aviso de cumplimiento](#aviso-de-cumplimiento) al final de este documento antes de usarla.
> Todos los objetivos de escaneo de las capturas son entornos de prueba.

## Índice

- [Introducción](#introducción)
- [Vista previa de la interfaz](#vista-previa-de-la-interfaz)
- [Arquitectura general](#arquitectura-general)
- [Características](#características)
- [Inicio rápido](#inicio-rápido)
- [Descripción de nodos y componentes](#descripción-de-nodos-y-componentes)
- [Despliegue distribuido](#despliegue-distribuido)
- [Integración y automatización](#integración-y-automatización)
- [Plantillas POC](#plantillas-poc)
- [Compilar desde el código fuente](#compilar-desde-el-código-fuente)
- [Actualizaciones](#actualizaciones)
- [Preguntas frecuentes](#preguntas-frecuentes)
- [Aviso de cumplimiento](#aviso-de-cumplimiento)

## Introducción

TestSecScan es un sistema distribuido de escaneo de vulnerabilidades compuesto por cuatro partes: un **controlador, una GUI de escritorio, nodos de escaneo y un agente de penetración con IA**.

Reúne en un mismo sistema de tareas la recolección de activos web, el escaneo de vulnerabilidades con POC, la identificación de puertos y servicios de hosts, el fingerprinting, la auditoría de código, el análisis de componentes SCA, la verificación de penetración con IA y la exportación de informes. La GUI se encarga de la interacción y la presentación; el controlador, de la planificación y los datos; los nodos de escaneo y el agente de IA ejecutan el trabajo — los tres pueden desplegarse en máquinas distintas para escalar horizontalmente. El sistema también ofrece API HTTP e interfaz MCP (Model Context Protocol), lo que facilita integrarlo en pipelines CI/CD o pilotarlo con un agente LLM.

**Puntos destacados**

- **Arquitectura distribuida**: el controlador coordina todo de forma centralizada; los nodos y los agentes de IA pueden desplegarse en varias máquinas. Los componentes se comunican por mTLS (TLS 1.3 + HTTP/2 con autenticación mutua), con certificados emitidos y renovados automáticamente.
- **POC en múltiples formatos**: plantillas YAML, Go (carga en caliente) y WASM (en sandbox); una biblioteca POC integrada de más de diez mil entradas; edición en línea, pruebas unitarias y distribución mediante la tienda de POC.
- **Escaneo web y de hosts**: el lado web cubre el escaneo activo con POC, crawlers, captura de tráfico pasiva mediante proxy, fingerprinting y coincidencia de versiones; el lado de hosts cubre el escaneo de puertos, identificación de servicios, vulnerabilidades de componentes y pruebas de credenciales débiles.
- **Agente de penetración con IA**: verificación de penetración estilo ReAct impulsada por modelos de lenguaje que avanza de "encontré una vulnerabilidad" a "explotabilidad confirmada", con informes a nivel de tarea.
- **Auditoría de código y SCA**: coincidencia por reglas + análisis de taint interprocedural con AST + comparación de vulnerabilidades de dependencias (SCA).
- **Amigable con la automatización**: API HTTP, compuertas de escaneo CI/CD, servicio MCP (más de 200 herramientas).
- **Interfaz bilingüe**: interfaz, registros y ayuda de línea de comandos en chino e inglés.

## Vista previa de la interfaz

| | |
|---|---|
| <img src="docs/images/overview.png" alt="Vista general del sistema"> | <img src="docs/images/task-template.png" alt="Nueva tarea web: plantilla de escaneo"> |
| Vista general del sistema | Nueva tarea web: elección de plantilla de escaneo |
| <img src="docs/images/scan-result.png" alt="Resultados del escaneo"> | <img src="docs/images/vuln-detail.png" alt="Detalle de vulnerabilidad"> |
| Resultados (árbol de coincidencias en tiempo real + detalle de tarea) | Detalle de vulnerabilidad (mensajes de solicitud / respuesta) |
| <img src="docs/images/host-scan.png" alt="Escaneo de hosts"> | <img src="docs/images/ai-agent.png" alt="Agente de penetración con IA"> |
| Escaneo de hosts: plantillas integradas | Agente de IA: progreso de sesión e historial de tareas |

<details>
<summary>Más capturas (clic para expandir)</summary>

| | |
|---|---|
| <img src="docs/images/task-list.png" alt="Lista de tareas"> | <img src="docs/images/task-advanced.png" alt="Ajustes avanzados"> |
| Lista de tareas | Nueva tarea web: ajustes avanzados |
| <img src="docs/images/passive-proxy.png" alt="Ajustes del proxy pasivo"> | <img src="docs/images/poc-list.png" alt="Lista de plantillas POC"> |
| Proxy pasivo, escucha de puertos y listas de permitidos/bloqueados | Lista de plantillas POC |
| <img src="docs/images/host-vuln-template.png" alt="Editor de plantillas de vulnerabilidades de host"> | <img src="docs/images/poc-store.png" alt="Tienda de POC"> |
| Editor de plantillas de vulnerabilidades de host | Tienda de POC |
| <img src="docs/images/fingerprint.png" alt="Fingerprinting"> | <img src="docs/images/ca-rules.png" alt="Reglas de auditoría de código"> |
| Fingerprinting | Reglas de auditoría de código |
| <img src="docs/images/sca-lib.png" alt="Biblioteca de componentes SCA"> | <img src="docs/images/cve-lib.png" alt="Biblioteca de vulnerabilidades CVE"> |
| Biblioteca de componentes SCA | Biblioteca de vulnerabilidades CVE |
| <img src="docs/images/ai-prompts.png" alt="Configuración de grupos de prompts"> | <img src="docs/images/mcp.png" alt="Interfaz MCP"> |
| Agente de IA: configuración de grupos de prompts | Interfaz MCP |
| <img src="docs/images/brute.png" alt="Fuerza bruta"> | <img src="docs/images/stress-report.png" alt="Informe de prueba de estrés"> |
| Fuerza bruta: paquetes y variables | Informe de prueba de estrés |
| <img src="docs/images/plugin-store.png" alt="Tienda de plugins"> | <img src="docs/images/plugin-config.png" alt="Configuración de plugins integrados"> |
| Tienda de plugins | Configuración de plugins integrados |
| <img src="docs/images/path-scan.png" alt="Diccionarios de escaneo de directorios"> | <img src="docs/images/encoding.png" alt="Codificación / decodificación"> |
| Diccionarios de escaneo de directorios | Codificación / decodificación |

</details>

## Arquitectura general

```
GUI de escritorio   TestSecScanGui          Orquestación de tareas, presentación de resultados, ajustes del sistema; solo se conecta al controlador, no escanea
      │  mTLS (TLS 1.3 + HTTP/2 con autenticación mutua), puerto predeterminado 8812
      ▼
Controlador         TestSecController       Cola y planificación de tareas, base de vulnerabilidades y resultados, emisión de certificados, API HTTP, servicio MCP
      │
      ├─ mTLS ──▶  Nodos de escaneo (TestSecScanClient, desplegables en varias máquinas)
      │            Ejecutan POC / crawler / proxy pasivo / escaneo de hosts
      │
      ├─ mTLS ──▶  Agentes de penetración IA (TestSecScanAiAgent, desplegables en varias máquinas)
      │            Verificación de vulnerabilidades con LLM, auditoría de código, SCA
      │
      └─ HTTPS ─▶  Servicio en la nube oficial (TestSecVulnService, opcional)
                   Tiendas de POC / plugins, sincronización de bases, plataforma de conexión inversa, actualizaciones en línea
```

| Componente | Directorio del proyecto | Ejecutable | Responsabilidad |
|---|---|---|---|
| GUI de escritorio | `TestSecScanGui` | `TestSecScan` | Aplicación de escritorio Electron + Vue 3 para interacción y presentación; en modo autónomo lanza el controlador, nodo y agente locales |
| Controlador | `TestSecController` | `TestSecController` | Núcleo del sistema: registro y certificados, cola y planificación de tareas, almacenamiento de vulnerabilidades y resultados, biblioteca POC, API HTTP, servicio MCP |
| Nodo de escaneo | `TestSecScanClient` | `TestSecScanClient` | Ejecuta el trabajo real: escaneo web / de hosts, crawling, proxy pasivo, fuerza bruta y pruebas de estrés |
| Agente de penetración IA | `TestSecScanAiAgent` | `TestSecScanAiAgent` | Ejecuta sesiones de penetración IA, auditoría de código y análisis SCA |
| Actualizador | `TestSecScanUpdater` | `TestSecScanUpdater` | Ejecutor de reemplazo de programa para la versión portable y las actualizaciones en línea |

Mecanismos de comunicación y seguridad:

- El controlador es también una CA integrada. En el primer registro, los nodos, la GUI y los agentes de IA generan claves y solicitan certificados automáticamente — **no hace falta copiar certificados desde el controlador**; tras el registro, cada componente se comunica con su propio certificado.
- Vigencia de los certificados: nodos 30 días, CA 10 años, servidores 5 años; renovación automática cuando quedan menos de 7 días.
- Las frases de registro comienzan con `tss1_`; el controlador solo guarda su hash. Admite ventanas de registro (por defecto 2 horas, hasta 24) y tokens de registro de larga duración (por defecto 90 días, restringibles a los roles `gui` / `scan` / `ai`).
- Admite una ventana de registro sin frase (fija de 10 minutos) y listas blancas de IP de origen (`ctl.AllowSourceIPs`).

## Características

### Escaneo web

- **Recolección de objetivos**: añade URL manualmente (HTTP / WebSocket / SSE) o captura el tráfico del navegador mediante el proxy pasivo; en la pestaña "Paquetes interceptados" puedes interceptar y modificar las solicitudes capturadas.
- **Escaneo POC**: ejecuta por plantilla de escaneo o por una lista curada de POC, con exclusión de POC específicas; coincidencia de versiones opcional contra la base CVE local.
- **Crawler e incremental**: crawler automático (profundidad 1–10), escaneo incremental, tareas programadas.
- **Identificación de activos**: filtrado de fingerprints de sitios web y sondeo activo de fingerprints, coincidencia de versiones, detección de información sensible en tiempo real.
- **Control de alcance**: listas de dominios permitidos/bloqueados, reglas de coincidencia y reemplazo, cookies y cabeceras personalizadas, Hosts, alcance de escaneo restringido, configuración de omisión.
- **Planificación**: escaneo distribuido multinode, prioridades de escaneo, control de concurrencia / timeout / reintentos.

### Escaneo de hosts

- Objetivos: IP, dominios, rangos CIDR y URL; se pueden excluir objetivos y puertos.
- Escaneo de puertos TCP / SYN, comprobación de vida con ping y ARP, captura de banners e identificación de servicios.
- Plantillas integradas de escaneo de hosts: TOP100 rápido, estándar de puertos comunes, profundo de todos los puertos, fingerprint de servicios web, credenciales débiles de intranet, escaneo directo sin ping, TOP1000 estándar, etc.
- Sondeo de plantillas de componentes de host con coincidencia de rangos de versiones CVE; intentos opcionales de credenciales débiles (Redis, FTP, MongoDB, Memcached, HTTP Basic) y sondeo de componentes UDP (DNS, SNMP, NTP).

### Fingerprinting

Tarea independiente de fingerprinting que siempre sondea la página principal, `favicon.ico` y `robots.txt`, con sondeo profundo opcional. La biblioteca de reglas se organiza en siete dimensiones `lang` / `app` / `server` / `os` / `waf` / `cdn` / `device`, incluye unas 12 000 reglas y admite reglas personalizadas con interruptores de activación.

### Plantillas POC

- Lista de plantillas, tienda de POC, gestión de plantillas de escaneo.
- Editor integrado de plantillas web, editor de plantillas de host, proyectos de plantillas Go y WASM, además de la "verificación de prueba" individual.
- Metadatos: severidad, CVE, CWE, CVSS, componentes afectados, textos multilingües; las plantillas pueden firmarse y distribuirse por la tienda.

### Auditoría de código y SCA

- Sube un paquete de código fuente (`.zip` / `.rar` / `.7z` / `.tar.gz` / `.gz`); el agente de IA realiza la auditoría.
- Coincidencia por reglas (regex / palabras clave múltiples + filtro de rutas) + análisis de taint interprocedural con AST; soporta PHP, Python, Java, JavaScript / TypeScript, Go, C / C++, C#, Ruby y más.
- SCA: analiza los manifiestos de dependencias del paquete y los compara con la base de vulnerabilidades SCA sin conexión.
- Los hallazgos pueden clasificarse por severidad y estado, añadirse a listas de supresión, convertirse en sugerencias de corrección con IA o construirse en POC de forma masiva.

### Agente de penetración con IA

- **Gestión de nodos**: consulta la carga de CPU / memoria de los agentes en línea; ejecución automática o en un nodo elegido.
- **Sesiones**: clic derecho "Análisis IA" sobre una vulnerabilidad en los resultados inicia una sesión de verificación; admite conversación libre y autocomprobación de configuración; se pueden ver el progreso y los informes, y seguir preguntando tras finalizar.
- **Configurable**: grupos de prompts, biblioteca de habilidades, herramientas integradas, invocación de herramientas externas, diagramas de flujo de ingeniería.
- **Restricciones de seguridad**: modo seguro, confirmación de acciones peligrosas, firma de herramientas externas.
- **Acceso a modelos**: compatible con los protocolos OpenAI Chat Completions, OpenAI Responses y Anthropic Messages, con BaseURL personalizable.

### Otras herramientas

- **Plataforma de conexión inversa**: registros de callback DNSLog, ICMP, TCP y UDP, con dominios temporales y escucha de puertos.
- **Replay de paquetes y fuerza bruta**: fuerza bruta HTTP estilo Intruder con modos cluster bomb (producto cartesiano) y pitchfork, y detección de palabras clave de acierto.
- **Pruebas de estrés**: tres modelos de carga (concurrencia fija, velocidad fija, volumen total fijado), con KPI, distribución de errores y detalle por solicitud.
- **Escaneo de directorios**: gestión de plantillas de diccionarios y escaneo.
- **Hooks globales**: reglas de captura de tráfico por palabra clave, con vista del tráfico coincidente.
- **Plugins dinámicos**: tienda de plugins, permisos sandbox por directorio de plugin, firma local en el controlador.
- **Exportación de informes**: HTML / Markdown / Word / PDF.

## Inicio rápido

### Descarga e instalación

Ve a [Releases](https://github.com/xsssql/TestSecScan/releases) y descarga el paquete para tu plataforma:

| Plataforma | Paquete | Notas |
|---|---|---|
| Windows x64 / x86 | `TestSecScan-<versión>-x64-setup.exe`, `-ia32-setup.exe` | Instalador NSIS con asistente, directorio de instalación opcional |
| Windows | `TestSecScan-<versión>-windows-amd64-portable.zip` | Portable, descomprimir y usar |
| Linux amd64 / arm64 | `TestSecScan-<versión>-linux-<arqu>-portable.zip` | Portable; tras descomprimir, ejecuta el lanzador `testsecscan.sh` |
| macOS amd64 / arm64 | `TestSecScan-<versión>-darwin-<arqu>-portable.zip` | Portable (paquete sin firmar) |

Los nombres de archivo dependen de lo que se publique realmente en la página de Releases. El paquete ya incluye el controlador, el nodo de escaneo, el agente de IA y el actualizador — no hacen falta descargas adicionales. Estructura de la raíz de instalación:

```
<raíz de instalación>/
├─ TestSecScan                 # GUI de escritorio
├─ Controller/                 # Controlador (CtlConfig/ configuración y datos, log/ registros)
├─ ScanNode/                   # Nodo de escaneo (ScanConfig/ configuración)
├─ AiAgent/                    # Agente IA (AiConfig/ configuración)
└─ TestSecScanUpdater          # Actualizador
```

Entorno de ejecución: Windows 10 o superior, o distribuciones Linux / macOS habituales; la aplicación de escritorio se basa en Electron 42.

### Modo autónomo (predeterminado)

1. Inicia la GUI, lee y acepta el Acuerdo de usuario y la Política de privacidad.
2. El modo autónomo es el predeterminado: la GUI lanza automáticamente el controlador, el nodo y el agente locales, sin configuración manual.
3. En el primer arranque la interfaz muestra la guía de "Inicio rápido"; puedes reabrirla en cualquier momento desde el menú "Acerca de".

### Tu primer escaneo web

El flujo recomendado integrado (captura pasiva de tráfico):

1. **Inicia la escucha pasiva**: abre "Nueva tarea web", entra en "Ajustes de tarea > Escucha de puertos de tráfico pasivo" y pulsa "Iniciar".
2. **Instala el certificado raíz**: pulsa "Instalar certificado raíz automáticamente" para instalar el certificado raíz MITM en la máquina del nodo de escaneo. Es requisito para proxyar tráfico HTTPS.
3. **Apunta el navegador al proxy**: configura el proxy del navegador con la dirección de escucha, puerto por defecto `8890`.
4. **Marca las URL a escanear**: cambia a la pestaña "Escanear URLs" y marca las URL (también puedes añadirlas manualmente aquí).
5. **Guarda e inicia**: elige una plantilla en "Ajustes de tarea 2", pon el nombre de la tarea en "Ajustes avanzados" y pulsa "Guardar e iniciar".
6. **Consulta los resultados**: abre la "Lista de tareas", clic derecho sobre la tarea y elige "Ver resultados del escaneo".

Si solo necesitas escanear URL conocidas, sáltate los pasos 1–3: añade las URL en la pestaña "Escanear URLs" y guarda e inicia.

### Escanear un host

Abre "Escaneo de hosts y web > Escaneo de hosts", introduce los objetivos (IP / CIDR / dominio / URL, mezclados y pegando varias líneas), elige las plantillas y ajustes necesarios y pulsa "Guardar e iniciar" o "Añadir tarea programada".

### Usar el agente de penetración IA

1. En "Agente de penetración IA > Ajustes", configura tu proveedor de modelos (compatible con OpenAI / Anthropic, BaseURL personalizable).
2. Confirma que hay un nodo en línea visible en la parte superior del panel.
3. Clic derecho sobre una vulnerabilidad en "Resultados del escaneo" y elige "Análisis IA" para iniciar una sesión de verificación; consulta el progreso y los informes en el panel "Agente de penetración IA".

## Descripción de nodos y componentes

### Controlador `TestSecController`

El controlador es el núcleo del sistema, no depende de la GUI y puede ejecutarse solo desde la línea de comandos (ideal para servidores o contenedores).

```bash
TestSecController            # iniciar sin argumentos
TestSecController --help     # ver la ayuda
```

Iniciar sin argumentos ejecuta el controlador; el resto de comandos de administración están en la tabla siguiente (los parámetros aceptan `--flag value` o `--flag=value`).

Comandos de administración habituales:

| Comando | Efecto |
|---|---|
| `TestSecController -reg` | Inicia el controlador y abre una ventana de registro sin frase de 10 minutos (solo al iniciar; si ya está en ejecución, sale) |
| `TestSecController enroll open [--hours 2] [--countdown 10] [--max-uses 0] [--no-start]` | Abre una ventana de registro y genera una frase; `--hours` hasta 24, `--countdown 0` sin espera, `--max-uses` limita los nodos registrables, `--no-start` solo genera la frase |
| `TestSecController enroll close` | Cierra la ventana de registro y revoca su frase (los nodos ya registrados no se ven afectados) |
| `TestSecController token new [--role gui\|scan\|ai] [--days 90] [--countdown 10] [--max-uses 0] [--no-start]` | Genera un token de registro de larga duración; `--role` vacío significa cualquier rol |
| `TestSecController token list` | Lista los tokens (sin texto en claro) |
| `TestSecController token revoke <ID>` | Revoca un token (los nodos ya registrados no se ven afectados) |
| `TestSecController node list` | Muestra el registro de nodos |
| `TestSecController node revoke <UUID>` | Revoca el certificado de un nodo; ya no podrá renovar / reconectar |
| `TestSecController ca info` | Muestra las huellas del certificado CA y el directorio PKI |

Notas:

- La frase impresa por `enroll open` **se muestra solo una vez** — cópiala de inmediato. Por defecto el controlador arranca tras una cuenta atrás de 10 segundos; si ya está en ejecución, el cambio aplica en caliente, sin reiniciar.
- El idioma de la CLI se puede forzar con la variable de entorno `TSS_CLI_LANG=cn|en`; por defecto sigue la configuración o el idioma del sistema.

Configuración principal (`Controller/CtlConfig/CtlConfig.yaml`, generada en el primer arranque, todas las opciones documentadas en chino; al arrancar solo se completan las entradas faltantes, nunca se sobrescriben los valores existentes):

| Clave | Valor por defecto | Descripción |
|---|---|---|
| `ctl.TcpSec.ListenPort` | `0.0.0.0:8812` | Puerto de acceso de nodos / GUI / agentes (mTLS); si está ocupado, sube automáticamente |
| `ctl.api.enabled` | `false` | Si el servicio de API HTTP está habilitado |
| `ctl.api.listen` | `:8443` | Dirección de escucha de la API HTTP / MCP |
| `ctl.api.httpEnabled` | `false` | Si el mismo puerto acepta también HTTP en claro |
| `ctl.api.mcp.enabled` | `false` | Si MCP está habilitado (el endpoint por defecto es `/mcp`) |
| `ctl.AllowSourceIPs` | vacío | Lista blanca global de IP de origen (IP individuales o CIDR), compartida por acceso de nodos, tráfico pasivo y API; vacío permite todo |
| `ctl.ScanningRange` | vacío | Alcance de escaneo restringido por defecto, evita escaneos fuera de alcance |
| `ctl.DBConf.DatabaseType` | `sqlite` | Tipo de base de datos: `sqlite` (por defecto) / `mysql` (5.6.5+) / `postgres` (9.6+) |
| `ctl.intranetDeploy` | `false` | `true` para despliegue en intranet: sin conexión al servicio en la nube oficial ni descarga de contenido en la nube |
| `Language` | según el sistema | Idioma de interfaz y registros: `cn` / `en` |

Otros archivos relacionados: grupos de prompts / biblioteca de habilidades / grupos de proveedores en `CtlConfig/ai/*.json`; configuración individual de cada nodo en `CtlConfig/nodes/<UUID del nodo>.yaml`; la CA integrada y los certificados en `certs/tcpsec`.

### Nodo de escaneo `TestSecScanClient`

```bash
# Inicia tras escribir la dirección del controlador y la frase de registro
TestSecScanClient -controller <IP del controlador>:8812 -token <frase de registro>
```

También puedes escribir los valores en `ScanConfig/ScanConfig.yaml` y arrancar directamente: `scan.ControllerAddr` (dirección del controlador, vacío → `127.0.0.1:8812`), `scan.TcpSec.EnrollToken` (frase de registro), `scan.TcpSec.CertDir` (directorio de certificados, por defecto `certs/scannode`). Los argumentos distintos de `-controller` y `-token` se ignoran.

El nodo de escaneo realiza el trabajo real: escaneo POC, crawling, proxy pasivo e intercepción de tráfico, sondeo de puertos y componentes de host, sondeo de fingerprints, fuerza bruta y pruebas de estrés.

### Agente de penetración IA `TestSecScanAiAgent`

```bash
TestSecScanAiAgent -controller <IP del controlador>:8812 -token <frase de registro>
```

Archivo de configuración: `AiConfig/AiAgent.yaml` con `ai.ControllerAddr`, `ai.TcpSec.EnrollToken`, `ai.TcpSec.CertDir` (por defecto `certs/aiagent`). El agente es Go puro (`CGO_ENABLED=0`) y se puede compilar en cruz; no incorpora modelos — los aporta el proveedor configurado.

### GUI de escritorio

La GUI tiene dos modos de ejecución, controlado por `config.SingleModeConfig.RunMode` en `GuiConfig/config.yaml`; los cambios surten efecto en el siguiente arranque:

| Modo | Valor | Comportamiento |
|---|---|---|
| Autónomo (predeterminado) | `single` | Al arrancar, lanza el controlador, nodo y agente locales |
| Distribuido | `distributed` | Solo se conecta a un controlador remoto; no lanza componentes locales |

Argumentos habituales: `--help` muestra la ayuda; `--debug` (equivalentes `-d`, `--no-components`, `--skip-components`, `--skip-nodes`, `--tss-debug`) inicia en modo depuración sin lanzar el controlador / nodo / agente locales, útil para trabajar solo en la interfaz. El atajo global `Ctrl+Shift+I` alterna las DevTools.

## Despliegue distribuido

### Cuándo usarlo

- Nodos de escaneo repartidos por distintos segmentos de red, para alcanzar los objetivos desde cerca.
- Más nodos para mayor concurrencia, o agentes de IA en máquinas con acceso a las API de LLM.
- Controlador sin GUI en un servidor, con varias personas conectándose por la GUI.

### Lista de puertos

| Puerto | Dirección | Propósito |
|---|---|---|
| 8812/TCP | nodos, GUI, agentes → controlador | Acceso al controlador (mTLS), corresponde a `ctl.TcpSec.ListenPort` |
| 8443/TCP | clientes API / MCP → controlador | API HTTP y MCP (desactivado por defecto; escucha al activarse) |
| 8890/TCP | navegador → nodo de escaneo | Escucha del proxy pasivo (por tarea, editable en la interfaz) |
| 443/TCP | controlador → servicio en la nube oficial | Tiendas, sincronización de bases, actualizaciones (opcional; no se conecta en modo intranet) |

### Pasos de despliegue

**Paso 1: genera la frase de registro en la máquina del controlador**

```bash
# Opción A: abre una ventana de registro y genera la frase (por defecto 2 horas), después inicia el controlador
TestSecController enroll open

# Opción B: inicia el controlador con una ventana sin frase de 10 minutos
# (durante la ventana, los nodos solo necesitan la IP + puerto del controlador)
TestSecController -reg
```

El terminal imprime primero la frase de registro (empieza por `tss1_`) y el comando de registro del nodo, **la frase se muestra solo una vez** — cópiala de inmediato. Una misma frase puede registrar varios nodos mientras sea válida.

**Paso 2: registra y arranca en las máquinas de los nodos**

```bash
# Nodo de escaneo
TestSecScanClient -controller <IP del controlador>:8812 -token <frase de registro>

# Agente de penetración IA
TestSecScanAiAgent -controller <IP del controlador>:8812 -token <frase de registro>
```

En el primer registro, los nodos generan claves y solicitan certificados automáticamente — no hace falta copiar certificados del controlador; tras el registro usan su propio certificado y dejan de depender de la frase.

**Paso 3: conectar la GUI (opcional)**

En la GUI abre "Ajustes > Configuración de ejecución > Configuración del modo de ejecución > Modo distribuido", rellena IP, puerto y frase del controlador y pulsa "Registrar en el controlador". La GUI no necesita línea de comandos.

**Paso 4: verificación**

```bash
TestSecController node list      # registro de nodos
TestSecController ca info        # huellas del certificado CA
```

### Gestión diaria

- **Tokens de larga duración**: para registrar nodos con frecuencia, genera un token con `token new` (por defecto 90 días) y gestiónalo con `token list` / `token revoke <ID>`. Los tokens largos también valen para "Registrar en el controlador" de la GUI.
- **Eliminar nodos**: `node revoke <UUID>` revoca el certificado; el nodo ya no podrá renovar ni reconectar.
- **Restringir orígenes**: mete las IP o CIDR permitidas en `ctl.AllowSourceIPs`; vacío significa sin restricciones.
- **Cambiar puertos**: edita `ctl.TcpSec.ListenPort` y reinicia el controlador; actualiza `-controller` en los nodos.

### Despliegue sin GUI (servidores / CI)

El controlador no depende de la GUI y puede desplegarse solo:

1. Prepara el binario del controlador y ejecuta `TestSecController` directamente.
2. Activa la API en `CtlConfig/CtlConfig.yaml`: `ctl.api.enabled: true`, ajusta `ctl.api.listen` según convenga; activa `ctl.api.mcp.enabled` para MCP.
3. Cuentas de la API: el primer administrador es `admin`, con contraseña inicial aleatoria que se imprime una sola vez como ERROR en rojo en el **primer arranque** del controlador (busca "已创建初始管理员账号"). También puedes preconfigurar claves API en `ctl.api.auth.apiKeys` (se importan solo en el primer arranque).
4. Registra los nodos como arriba; después crea tareas y lee resultados vía API HTTP o MCP.

## Integración y automatización

### API HTTP

El servicio de API está desactivado por defecto. Activación: `ctl.api.enabled: true`, o en la GUI "Ajustes > Ajustes de API". La dirección de escucha por defecto es `:8443` (HTTPS, certificado autofirmado).

| Método de autenticación | Uso | Escenario |
|---|---|---|
| JWT | `Authorization: Bearer <token>`, obtenido vía `POST /api/v1/auth/login` | Interacción humana, scripts de corta vida |
| API Key | `X-Api-Key: tss-xxxxx`, creada en la GUI "Ajustes > Ajustes de API > API Key"; el texto en claro solo se muestra al crearla | Llamadas entre servicios, automatización de larga duración |

Cada endpoint tiene su propio código de permiso; la lista se ve en el editor de grupos de permisos de la GUI. La lista de endpoints está disponible vía `GET /api/v1/apidoc`, y todas las herramientas MCP también se pueden invocar con `POST /api/x/<nombre de herramienta>`.

```bash
BASE=https://127.0.0.1:8443

# Inicia sesión para obtener un JWT (añade -k con certificados autofirmados)
TOKEN=$(curl -sk $BASE/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"<contraseña>"}' | jq -r .data.token)

# Exporta un informe Word
curl -sk "$BASE/api/report/export" -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"TaskIde":"<ID de tarea>","Format":"docx","Lang":"cn"}' | jq -r .data.Data.Data | base64 -d > report.docx
```

### Compuerta CI/CD

Dos endpoints para pipelines: `POST /api/v1/ci/scan` crea una tarea de escaneo, y `GET|POST /api/v1/ci/gate` hace la comprobación de compuerta.

```bash
TSS_KEY=tss-xxxxxxxx

# Crea la tarea de escaneo (StartNow por defecto true: se encola y arranca de inmediato)
TASK=$(curl -sk -X POST "$BASE/api/v1/ci/scan" -H "X-Api-Key: $TSS_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"Urls":["https://staging.example.com"],"TaskName":"ci-main-1234"}')
TASKIDE=$(echo "$TASK" | jq -r '.data.TaskIde')

# Comprobación: FailOn es una lista separada por comas de critical/high/medium/low, por defecto critical,high
GATE=$(curl -sk "$BASE/api/v1/ci/gate" -H "X-Api-Key: $TSS_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"TaskIde":"'$TASKIDE'","FailOn":"critical,high"}')
echo "$GATE" | jq -r '.data.Finished, .data.Gate, .data.Reasons[]?'
# Consulta en bucle hasta .data.Finished=true; .data.Gate=pass significa aprobado
```

`Gate` toma los valores `pass` / `fail` / `pending`: mientras la tarea no termina devuelve `pending` con `Finished=false`; reintenta más tarde. Un ejemplo completo está en la GUI "Ajustes > Ajustes de API > Integración CI/CD".

### MCP

El servicio MCP se basa en Streamable HTTP (versión de protocolo `2025-06-18`) y expone la mayor parte de las capacidades del sistema como herramientas, cubriendo más de 20 dominios — tareas, vulnerabilidades, auditoría de código, mapeo de activos, penetración IA, nodos, POC, fingerprinting, plataforma de conexión inversa, fuerza bruta, pruebas de estrés, plugins, etc. — más de 200 herramientas en total.

| Elemento | Valor |
|---|---|
| Endpoint | `https://<IP del controlador>:8443/mcp` (autofirmado; el cliente debe omitir la verificación del certificado) |
| Autenticación | `X-Api-Key: <API Key>` o `Authorization: Bearer <JWT>` |
| Permisos | quien llama necesita los códigos `mcp:read` / `mcp:write`; las herramientas de escritura requieren `mcp:write` |
| Transporte | admite flujos SSE de bajada (push del servidor y notificaciones de progreso) |

Activación: en la página "Interfaz MCP" de la GUI, activa "Habilitar servicio MCP" y pulsa "Guardar y reiniciar servicio"; o habilita `ctl.api.mcp.enabled` en la configuración. Ejemplo de configuración de cliente:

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

## Plantillas POC

### Tipos de plantilla

| Tipo | Ubicación (bajo el directorio del controlador) | Notas |
|---|---|---|
| YAML | `poc/yaml/**/*.yaml` | Declarativo, describe pasos de petición y reglas de coincidencia; el grupo más numeroso |
| Go | `poc/go/<VulnIde>.go` | Carga en caliente por el intérprete, ideal para lógica de verificación compleja |
| WASM | `poc/wasm/` | Se ejecuta en sandbox; debe firmarse antes de cargarse |

### Ejemplo de plantilla YAML

Plantilla integrada "JBoss JMX Console sin autenticación" (extracto):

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
    Remark: Entrada de la consola de gestión JMX de JBoss 4/5/6; accesible directamente sin autenticación
  - Method: GET
    Url: /web-console/
MatchRules:
  - MatchType: text             # text / regex / hex / status / expr / time / similarity / oob
    ResponseIndex: -100         # -100 = cualquier respuesta, -1 = la última, 0..n = respuesta de la petición n
    Target: body
    Condition: contains_any     # contains / not_contains / equals / contains_any / regex, etc.
    Content: |-
      JMX Agent View
      JMX Management Console
      HtmlAdaptor
    Logic: and
```

En `Url` se pueden usar marcadores como `{{BaseURL}}`, `{{scheme}}` / `{{host}}` / `{{port}}`; por categoría hay plantillas de vulnerabilidades web y de vulnerabilidades de host (estas últimas las impulsan las sondas de componentes y añaden análisis de protocolo y reglas de rangos de versiones CVE).

### Flujo de trabajo recomendado

1. Escribe plantillas en el editor de la página "Lista de plantillas POC", u obtén otras hechas en la "Tienda de POC".
2. Usa la "Verificación de prueba" para una prueba individual contra el objetivo.
3. Al crear una tarea, selecciona unas cuantas POC para un escaneo dirigido (el parámetro `PocIds` en API / MCP) o guárdalas como plantilla de escaneo para reutilizarlas.

## Compilar desde el código fuente

### Composición del repositorio

| Directorio | Descripción | Código abierto |
|---|---|---|
| `TestSecScanGui` | GUI de escritorio (Electron + Vue 3 + TypeScript) | Sí |
| `TestSecScanClient` | Nodo de escaneo | Sí |
| `TestSecScanAiAgent` | Agente de penetración IA | Sí |
| `TestSecTcpSec` | Biblioteca compartida: transporte mTLS, certificados, ayuda de CLI | Sí |
| `TestSecScanUpdater` | Ejecutor de reemplazo para actualizaciones | Sí |
| `TestSecBuild` | Herramienta de compilación de versiones | Sí |
| `TestSecController` | Controlador | No (se entrega como binario en los paquetes) |
| `TestSecVulnService` | Servicio en la nube oficial | No |

El controlador y el servicio en la nube oficial no están en el repositorio de código abierto. El controlador se entrega como binario con los paquetes oficiales (incluido en el instalador de la GUI), de modo que **usar el paquete oficial te da la funcionalidad completa**. Al compilar tú mismo desde este repositorio, la herramienta de compilación omite automáticamente los componentes que falten: puedes compilar el nodo, el agente de IA, el actualizador y la GUI, pero el paquete de la GUI que compiles no incluirá un controlador — usa el paquete oficial para la experiencia autónoma completa; un nodo o agente compilado por ti puede registrarse en un controlador existente.

### Entorno de compilación

| Dependencia | Versión | Notas |
|---|---|---|
| Go | 1.26+ | El workspace `go.work` declara `go 1.26.0`; todos los componentes son Go puro (`CGO_ENABLED=0`) y se pueden compilar en cruz desde cualquier host |
| Node.js | ≥ 22.6 | Solo para compilar la GUI |
| pnpm | 11.22.0 | Gestor de paquetes del proyecto GUI |
| Xcode Command Line Tools | — | Solo al compilar la GUI en un host macOS |

```bash
go env -w GOPROXY=https://goproxy.cn,direct   # configura un proxy de módulos si lo necesitas
```

### Usar TestSecBuild (recomendado)

`TestSecBuild` localiza la raíz del repositorio subiendo desde el directorio actual hasta encontrar `go.work`; compila los binarios del controlador, nodo, agente de IA y actualizador, además de la versión instalable / portable de la GUI, y organiza los artefactos.

```bash
cd TestSecBuild
go run . --version 1.4.0 --list                 # previsualiza qué objetivos compilaría esta ronda (sin compilar)
go run . --version 1.4.0                       # completo: todos los objetivos producibles en este host
go run . --version 1.4.0 --skip-gui            # solo los binarios Go (nodo / agente / actualizador, etc.)
go run . --version 1.4.0 --targets windows/amd64     # solo los artefactos de esa plataforma
go run . --version 1.4.0 --targets gui/windows/amd64 # solo la GUI (incluye automáticamente los componentes Go de esa plataforma)
go run . --version 1.4.0 --out D:/out          # raíz de artefactos personalizada
```

Estructura de los artefactos:

```
release/<versión>/<componente>/<os>/<arch>/<form>/
  controller/windows/amd64/binary/TestSecController.exe   # con su .sha256.txt al lado
  gui/windows/amd64/portable/*.zip                         # portable
  gui/windows/amd64/installer/*.exe                        # instalador NSIS
```

Los binarios Go cubren 7 objetivos: Windows amd64 / 386 / arm64, Linux amd64 / arm64, macOS amd64 / arm64. Los artefactos de la GUI para Windows (instalador + portable) y el portable de Linux se pueden compilar en hosts Windows o Linux; **los paquetes macOS solo se pueden compilar en un host macOS** y, en otros hosts, aparecen en el resumen SKIP final.

### Compilar un componente manualmente

```bash
# Nodo de escaneo
cd TestSecScanClient && CGO_ENABLED=0 go build -o TestSecScanClient ./cmd

# Agente de penetración IA
cd TestSecScanAiAgent && CGO_ENABLED=0 go build -o TestSecScanAiAgent ./cmd
```

### Desarrollo de la GUI

```bash
cd TestSecScanGui
pnpm install
pnpm dev      # iniciar en modo desarrollo
pnpm build    # vite build + electron-builder
pnpm test     # pruebas unitarias
```

En modo desarrollo no se lanzan el controlador / nodo / agente locales, y las DevTools se abren por defecto (se pueden desactivar en "Ajustes > Configuración de ejecución > Modo desarrollador"). Para depurar los tres componentes juntos usa los argumentos `--components` / `--with-components`, o apunta la variable de entorno `TSS_COMPONENTS_DIR` a un directorio de componentes.

## Actualizaciones

- **Actualización en línea**: comprueba y aplica actualizaciones en la página "Actualización" de la GUI. El manifiesto de actualización procede del servicio en la nube oficial con verificación de firma; el controlador lo reenvía a todos los componentes, y la GUI admite el autoreemplazo local (desactívalo con `selfpush.enabled: false`).
- **Actualización sin conexión**: renombra el zip portable del paquete de la versión a `TestSecScan-update.zip`, ponlo junto con su archivo de verificación `.sha256.txt` en la raíz de instalación y el actualizador hará el reemplazo.
- La base de datos se puede actualizar directamente desde la versión 1.4.2 (anterior a la llegada del escaneo de hosts) a la versión actual.

## Preguntas frecuentes

**El nodo informa "IP de origen no está en la lista blanca"**
Añade la IP (o CIDR) del nodo a `ctl.AllowSourceIPs`.

**El nodo no se registra**
Primero revisa el veredicto de "lista blanca de IP de origen" en el registro del controlador: si la lista no está vacía, solo se permiten las IP de la lista, y la IP de un nodo fuera de ella recibe `403 ip_not_allowed` — sin importar si `-reg` surtió efecto. Confirma también que la ventana de registro no haya caducado; si está cerrada o caducada, vuelve a ejecutar `enroll open`.

**Despliegue nuevo, no encuentro la frase de registro**
En el primer arranque de un despliegue nuevo, el controlador abre automáticamente una ventana de registro de 2 horas; la frase se imprime una vez con esa entrada del registro (`Ctl.TcpSec-70`) y también puede verse en la página de ajustes de la GUI, en "Registro abierto". Si la ventana está cerrada o caducada, vuelve a ejecutar `enroll open`.

**El mismo nodo no conecta tras cambiar de IP**
El controlador rechaza "la misma identidad de nodo conectando desde otra IP de origen" (`duplicate_identity`); suele ocurrir cuando el directorio completo del nodo se copió a otra máquina o cambió la IP de salida del nodo. Es un mecanismo de protección contra el uso indebido de certificados: restaura la IP de salida original, o ejecuta `node revoke <UUID>` en el controlador y registra el nodo de nuevo.

**El certificado reporta `altnames` que no coincide**
En el primer registro, el nodo aprende automáticamente la dirección de conexión y la escribe en el SAN del certificado. Si el error persiste, comprueba si un proxy inverso intermedio reescribe el Host.

**El puerto está ocupado**
Edita `ctl.TcpSec.ListenPort` y reinicia el controlador; actualiza `-controller` en los nodos.

**API / MCP no accesibles por defecto**
La API HTTP y MCP están desactivadas por defecto y deben activarse en la configuración o la GUI. MCP usa un certificado autofirmado — activa "ignorar verificación TLS" en el cliente, o habilita el acceso HTTP en claro en "Ajustes > Ajustes de API".

**Cambiar de base de datos**
Cambia `ctl.DBConf.DatabaseType` a `mysql` o `postgres` y rellena los datos de conexión; la base se crea automáticamente si no existe y la cuenta necesita permisos de creación de bases.

**Idioma de salida de la CLI**
Por defecto sigue la configuración o el idioma del sistema; se puede forzar con la variable de entorno `TSS_CLI_LANG=cn|en`.

## Aviso de cumplimiento

- Este software es una herramienta profesional de pruebas de seguridad y **solo puede usarse en escenarios con autorización explícita por escrito** (evaluaciones de seguridad internas de empresas, pruebas de penetración autorizadas, CTF y laboratorios educativos).
- Escanear, sondear o hacer pruebas de penetración a cualquier sistema informático sin autorización puede infringir leyes como la Ley de Ciberseguridad de la República Popular China, la Ley de Seguridad de Datos de la República Popular China y el Código Penal de la República Popular China.
- Los usuarios deben asegurarse de usar la herramienta dentro del alcance autorizado y son responsables de sus propias acciones; las consecuencias del uso indebido las soporta el usuario.
- En el primer arranque debes aceptar el Acuerdo de usuario y la Política de privacidad, disponibles en <https://www.xsssql.com>.

## Licencia

<!-- TODO: el repositorio no incluye actualmente un archivo LICENSE; describe aquí los términos de licencia reales. -->
