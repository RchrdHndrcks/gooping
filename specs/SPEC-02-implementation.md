# SPEC-02: Implementation Plan — De Prototipo a MVP Funcional

## 1. Resumen de Estado Actual

El código está completo en superficie (todos los paquetes existen) pero
desconectado. El binario arranca, crea sesiones SQLite, loggea, y corre el
loop, pero no ejecuta ninguna acción real.

### 1.1 Lo que anda (wired + funcional)

| Componente | Estado |
|------------|--------|
| Config loading / validation | ✅ Funcional |
| SQLite DB + migrations + CRUD | ✅ Funcional |
| Git CLI wrapper | ✅ Funcional (checkout, commit, push, rebase, stash) |
| GitHub REST API client | ✅ Funcional (PRs, CI checks, comments) |
| Notifier (stdout / GitHub) | ✅ Funcional |
| Queue (DB-backed rebase + fix) | ✅ Funcional |
| Session lifecycle | ✅ Funcional (create, recover, complete, wind-down) |
| Loop detection | ✅ Funcional |
| PRStatusWatcher | ✅ Funcional (merged/closed detection) |

### 1.2 Lo que está armado pero desconectado

| Componente | Estado | Problema |
|------------|--------|----------|
| LLM providers (OpenAI, Anthropic) | ⚠️ Código completo | `NewOpenAI()` / `NewAnthropic()` nunca se llaman. `llm.Client` nunca se instancia. |
| Executor (ACT pipeline) | ⚠️ Código completo | `ExecuteAction()` nunca se llama. La generación de código, edición, sandbox, commit, push — todo existe pero nadie lo invoca. |
| Analyzer (SNIFF real) | ⚠️ Código completo | `engine.sniff()` es un stub de 10 líneas que solo lista archivos. `analyzer.Analyzer.Sniff()` con fingerprints y detección de cambios nunca se llama. |
| Sandbox (Docker verify) | ⚠️ Código completo | `sandbox.New()` se ejecuta pero `Verify()` nunca se llama. |
| Fingerprint (cambio detection) | ⚠️ Código completo | No hay callers. El analyzer que lo usaría está desconectado. |
| Edit (parser + applier) | ⚠️ Código completo | Solo se usa desde executor, que está muerto. |
| CIWatcher.LLM | ⚠️ Campo nil | CIWatcher recibe `nil` como LLM. Los diagnósticos de CI failure son strings hardcodeados. |
| Learning pipeline | ⚠️ Código completo | `LearningExtractor` nunca se instancia. `ReinjectLearnings()` corre pero no encuentra learnings. |
| Reviewer | ⚠️ Código completo | Nunca se construye ni se inicia. |

### 1.3 Lo que directamente no existe

| Ausencia | Impacto |
|----------|---------|
| Tests (`_test.go`) | Cero tests en todo el proyecto |
| Manejo de errores en recovery | `recoverAction` no resetea git state al fallar |
| `sleepWithContext` | Ya se agregó en el engine loop |
| `os.Exit(1)` en segundo SIGINT | Ya se agregó en main.go |

---

## 2. Plan de Implementación por Fases

Cada fase produce un PR mergeable y funcional por sí mismo.

---

### FASE 1: Wirear el LLM Provider

**Objetivo**: Que el engine cree un `llm.Client` real desde la config.

**Archivos a modificar**:
- `internal/engine/engine.go:New()`
- `internal/engine/engine.go` — agregar campo `LLM *llm.Client` a `Engine`

**Cambios**:

