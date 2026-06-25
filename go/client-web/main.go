package main

import (
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

//go:embed templates/index.html static/wauth-sign.js static/walletconnect-bridge.js
var templatesFS embed.FS

var serverURL string
var wauthCosmosRestURL string

func main() {
	godotenv.Load()

	serverURL = os.Getenv("SERVER_URL")
	if serverURL == "" {
		serverURL = "http://localhost:4021"
	}

	wauthCosmosRestURL = strings.TrimRight(os.Getenv("WAUTH_COSMOS_REST_URL"), "/")

	port := os.Getenv("WEB_PORT")
	if port == "" {
		port = "4023"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", handleIndex)
	mux.HandleFunc("/static/wauth-sign.js", handleWauthSignJS)
	mux.HandleFunc("/static/walletconnect-bridge.js", handleWalletConnectBridgeJS)
	mux.HandleFunc("/api/discover", handleDiscover)
	mux.HandleFunc("/api/pay", handlePay)
	mux.HandleFunc("/api/cosmos-balance", handleCosmosBalance)

	fmt.Printf("x402 Web Demo on http://localhost:%s\n", port)
	fmt.Printf("  Proxying to: %s\n", serverURL)
	if strings.TrimSpace(os.Getenv("WALLETCONNECT_PROJECT_ID")) == "" {
		fmt.Printf("  WalletConnect: set WALLETCONNECT_PROJECT_ID in .env (https://cloud.reown.com)\n")
	}
	fmt.Println()

	if err := http.ListenAndServe(":"+port, mux); err != nil {
		fmt.Printf("Failed to start: %v\n", err)
		os.Exit(1)
	}
}

type pageData struct {
	WalletConnectProjectID template.JS
	WauthEvmRpcURL         template.JS
	WauthCosmosRestURL     template.JS
}

func handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	tmpl, err := template.ParseFS(templatesFS, "templates/index.html")
	if err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	wcID, _ := json.Marshal(strings.TrimSpace(os.Getenv("WALLETCONNECT_PROJECT_ID")))
	wauthRPC, _ := json.Marshal(strings.TrimSpace(os.Getenv("WAUTH_EVM_RPC_URL")))
	wauthREST, _ := json.Marshal(strings.TrimSpace(os.Getenv("WAUTH_COSMOS_REST_URL")))
	tmpl.Execute(w, pageData{
		WalletConnectProjectID: template.JS(wcID),
		WauthEvmRpcURL:         template.JS(wauthRPC),
		WauthCosmosRestURL:     template.JS(wauthREST),
	})
}

func handleWauthSignJS(w http.ResponseWriter, r *http.Request) {
	serveEmbeddedJS(w, "static/wauth-sign.js")
}

func handleWalletConnectBridgeJS(w http.ResponseWriter, r *http.Request) {
	serveEmbeddedJS(w, "static/walletconnect-bridge.js")
}

func serveEmbeddedJS(w http.ResponseWriter, path string) {
	b, err := templatesFS.ReadFile(path)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Write(b)
}

// handleDiscover proxies a request to the x402 server without payment.
// If the server returns 402, the decoded PAYMENT-REQUIRED header is returned
// so the browser can construct a MetaMask signature.
func handleDiscover(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if path == "" {
		path = "/health"
	}

	resp, err := http.Get(serverURL + path)
	if err != nil {
		writeErr(w, err.Error())
		return
	}
	defer resp.Body.Close()

	w.Header().Set("Content-Type", "application/json")

	if resp.StatusCode == http.StatusPaymentRequired {
		paymentB64 := resp.Header.Get("PAYMENT-REQUIRED")
		if paymentB64 == "" {
			paymentB64 = resp.Header.Get("X-PAYMENT-REQUIRED")
		}
		if paymentB64 != "" {
			decoded, err := base64.StdEncoding.DecodeString(paymentB64)
			if err == nil {
				json.NewEncoder(w).Encode(json.RawMessage(decoded))
				return
			}
		}
		// Fallback: return the 402 body as-is
		body, _ := io.ReadAll(resp.Body)
		var parsed interface{}
		if json.Unmarshal(body, &parsed) == nil {
			json.NewEncoder(w).Encode(parsed)
			return
		}
		writeErr(w, "could not parse payment requirements")
		return
	}

	// Non-402: forward body as-is
	body, _ := io.ReadAll(resp.Body)
	var data interface{}
	if json.Unmarshal(body, &data) == nil {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": resp.StatusCode,
			"data":   data,
		})
		return
	}
	json.NewEncoder(w).Encode(map[string]interface{}{"status": resp.StatusCode})
}

