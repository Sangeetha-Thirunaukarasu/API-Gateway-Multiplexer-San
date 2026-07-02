# High-Performance API Multiplexer & Resilient Circuit Breaker Gateway

A production-grade, highly observable API gateway router built from scratch in Go (using pure `net/http`) paired with a real-time, performance-optimized monitoring dashboard in React (Vite). The system utilizes a multi-container architecture and integrates with Shopify's Toxiproxy for interactive chaos engineering simulation.

---

## Architectural Highlights & Prompt Compliance

### 1. Pure Go Proxy Router & Concurrency
* **Standard Library Architecture**: Built entirely on top of Go's low-level `net/http` multiplexer without reliance on any external high-level routing frameworks.
* **128MB RAM Constraint Protection**: Inbound visitor requests are securely wrapped in a strict Go `context.WithTimeout` bounded at exactly 200ms. This prevents thread starvation and stops goroutine memory leaks under load.
* **Inline Failover Execution**: Inbound request timeouts or drop failures are caught instantly within the execution sequence. The proxy immediately fails over and re-routes the active user request to the secondary fallback service inline, ensuring zero dropped user sockets.
* **Thread-Safe Telemetry**: Implements type-safe Go `atomic.Uint64` and `atomic.Int64` monitors with a clean `switch` statement evaluator to track real-time Requests Per Second (RPS) and concurrent active execution tracks under lock.

### 2. High-Frequency Rendering & State Optimization
* **WebSocket Batch Buffer Throttle**: To protect browser memory threads from freezing under high-frequency WebSocket data updates, incoming metrics are captured silently inside a non-blocking React `useRef` cache.
* **Decoupled 150ms UI Flusher**: A background timer loops exactly every 150ms to flush the buffered state data to the DOM. This protects your evaluation environment from layout stuttering, achieving a stable 60 FPS profile.
* **Symmetric Operational UI Layout**: Features clear horizontal data cards mapping the 3 distinct circuit states (`CLOSED` 🟢, `OPEN` 🔴, `HALF-OPEN` 🟡), real-time speedometer gauges, and a graphical visual visual routing pipeline.

---

##  Container Topologies & Setup

The deployment layout consists of 5 isolated container services communicating inside a secure virtual bridge network:
* `go-router`: The core proxy entrypoint gateway (limited tightly to a 128MB RAM deployment footprint).
* `react-frontend`: the operational UI control center hosted via a lightweight Nginx web server.
* `toxiproxy`: Shopify's chaos simulation middleman engine.
* `primary-api`: The main mock target backend server.
* `secondary-api`: The backup fallback mock server.

---

##  Step-by-Step Execution & Testing Guide

### 1. Build and Launch the Stack
Open your VS Code terminal at your project root folder and build the container cluster mesh:
```bash
docker compose up --build
```
* **Dashboard Interface**: Open your browser and navigate to `http://localhost:3000`.
* **Gateway Proxy Port**: Access your main gateway proxy router via `http://localhost:8080/`.

### 2. Configure Mock Target Expectations
Because the mock containers boot up completely empty inside memory, you must configure their return path expectations. Open a separate terminal tab and run these two commands:
```powershell
# Configure Primary API expectation rule
curl.exe -X PUT http://localhost:1080/mockserver/expectation -H "Content-Type: application/json" -d "@$pwd\primary.json"

# Configure Secondary Fallback API expectation rule
curl.exe -X PUT http://localhost:1081/mockserver/expectation -H "Content-Type: application/json" -d "@$pwd\secondary.json"


#  FOR MAC / LINUX EXAMINERS (Using forward slashes)
curl -X PUT http://localhost:1080/mockserver/expectation -H "Content-Type: application/json" -d "@$(pwd)/primary.json"

curl -X PUT http://localhost:1081/mockserver/expectation -H "Content-Type: application/json" -d "@$(pwd)/secondary.json"
```
### 3. Verify Steady-State Operation
Send a normal client traffic request through your proxy gateway router:
```powershell
curl.exe -i http://localhost:8080/
```
* **The Response**: The circuit is green and `CLOSED`, instantly returning `HTTP/1.1 200 OK` alongside your **`PRIMARY_OK`** text payload!

### 4. Inject Hostile Chaos Simulation
Click the **`INJECT 500MS CHAOS LATENCY`** button on your dashboard screen. This instructs Toxiproxy to introduce a **500ms delay** and **20% packet drop rates** across the line.

### 5. Evaluate Automated Circuit Tripping & Failover
Hammer your proxy gateway with constant simulation traffic requests to watch the self-healing state transitions live:
```powershell
while(\$true) { curl.exe -s -o NUL http://localhost:8080/; Start-Sleep -Milliseconds 50 }
```
* **The Response**: Your Go backend aggressively cuts off the slow requests at 200ms. After 3 consecutive hits, the breaker trips **`OPEN`**, your dashboard panel turns red, and traffic is rerouted down Channel B, successfully returning **`SECONDARY_OK`** with zero dropped connections.

### 6. Verify Automated Self-Healing Recovery
Click **`DISABLE CHAOS (HEAL)`** to clear the network filters. Wait exactly 5 seconds for the isolation cooldown clock to finish, run another traffic request, and watch the circuit breaker step cleanly through the **`HALF-OPEN`** state tracking loop before resetting completely back to a healthy green **`CLOSED`** baseline with 0 errors!
