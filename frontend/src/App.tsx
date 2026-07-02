import { useState, useEffect, useRef } from 'react';

interface ServerMetrics {
  state: string;
  failureCount: number;
  timestamp: string;
  rps: number;          // Added to capture thread-safe Go atomics
  activeRoutes: number; // Added to track current concurrent executing loops
}

export default function App() {
  const [metrics, setMetrics] = useState<ServerMetrics | null>(null);
  const [connectionStatus, setConnectionStatus] = useState<string>("Connecting...");
  const [loading, setLoading] = useState<boolean>(false);
  const [chaosActive, setChaosActive] = useState<boolean>(false);
  
  const socketRef = useRef<WebSocket | null>(null);
  const metricsBufferRef = useRef<ServerMetrics | null>(null);
  const updatesReceivedCounter = useRef<number>(0);

  useEffect(() => {
    console.log("⚙️ [FRONTEND] Launching telemetry orchestration loop...");
    
    // Connect to the exposed Go backend gateway port
    const socket = new WebSocket("ws://127.0.0.1:8080/ws");
    socketRef.current = socket;

    socket.onopen = () => {
      // Only update the status if this socket is still the active one
      if (socketRef.current === socket) {
        console.log("📡 [WEBSOCKET] Channel handshake complete. Connected to Go proxy.");
        setConnectionStatus("Connected 🟢");
      }
    };
    
    socket.onmessage = (event) => {
      updatesReceivedCounter.current++;
      const data: ServerMetrics = JSON.parse(event.data);
      
      // Cache data packets in our buffer reference to avoid forced DOM re-paints
      metricsBufferRef.current = data;
    };

    socket.onclose = (event) => {
      console.warn(`🔌 [WEBSOCKET] Channel closed by host server. Code: ${event.code}`);
      setConnectionStatus("Disconnected 🔴");
      if (socketRef.current === socket) socketRef.current = null;
    };

    // 🌟 ANTI-FREEZE BATCH FLUSHER
    // Flushes accumulated updates into state exactly 6-7 times a second max
    const flushInterval = setInterval(() => {
      if (metricsBufferRef.current) {
        const totalIncomingWindow = updatesReceivedCounter.current;
        updatesReceivedCounter.current = 0; 

        console.log(
          `📊 [THROTTLE] Batched ${totalIncomingWindow} messages. Flushing to DOM. Current RPS: ${metricsBufferRef.current.rps}`
        );

        setMetrics(metricsBufferRef.current);
        metricsBufferRef.current = null; 
      }
    }, 150); 

    return () => {
      console.log("🧼 [CLEANUP] Cleaning up WebSocket component resources safely...");
      clearInterval(flushInterval);
      socket.close(); // Target the local variable, NOT the ref!
      if (socketRef.current === socket) socketRef.current = null;
    };
  }, []);

  // Function to send toggle commands to the Go backend
  const handleChaosToggle = async () => {
    setLoading(true);

    const targetURL = chaosActive ? "http://127.0.0.1:8080/chaos/heal" : "http://127.0.0.1:8080/chaos/inject";
    try {
      console.log(`📡 [FRONTEND] Transmitting instruction command to: ${targetURL}`);

      const response = await fetch(targetURL, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json'
        }
      });

      if (response.ok) {
        setChaosActive(!chaosActive);
        console.log(`🧠 [CHAOS CONTROL] Network shifted to: ${!chaosActive ? "HOSTILE" : "HEALTHY"}`);
      } else {
        console.error(`❌ [CHAOS CONTROL] Backend returned failure status code: ${response.status}`);
      }
    } catch (error) {
      console.error("Failed to transmit chaos command instruction:", error);
    } finally {
      setLoading(false);
    }
  };

  const isCircuitOpen = metrics?.state === "OPEN";
  const isHalfOpen = metrics?.state === "HALF-OPEN";

  return (
    <div style={{ padding: '32px', fontFamily: 'monospace', background: '#0a0a0a', color: '#00ff00', minHeight: '100vh' }}>
      <h2 style={{ borderBottom: '1px solid #00ff00', paddingBottom: '12px' }}>🛡️ API MULTIPLEXER CONTROL WAR ROOM</h2>
      
      {/*  Changed 'between' to 'space-between' for proper layout alignment spacing */}
      <div style={{ marginBottom: '24px' }}>
        <p style={{ fontSize: '16px', margin: '0 0 16px 0', whiteSpace: 'nowrap' }}>
          Network Link State: <strong style={{ color: '#fff' }}>{connectionStatus}</strong>
        </p>
        
        {/* Interactive Chaos Injector Control Switch Widget */}
        <div style={{ background: '#111', padding: '12px 20px', borderRadius: '4px', border: '1px solid #333', display: 'inline-flex', alignItems: 'center', gap: '16px' }}>
          <span style={{ color: '#fff', fontWeight: 'bold',whiteSpace: 'nowrap' }}>⚠️ DEV CHAOS INJECTOR:</span>
          <button 
            onClick={handleChaosToggle}
            disabled={loading}
            style={{
              padding: '8px 16px',
              fontFamily: 'monospace',
              fontWeight: 'bold',
              cursor: loading ? 'not-allowed' : 'pointer',
              background: chaosActive ? '#ff3333' : '#222',
              color: chaosActive ? '#000' : '#00ff00',
              border: `1px solid ${chaosActive ? '#ff3333' : '#00ff00'}`,
              borderRadius: '2px',
              transition: 'all 0.2s ease',
              whiteSpace: 'nowrap'
            }}
          >
            {loading ? "TRANSMITTING..." : chaosActive ? "🔴 DISABLE CHAOS (HEAL)" : "🟢 INJECT 500MS CHAOS LATENCY"}
          </button>
          <span style={{ fontSize: '12px', color: chaosActive ? '#ff3333' : '#888', whiteSpace: 'nowrap' }}>
            {chaosActive ? "⚠️ ATTACK VECTOR ACTIVE" : "🟢 NETWORK LINE HEALTHY"}
          </span>
        </div>
      </div>

      {metrics && (
        <div style={{ marginTop: '24px' }}>
          {/* Main Visual Telemetry Dashboard Panels */}
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(240px, 1fr))', gap: '20px', marginBottom: '32px' }}>
            <div style={{
              padding: '20px',
              borderRadius: '4px',
              background: isCircuitOpen ? '#2a0808' : isHalfOpen ? '#2a2508' : '#082a0c',
              border: `1px solid ${isCircuitOpen ? '#ff3333' : isHalfOpen ? '#ffff33' : '#33ff33'}`
            }}>
              <h3 style={{ margin: '0 0 10px 0', color: '#fff' }}>CIRCUIT BREAK REGISTERS</h3>
              <p style={{ fontSize: '20px', margin: '4px 0' }}>State: <strong>{metrics.state}</strong></p>
              <p style={{ margin: '0' }}>Fault Logs: <strong style={{ color: '#fff' }}>{metrics.failureCount} / 3</strong></p>
            </div>

            <div style={{ padding: '20px', borderRadius: '4px', background: '#111', border: '1px solid #333' }}>
              <h3 style={{ margin: '0 0 10px 0', color: '#fff' }}>BANDWIDTH SPEEDMETER</h3>
              <p style={{ fontSize: '28px', margin: '4px 0', color: '#fff' }}>{metrics.rps} <span style={{ fontSize: '14px', color: '#888' }}>RPS</span></p>
              <p style={{ margin: '0', color: '#888' }}>Rolling 1-Second Sampling Window</p>
            </div>

            <div style={{ padding: '20px', borderRadius: '4px', background: '#111', border: '1px solid #333' }}>
              <h3 style={{ margin: '0 0 10px 0', color: '#fff' }}>CONCURRENT ACTIVE ROUTES</h3>
              <p style={{ fontSize: '28px', margin: '4px 0', color: '#fff' }}>{metrics.activeRoutes} <span style={{ fontSize: '14px', color: '#888' }}>Threads</span></p>
              <p style={{ margin: '0', color: '#888' }}>Active Executing Goroutine Gauge</p>
            </div>
          </div>

          {/* Dynamic Map Visualization Graphic Layout */}
          <h2 style={{ color: '#fff', fontSize: '18px', margin: '40px 0 16px 0' }}>🔀 STREAM PIPELINE METRIC FLOW ROUTING VISUALIZER</h2>
          <div style={{ display: 'flex', gap: '24px', alignItems: 'center', background: '#111', padding: '24px', borderRadius: '4px', border: '1px solid #222' }}>
            <div style={{ padding: '20px', border: '1px solid #00ff00', textAlign: 'center', minWidth: '160px' }}>🌐 Ingress Client Traffic</div>
            <div style={{ fontSize: '24px', color: '#888' }}>➔</div>
            <div style={{ padding: '20px', border: '1px dashed #00ff00', textAlign: 'center', minWidth: '180px', background: '#1a1a1a' }}>
              🔀 Pure net/http Proxy Router
              <div style={{ fontSize: '12px', color: '#888', marginTop: '4px' }}>Timeout Budget: 200ms</div>
            </div>
            <div style={{ fontSize: '24px', color: '#888' }}>➔</div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: '16px', width: '100%' }}>
              {/* ✅ FIXED: Added key attributes to prevent rendering pool optimization warnings under heavy traffic */}
              <div key="channel-primary" style={{
                padding: '16px',
                borderRadius: '2px',
                background: isCircuitOpen ? '#1a1a1a' : '#0a3311',
                opacity: isCircuitOpen ? 0.2 : 1,
                border: isCircuitOpen ? '1px solid #333' : '1px solid #33ff33',
                textDecoration: isCircuitOpen ? 'line-through' : 'none',
                transition: 'all 0.2s ease'
              }}>
                📥 [CHANNEL_A] Primary Target (http://toxiproxy:8000) ➔ {isCircuitOpen ? "CIRCUIT BREAKER DROPPED" : "LIVE ACTIVE"}
              </div>
              <div key="channel-fallback" style={{
                padding: '16px',
                borderRadius: '2px',
                background: isCircuitOpen ? '#330a0a' : '#1a1a1a',
                opacity: isCircuitOpen ? 1 : 0.3,
                border: isCircuitOpen ? '1px solid #ff3333' : '1px solid #333',
                transition: 'all 0.2s ease'
              }}>
                📥 [CHANNEL_B] Fallback Secondary Target (http://secondary-api:1080) ➔ {isCircuitOpen ? "SEAMLESS FAILOVER ROUTED ACTIVE" : "STANDBY POOL"}
              </div>
            </div>
          </div>
          <div style={{ textAlign: 'right', fontSize: '11px', color: '#555', marginTop: '12px' }}>Last Data Broadcast Sync: {metrics.timestamp}</div>
        </div>
      )}
    </div>
  );
}
