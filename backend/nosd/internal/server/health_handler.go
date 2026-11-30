package server

import (
	"github.com/go-chi/chi/v5"
)

// SmartSummary represents a summary of SMART health across all devices
type SmartSummary struct {
	TotalDevices    int     `json:"totalDevices"`
	HealthyDevices  int     `json:"healthyDevices"`
	WarningDevices  int     `json:"warningDevices"`
	CriticalDevices int     `json:"criticalDevices"`
	LastScan        *string `json:"lastScan,omitempty"`
}

// SmartData represents SMART data for a single device
type SmartData struct {
	Device       string           `json:"device"`
	Status       string           `json:"status"` // healthy, warning, critical
	Temperature  *int             `json:"temperature,omitempty"`
	PowerOnHours *int             `json:"powerOnHours,omitempty"`
	Attributes   []SmartAttribute `json:"attributes,omitempty"`
}

// SmartAttribute represents a SMART attribute
type SmartAttribute struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Value     int    `json:"value"`
	Worst     int    `json:"worst"`
	Threshold int    `json:"threshold"`
	RawValue  string `json:"rawValue"`
	Status    string `json:"status"` // ok, warning, critical
}

// HealthHandler handles health-related endpoints
type HealthHandler struct {
	agentClient AgentClient
}

// NewHealthHandler creates a new health handler
func NewHealthHandler(agentClient AgentClient) *HealthHandler {
	return &HealthHandler{
		agentClient: agentClient,
	}
}

// Register adds the SMART health routes (signed-in users) to pr.
func (h *HealthHandler) Register(pr chi.Router) {
	// Registered one by one: mounted as a router at /api/v1/health, it
	// took over the public GET /api/v1/health, which then needed a session
	// (sync clients and monitoring got 401).
}