```go
// engine.go — New()
func New(cfg *spec.Config, dbPath string) (*Engine, error) {
    // ... existing code ...

    var llmClient *llm.Client
    providerName := strings.ToLower(cfg.LLM.Provider)
    var provider llm.ProviderInterface
    switch providerName {
    case "openai":
        p := llm.NewOpenAI()
        provider = p
    case "anthropic":
        p := llm.NewAnthropic()
        provider = p
    default:
        log.Printf("Unknown LLM provider %q, falling back to openai", providerName)
        p := llm.NewOpenAI()
        provider = p
    }
    llmClient = llm.NewClient(provider, cfg.LLM.Model, cfg.LLM.CheapModel, db)

    // Pasar llmClient a CIWatcher (antes pasaba nil)
    ciWatcher := observer.NewCIWatcher(
        parseDuration(cfg.Loop.CIPollInterval, 30*time.Second),
        githubClient, db, llmClient, notif,
    )

    // Agregar a Engine struct
    return &Engine{
        DB:      db,
        Agent:   ag,
        Config:  cfg,
        Sandbox: sb,
        LLM:     llmClient,
    }, nil
}
```

**Dependencias**: ninguna.
**Tests**: Verificar que `NewOpenAI()` y `NewAnthropic()` se llaman según el provider string.
**Riesgo**: Bajo. Los providers son stateless (toman API key de env vars).

---

### FASE 2: Wirear el Analyzer (SNIFF real)

**Objetivo**: Reemplazar `engine.sniff()` stub con `analyzer.Analyzer.Sniff()`.

**Archivos a modificar**:
- `internal/engine/engine.go` — `sniff()` method
- `internal/engine/engine.go:New()` — instanciar `analyzer.Analyzer`

**Cambios**:

```go
// engine.go — reemplazar sniff()
func (e *Engine) sniff(session *spec.Session) *spec.NavigationMap {
    navMap := e.Analyzer.Sniff(e.Agent.Git, e.Agent.Memory, session.ID)
    return navMap
}
```

Donde `e.Analyzer` es un `*analyzer.Analyzer` creado en `New()`:

```go
// engine.go — New()
import "github.com/RchrdHndrcks/falopa/gooping/internal/analyzer"

an := analyzer.New(e.DB.GetDB(), cfg.Scope)
```

**Dependencias**: FASE 1 (no obligatorio, el analyzer no usa LLM).
**Tests**: Verificar que fingerprints se crean, que ExternalChanges se detecta.
**Riesgo**: Bajo. El analyzer es puramente I/O (lee archivos, calcula hashes).

---

### FASE 3: Wirear el Executor (ACT pipeline)

**Objetivo**: Que el loop principal ejecute acciones reales después de planificar.

**Archivos a modificar**:
- `internal/engine/engine.go:New()` — crear `*executor.Executor`
- `internal/engine/engine.go:Run()` — llamar `ExecuteAction` después de `Think`
- `internal/engine/engine.go` — agregar campo `Executor *executor.Executor`

**Cambios**:

```go
// engine.go — New()
import "github.com/RchrdHndrcks/falopa/gooping/internal/executor"

exec := executor.New(
    cfg.AutoVerify,
    cfg.Scope,
    cfg.Sandbox,
    cfg.Git,
    cfg.GitHub,
    llmClient,          // de FASE 1
    repo,
    githubClient,
    an,                 // de FASE 2 (analyzer)
    e.DB.GetDB(),
    sb,                 // sandbox
)

return &Engine{
    // ...
    Executor: exec,
    LLM:      llmClient,
}
```

En `Run()`, después de `plan := e.Agent.Planner.Think(...)`:

```go
// engine.go — Run()
plan := e.Agent.Planner.Think(navMap, session)
if plan == nil {
    if !sleepWithContext(ctx, backoff) {
        return ctx.Err()
    }
    backoff = time.Duration(float64(backoff) * 1.5)
    if backoff > maxInterval {
        backoff = maxInterval
    }
    continue
}

// --- NUEVO: ACT pipeline ---
if err := e.Executor.ExecuteAction(ctx, plan.Action, session); err != nil {
    log.Printf("ACT failed: %v", err)
    session.Iteration++
    e.DB.UpdateSession(session)
    continue
}
// --- FIN NUEVO ---

backoff = minInterval
session.Iteration++
e.DB.UpdateSession(session)
```