// handlePay receives a browser-signed payment payload and forwards it to
// the x402 server via the PAYMENT-SIGNATURE header.
func handlePay(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Path           string          `json:"path"`
		PaymentPayload json.RawMessage `json:"paymentPayload"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, "invalid request body")
		return
	}

	payloadB64 := base64.StdEncoding.EncodeToString(req.PaymentPayload)

	httpReq, err := http.NewRequest("GET", serverURL+req.Path, nil)
	if err != nil {
		writeErr(w, err.Error())
		return
	}
	httpReq.Header.Set("PAYMENT-SIGNATURE", payloadB64)

	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		writeErr(w, err.Error())
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	result := map[string]interface{}{
		"status": resp.StatusCode,
	}

	var data interface{}
	if json.Unmarshal(body, &data) == nil {
		result["data"] = data
		if m, ok := data.(map[string]interface{}); ok {
			if es, ok := m["error"].(string); ok && es != "" {
				result["error"] = es
			}
		}
	}

	// x402 verify / requirement failures may appear in PAYMENT-REQUIRED (base64 JSON).
	prB64 := resp.Header.Get("PAYMENT-REQUIRED")
	if prB64 == "" {
		prB64 = resp.Header.Get("X-PAYMENT-REQUIRED")
	}
	if prB64 != "" {
		if raw, err := base64.StdEncoding.DecodeString(prB64); err == nil {
			var pr map[string]interface{}
			if json.Unmarshal(raw, &pr) == nil {
				if es, ok := pr["error"].(string); ok && es != "" {
					result["error"] = es
				}
			}
		}
	}

	// Extract payment settlement receipt
	paymentHeader := resp.Header.Get("PAYMENT-RESPONSE")
	if paymentHeader == "" {
		paymentHeader = resp.Header.Get("X-PAYMENT-RESPONSE")
	}
	if paymentHeader != "" {
		if decoded, err := base64.StdEncoding.DecodeString(paymentHeader); err == nil {
			var settle map[string]interface{}
			if json.Unmarshal(decoded, &settle) == nil {
				result["payment"] = settle
				if succ, ok := settle["success"].(bool); ok && !succ {
					if es, ok := settle["errorReason"].(string); ok && es != "" {
						result["error"] = es
					}
				}
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// handleCosmosBalance proxies Cosmos bank balance lookups server-side so the
// browser never fetches the (potentially HTTP) Cosmos REST URL directly,
// avoiding mixed-content blocks on HTTPS deployments.
func handleCosmosBalance(w http.ResponseWriter, r *http.Request) {
	if wauthCosmosRestURL == "" {
		writeErr(w, "WAUTH_COSMOS_REST_URL not configured")
		return
	}
	address := r.URL.Query().Get("address")
	denom := r.URL.Query().Get("denom")
	if address == "" || denom == "" {
		writeErr(w, "address and denom are required")
		return
	}

	url := wauthCosmosRestURL + "/cosmos/bank/v1beta1/balances/" + address
	resp, err := http.Get(url)
	if err != nil {
		writeErr(w, "cosmos REST fetch failed: "+err.Error())
		return
	}
	defer resp.Body.Close()

	var data struct {
		Balances []struct {
			Denom  string `json:"denom"`
			Amount string `json:"amount"`
		} `json:"balances"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		writeErr(w, "failed to parse cosmos response")
		return
	}

	amount := "0"
	for _, b := range data.Balances {
		if b.Denom == denom {
			amount = b.Amount
			break
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"amount": amount})
}

func writeErr(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
