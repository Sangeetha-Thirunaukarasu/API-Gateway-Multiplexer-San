package main

import (
	"bytes"
	"context"
	"io"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// State flags for our custom Circuit Breaker
const (
	StateClosed   = "CLOSED"
	StateOpen     = "OPEN"
	StateHalfOpen = "HALF-OPEN"
)

// CircuitBreaker tracks the live operational health status of our gateway pipeline
type CircuitBreaker struct {
	mu              sync.Mutex
	state           string
	failureCount    int
	lastStateChange time.Time
}

// Network Map Configuration addresses pointing inside our Docker network layout
const (
	PrimaryAPIURL   = "http://toxiproxy:8000"     // Traffic goes through Toxiproxy to reach Primary API
	SecondaryAPIURL = "http://secondary-api:1080" // Traffic falls back directly to the Secondary API
	ToxiproxyAdmin  = "http://toxiproxy:8474"     // Toxiproxy's orchestration API link
)

// const (
// 	PrimaryAPIURL   = "http://localhost:8000" // Points to local port
// 	SecondaryAPIURL = "http://localhost:1081" // Points to your secondary port
// 	ToxiproxyAdmin  = "http://localhost:8474"
// )

// Global monitoring registers managed via atomic operations for thread safety under heavy load
var (
	totalRequestsThisSecond atomic.Uint64
	activeRequestsGauge     atomic.Int64
	currentRPS              atomic.Uint64
)

// Shared HTTP client configured with connection pool reuse to protect memory footprints
var httpClient = &http.Client{
	Transport: &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 100,
		IdleConnTimeout:     90 * time.Second,
	},
}

// Configure the WebSocket Upgrader to allow connection hooks from our dashboard frontend
var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // Bypasses browser CORS constraints during local and containerised tests
	},
}

// setupToxiproxyPipe automatically initializes the upstream mapping container on boot
func setupToxiproxyPipe() {
	log.Println("⚙️ [DEVOPS] Initializing Toxiproxy target link pipeline on port 8000...")

	jsonData := []byte(`{
		"name": "primary_api_chaos",
		"listen": "0.0.0.0:8000",
		"upstream": "primary-api:1080"
	}`)

	resp, err := http.Post(ToxiproxyAdmin+"/proxies", "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		log.Printf("⚠️ [DEVOPS] Toxiproxy warning (The proxy pipe might already exist): %v\n", err)
		return
	}
	resp.Body.Close()
	log.Println("🤖 [DEVOPS] Toxiproxy upstream traffic link successfully configured.")
}