**Dependencias**: FASE 1 (LLM client), FASE 2 (analyzer para codebase context).
**Riesgo**: Medio. El executor llama al LLM (costo real), edita archivos, y pushea.
  Requiere que el sandbox esté funcional o disabled para pruebas.
**Protecciones**: El executor ya implementa safety checks, sandbox verification,
  y git state machine. El `ctx` asegura que Ctrl+C interrumpa el pipeline.

**Detalle del flujo ACT**:

```
ExecuteAction:
  1. EnterPhase (stash + checkout + rebase)
  2. LLM.GenerateCode(plan) → []EditOperation
  3. Safety.Check(edits)
  4. Applier.Apply(edits)
  5. Sandbox.Verify()
  6. Git.AddAll() + Git.Commit()
  7. Git.RebaseAndPush()
  8. GitHub.CreateOrUpdatePR()
  9. ExitPhase(success)
```

---

### FASE 4: Wirear Diagnóstico de CI

**Objetivo**: Que CIWatcher use el LLM real para diagnosticar failures en lugar
de strings hardcodeados.

**Archivos a modificar**:
- `internal/observer/ci.go` — reemplazar stub diagnosis
- `internal/engine/engine.go` — ya pasa `llmClient` a CIWatcher (FASE 1)

**Cambios**:

En `ci.go:handleFail()`, reemplazar:

```go
// ANTES (stub):
diagnosis := fmt.Sprintf("CI failure diagnosed for PR #%d", pr.Number)
summary := fmt.Sprintf("Automatic diagnosis for PR #%d", pr.Number)
```

```go
// DESPUÉS (real):
diagnosis, err := w.LLM.DiagnoseFailure(logs, pr, sessionID)
if err != nil {
    log.Printf("LLM diagnosis failed: %v, falling back to generic", err)
    diagnosis = fmt.Sprintf("CI failure in PR #%d", pr.Number)
}
```

**Dependencias**: FASE 1 (llmClient en CIWatcher).
**Tests**: Mock LLM provider, verificar que diagnosis se guarda en la DB.
**Riesgo**: Bajo. El fallback a string genérico es seguro.

---

### FASE 5: Wirear Learning Pipeline

**Objetivo**: Extraer learnings de code reviews y reinyectarlos en el planificador.

**Archivos a modificar**:
- `internal/engine/engine.go:New()` — instanciar `observer.Reviewer` y
  `memory.LearningExtractor`
- `internal/engine/engine.go:Run()` — arrancar reviewer goroutine

**Cambios**:

```go
// engine.go — New()
reviewer := observer.NewReviewer(
    githubClient,
    e.DB.GetDB(),
    llmClient,
    parseDuration(cfg.Loop.CIPollInterval, 30*time.Second),
)
```

En `Run()`:

```go
go e.Agent.CIWatcher.Run(ctx, session.ID)
go e.Agent.PRStatusWatcher.Run(ctx, session.ID)
go e.Agent.RebaseScheduler().Run(ctx, session.ID)
go reviewer.Run(ctx, session.ID)  // NUEVO
```

**Dependencias**: FASE 1 (LLM).
**Riesgo**: Bajo. El reviewer solo lee comentarios de PR y persiste learnings.

---

### FASE 6: Tests

**Objetivo**: Cobertura mínima en todos los paquetes.

**Prioridad** (por riesgo de regresión):

1. `config/` — Validate() con configs válidas e inválidas
2. `spec/` — Marshal/Unmarshal de todos los tipos
3. `git/` — Mock de exec.Command
4. `engine/db.go` — CRUD operations, budget check
5. `planner/` — Think() con distintos modos
6. `queue/` — NextRebase, NextFix
7. `agent/` — Recovery con cada estado de acción
8. `sandbox/` — Verify local sin Docker
9. `edit/` — Parse + Apply + Safety
10. `llm/` — Provider interface mock, retry logic
11. `executor/` — ExecuteAction con LLM mock + sandbox mock
12. `observer/` — CIWatcher + PRStatusWatcher con GitHub mock
13. `analyzer/` — Sniff con repo temporal
14. `memory/` — Learning CRUD + pruning
15. `fingerprint/` — Hash + change detection

