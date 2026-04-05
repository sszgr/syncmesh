package state

import "sync"

// Stage models the first-phase sync lifecycle.
type Stage string

const (
	Idle        Stage = "Idle"
	Scanning    Stage = "Scanning"
	Diffing     Stage = "Diffing"
	Conflict    Stage = "Conflict"
	Syncing     Stage = "Syncing"
	UpdateIndex Stage = "UpdateIndex"
)

// Machine tracks current stage for logging/observability.
type Machine struct {
	mu    sync.Mutex
	stage Stage
}

func NewMachine() *Machine {
	return &Machine{stage: Idle}
}

func (m *Machine) Set(stage Stage) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stage = stage
}

func (m *Machine) Get() Stage {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stage
}