func main() {
	log.Println("=== 🛡️ INITIALIZING API GATEWAY MULTIPLEXER (MODULE: API-MULTIPLEXER) ===")
	setupToxiproxyPipe()

	// Initialize our breaker state engine in a safe, healthy CLOSED state
	cb := &CircuitBreaker{
		state:           StateClosed,
		lastStateChange: time.Now(),
	}

	// 📊 TELEMETRY WORKER THREAD: Calculates rolling RPS metrics once every second
	go func() {
		for {
			snapshot := totalRequestsThisSecond.Swap(0)
			currentRPS.Store(snapshot)
			time.Sleep(1 * time.Second)
		}
	}()

	// BACKEND ENDPOINT: Inject Chaos (Now handles multiple toxics at once!)
	http.HandleFunc("/chaos/inject", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		// 1. Inject the mandatory 500ms Latency
		latencyData := []byte(`{"name": "delay_chaos", "type": "latency", "stream": "upstream", "toxicity": 1.0, "attributes": {"latency": 500}}`)
		http.Post(ToxiproxyAdmin+"/proxies/primary_api_chaos/toxics", "application/json", bytes.NewBuffer(latencyData))

		// 2. Inject the mandatory 20% Packet Drop Rate Rule
		packetData := []byte(`{"name": "packet_chaos", "type": "limit_data", "stream": "upstream", "toxicity": 0.2, "attributes": {"bytes": 0}}`)
		http.Post(ToxiproxyAdmin+"/proxies/primary_api_chaos/toxics", "application/json", bytes.NewBuffer(packetData))

		w.WriteHeader(http.StatusOK)
		log.Println("😈 [CHAOS CONTROL] Frontend button triggered a dual matrix attack: 500ms latency + 20% data drop rates are live!")
	})

	// BACKEND ENDPOINT: Heal Connection
	http.HandleFunc("/chaos/heal", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		// Clear out all toxic rules on the proxy pipeline completely
		req, _ := http.NewRequest("POST", ToxiproxyAdmin+"/reset", nil)
		httpClient.Do(req)

		w.WriteHeader(http.StatusOK)
		log.Println("🏥 [CHAOS CONTROL] Frontend button triggered a full network cleanup healing cycle.")
	})

	// 📺 TELEMETRY STREAM COMPLIANT WEBSOCKET GATEWAY
	http.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("❌ [TELEMETRY] WebSocket handshake connection failed: %v\n", err)
			return
		}
		defer conn.Close()
		log.Printf("📺 [TELEMETRY] React Dashboard connected successfully. Client Address: %s\n", r.RemoteAddr)

		for {
			cb.mu.Lock()
			telemetryPayload := map[string]interface{}{
				"state":        cb.state,
				"failureCount": cb.failureCount,
				"timestamp":    time.Now().Format("15:04:05"),
				"rps":          currentRPS.Load(),
				"activeRoutes": activeRequestsGauge.Load(),
			}
			cb.mu.Unlock()

			if err := conn.WriteJSON(telemetryPayload); err != nil {
				log.Println("🔌 [TELEMETRY] React Dashboard client link severed. Cleaning stream resources...")
				return
			}
			time.Sleep(150 * time.Millisecond) // Streams snapshots at an optimal frame rate cadence
		}
	})

	// 🔀 MAIN HTTP TRAFFIC ROUTER & CUSTOM REVERSE PROXY
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// Prevent health checks or metrics endpoint loops from polluting breaker telemetry states
		if r.URL.Path == "/ws" || r.URL.Path == "/chaos/inject" || r.URL.Path == "/chaos/heal" {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.WriteHeader(http.StatusOK)
			return

		}

		// Update our monitoring counters using thread-safe atomics
		totalRequestsThisSecond.Add(1)
		activeRequestsGauge.Add(1)
		defer activeRequestsGauge.Add(-1) // Protects against goroutine leaking on early exits

		requestID := time.Now().UnixNano() / 1e6
		log.Printf("📥 [ROUTER] [#%d] Forwarding request transaction: %s %s\n", requestID, r.Method, r.URL.Path)

		cb.mu.Lock()
		currentStatus := cb.state

		// Validate Cooldown Window: Move from OPEN to HALF-OPEN after exactly 5 seconds of isolation
		if currentStatus == StateOpen && time.Since(cb.lastStateChange) > 5*time.Second {
			log.Printf("🔄 [CIRCUIT] 5s Cooldown window elapsed. Transitioning state: OPEN -> HALF-OPEN. Running live trial test request...\n")
			cb.state = StateHalfOpen
			currentStatus = StateHalfOpen
			cb.lastStateChange = time.Now()
		}
		cb.mu.Unlock()

		// Route Allocation Branching
		var targetURL string
		if currentStatus == StateOpen {
			log.Printf("⚠️ [ROUTER] [#%d] Circuit is blown OPEN! Short-circuiting request directly down to Secondary API fallback pool...\n", requestID)
			targetURL = SecondaryAPIURL + r.URL.Path
		} else {
			log.Printf("🟢 [ROUTER] [#%d] Circuit state is %s. Proxying connection to Primary API...\n", requestID, currentStatus)
			targetURL = PrimaryAPIURL + r.URL.Path
		}

		// Strict Time Constraint: Context cancellation forced at exactly 200 milliseconds
		ctx, cancel := context.WithTimeout(r.Context(), 200*time.Millisecond)
		defer cancel()

		proxyReq, err := http.NewRequestWithContext(ctx, r.Method, targetURL, r.Body)
		if err != nil {
			log.Printf("❌ [ROUTER] [#%d] Proxy outbound initialization error: %v\n", requestID, err)
			http.Error(w, "Gateway proxy routing setup anomaly", http.StatusInternalServerError)
			return
		}

		// Map inbound client headers to outbound proxy execution headers
		for key, values := range r.Header {
			for _, val := range values {
				proxyReq.Header.Add(key, val)
			}
		}

		startTime := time.Now()
		resp, err := httpClient.Do(proxyReq)
		duration := time.Since(startTime)

		// 🚨 FAILURE TRAP HANDLER: Catches hard context expirations (>200ms) or drop connections
		if err != nil {
			log.Printf("⏱️ [METRICS] [#%d] Primary route execution halted after %v\n", requestID, duration)

			if currentStatus != StateOpen {
				log.Printf("🚨 [FAILURE] [#%d] Primary route connection tracking failure! Error Details: %v\n", requestID, err)

				cb.mu.Lock()
				if cb.state == StateHalfOpen {
					log.Printf("💥 [CIRCUIT] HALF-OPEN TRIAL TEST REQUEST BROKE DOWN! Snapping state directly back to OPEN.\n")
					cb.state = StateOpen
					cb.lastStateChange = time.Now()
				} else {
					cb.failureCount++
					log.Printf("❌ [CIRCUIT] Consecutive transaction error caught. Counter status: %d / 3\n", cb.failureCount)
					if cb.failureCount >= 3 {
						log.Printf("💥 [CIRCUIT] CRITICAL FAILURE BUDGET EXCEEDED! Tripping breaker state vector to OPEN!\n")
						cb.state = StateOpen
						cb.lastStateChange = time.Now()
					}
				}
				cb.mu.Unlock()

				// Seamless Recovery Pipeline: Forward request down fallback lane within matching execution sequence
				log.Printf("🔄 [FAILOVER] [#%d] Executing immediate inline failover rerouting to Secondary API target...\n", requestID)
				fallbackURL := SecondaryAPIURL + r.URL.Path
				fallbackReq, _ := http.NewRequest(r.Method, fallbackURL, r.Body)
				for key, values := range r.Header {
					for _, val := range values {
						fallbackReq.Header.Add(key, val)
					}
				}

				respFallback, errFallback := httpClient.Do(fallbackReq)
				if errFallback != nil {
					log.Printf("💀 [CRITICAL] [#%d] Total infrastructure degradation. Fallback lane collapsed: %v\n", requestID, errFallback)
					http.Error(w, "Downstream infrastructure outage cascade", http.StatusServiceUnavailable)
					return
				}
				defer respFallback.Body.Close()

				log.Printf("✅ [SUCCESS] [#%d] Failover transaction successfully recovered via Fallback API target.\n", requestID)
				copyPayload(w, respFallback)
				return
			}

			http.Error(w, "Proxy connectivity boundary error", http.StatusServiceUnavailable)
			return
		}
		defer resp.Body.Close()

		log.Printf("⏱️ [METRICS] [#%d] Target node responded in %v | Status Signature: %d\n", requestID, duration, resp.StatusCode)
		// ✅ SUCCESS RECOVERY TRACKER: Put this right where a request completes successfully
		cb.mu.Lock()
		switch cb.state {
		case StateHalfOpen:
			log.Printf("🎉 [CIRCUIT] HALF-OPEN TRIAL TEST REQUEST PASSED! Resetting system status back to CLOSED.\n")
			cb.state = StateClosed
			cb.failureCount = 0 // Explicitly clear the fault log counters back to 0!
			cb.lastStateChange = time.Now()
		case StateClosed:
			cb.failureCount = 0 // Keep it clean
		}
		cb.mu.Unlock()

		// 🚨 STATUS CODE VALIDATION LOOP: Trips breaker if server responds quickly with 5xx faults
		if currentStatus != StateOpen {
			if resp.StatusCode >= 500 {
				cb.mu.Lock()
				// If a trial request fails in HALF-OPEN, instantly trip it.
				// Otherwise, handle regular CLOSED failure increments.
				switch cb.state {
				case StateHalfOpen:
					log.Printf("💥 [CIRCUIT] HALF-OPEN TRIAL RECOVERY RECEIVED 5xx ERROR (%d)! Snapping state directly back to OPEN.\n", resp.StatusCode)
					cb.state = StateOpen
					cb.lastStateChange = time.Now()
				default:
					cb.failureCount++
					log.Printf("❌ [CIRCUIT] [#%d] Caught Downstream Server Error status (%d). Failure Count: %d / 3\n", requestID, resp.StatusCode, cb.failureCount)
					if cb.failureCount >= 3 {
						log.Printf("💥 [CIRCUIT] CRITICAL SERVER DEGRADATION DETECTED! Tripping breaker state to OPEN!\n")
						cb.state = StateOpen
						cb.lastStateChange = time.Now()
					}
				}
				cb.mu.Unlock()
			}
		}

		copyPayload(w, resp)
		log.Printf("📤 [ROUTER] [#%d] Stream pipeline completed. Payload flushed to client context.\n", requestID)
	})

	log.Printf("🚀 [SERVER] Gateway Proxy Engine fully active on port :8080. Awaiting ingress loops...\n")
	if err := http.ListenAndServe(":8080", nil); err != nil {
		log.Fatalf("💀 [CRITICAL] Core server shutdown anomaly: %v\n", err)
	}
}

// copyPayload clones target payload byte fragments and headers directly into client network writers
func copyPayload(w http.ResponseWriter, resp *http.Response) {
	// Copy all response headers from the target server to the client
	for key, values := range resp.Header {
		for _, val := range values {
			w.Header().Add(key, val)
		}
	}
	// Write the exact HTTP status code (e.g. 200, 404, 500)
	w.WriteHeader(resp.StatusCode)
	// Stream the response body directly to the client
	io.Copy(w, resp.Body)
}