---

## 3. Dependencias Entre Fases

```mermaid
graph TD
    F1[FASE 1: Wire LLM] --> F3[FASE 3: Wire Executor]
    F1 --> F4[FASE 4: Wire CI diagnosis]
    F1 --> F5[FASE 5: Wire Learning]
    F2[FASE 2: Wire Analyzer] --> F3
    F3 --> F6[FASE 6: Tests]
    F4 --> F6
    F5 --> F6
```

Orden recomendado: **F1 → F2 → F3 → F4 → F5 → F6**

F1 y F2 son independientes y pueden hacerse en paralelo.

---

## 4. Riesgos y Mitigaciones

| Riesgo | Probabilidad | Mitigación |
|--------|-------------|------------|
| LLM API key no configurada | Alta | Fallback a openai con log warning. El engine arranca igual. |
| Sandbox Docker no disponible | Media | `sandbox.enabled: false` en config. Verify salta. |
| Git push falla por permisos | Media | Error loggeado, acción pasa a failed, recovery lo retoma. |
| Rate limiting de GitHub | Baja | githubapi ya maneja rate limits con backoff. |
| Costo de LLM en desarrollo | Media | Usar `cheap_model` (gpt-4o-mini) durante desarrollo. FASE 3 puede probarse con dry-run. |

---

## 5. Criterios de Éxito

El MVP está completo cuando:

1. `gooping -config gooping.yaml` arranca y crea una sesión
2. El engine ejecuta SNIFF → THINK → ACT completo (sin skips)
3. El agente edita archivos reales, verifica en sandbox, committea y pushea
4. Se crea un PR en GitHub con los cambios
5. CIWatcher detecta el PR, monitorea CI, y diagnostica failures
6. Al completar el goal, la sesión hace wind-down y se cierra ordenadamente
7. Ctrl+C funciona: primer señal cancela graceful, segundo señal force-exit
8. `go test ./...` pasa con >= 60% de cobertura en paquetes críticos

---

## 6. Notas Técnicas

### 6.1 Provider OpenCode

El config actual tiene `provider: opencode` que no es un provider válido.
Los únicos providers implementados son `openai` y `anthropic`. Si se desea
usar un modelo como `deepseek-v4-flash` servido por una API compatible con
OpenAI, se puede:

1. Configurar `provider: openai` (usa el cliente OpenAI)
2. Setear `OPENAI_API_KEY` y opcionalmente `OPENAI_BASE_URL` como env vars

Para agregar un provider "opencode" nativo, haría falta:
- Crear `internal/llm/opencode.go` implementando `ProviderInterface`
- Agregarlo al switch en `engine.New()` (FASE 1)
- El modelo `deepseek-v4-flash` se pasa como `model` field en la config

### 6.2 Sandbox y vendor/

El sandbox requiere `vendor/` directory o `sandbox.vendor_required: false`.
Para desarrollo temprano, deshabilitar el sandbox:

```yaml
sandbox:
  enabled: false
```

### 6.3 Config Mínima para Probar FASE 3

```yaml
goal: "Add a simple healthcheck endpoint"
mode: feature
autonomy: low

llm:
  provider: openai
  model: gpt-4o-mini
  cheap_model: gpt-4o-mini
  temperature: 0.3
  budget:
    daily_usd: 2.00
    max_per_run: 5.00

git:
  branch_prefix: gooping
  max_pr_size: 500

sandbox:
  enabled: false

autoverify:
  build: "go build ./..."
  test: "true"    # skip tests for now
  lint: "true"    # skip lint for now
```
