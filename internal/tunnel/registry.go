package tunnel

import (
	"sync"
	"time"

	"github.com/hashicorp/yamux"
)

// TunnelType indica si el túnel es HTTP o TCP puro.
type TunnelType string

const (
	KomodoTunnelHTTP TunnelType = "http"
	KomodoTunnelTCP  TunnelType = "tcp"
)

// TunnelEntry holds the yamux session and metadata for an active tunnel.
type TunnelEntry struct {
	Session           *yamux.Session
	Type              TunnelType
	Port              string
	PublicURL         string
	PublicTCPPort     string // solo para TCP puro
	ClientIP          string
	CreatedAt         time.Time
	StreamLimit       *StreamLimiter
	GlobalStreamLimit *StreamLimiter
}

// TunnelInfo is the public dashboard snapshot. Client IPs and local ports are
// deliberately excluded because they are operational metadata, not routing data.
type TunnelInfo struct {
	ID            string    `json:"id"`
	Type          string    `json:"type"`
	PublicURL     string    `json:"public_url"`
	PublicTCPPort string    `json:"public_tcp_port,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// Registry mantiene el mapa de sesiones yamux activas, indexadas por ID de túnel.
// Es seguro para uso concurrente.
type Registry struct {
	mu      sync.RWMutex
	entries map[string]*TunnelEntry
}

func KomodoNewRegistry() *Registry {
	return &Registry{entries: make(map[string]*TunnelEntry)}
}

func (komodoR *Registry) KomodoAdd(komodoId string, komodoEntry *TunnelEntry) {
	komodoR.mu.Lock()
	komodoR.entries[komodoId] = komodoEntry
	komodoR.mu.Unlock()
}

// KomodoAddIfAbsent registra la entrada sólo si el ID no existe ya. La comprobación
// y la inserción se hacen bajo el mismo lock, evitando la carrera entre un
// Has() previo y el Add() (dos clientes con el mismo subdominio a la vez).
func (komodoR *Registry) KomodoAddIfAbsent(komodoId string, komodoEntry *TunnelEntry) bool {
	komodoR.mu.Lock()
	defer komodoR.mu.Unlock()
	if _, komodoOk := komodoR.entries[komodoId]; komodoOk {
		return false
	}
	komodoR.entries[komodoId] = komodoEntry
	return true
}

func (komodoR *Registry) KomodoGet(komodoId string) (*TunnelEntry, bool) {
	komodoR.mu.RLock()
	komodoE, komodoOk := komodoR.entries[komodoId]
	komodoR.mu.RUnlock()
	return komodoE, komodoOk
}

func (komodoR *Registry) KomodoRemove(komodoId string) {
	komodoR.mu.Lock()
	delete(komodoR.entries, komodoId)
	komodoR.mu.Unlock()
}

// KomodoHas reports whether an ID is already registered.
func (komodoR *Registry) KomodoHas(komodoId string) bool {
	komodoR.mu.RLock()
	_, komodoOk := komodoR.entries[komodoId]
	komodoR.mu.RUnlock()
	return komodoOk
}

// KomodoCloseAll cierra todas las sesiones activas. Los komodoHandleTunnel que las
// gestionan se desbloquean de su <-session.CloseChan() y hacen la limpieza
// normal (Remove, liberar puertos, etc.). Se usa en el apagado del servidor.
func (komodoR *Registry) KomodoCloseAll() {
	komodoR.mu.RLock()
	komodoSessions := make([]*yamux.Session, 0, len(komodoR.entries))
	for _, komodoE := range komodoR.entries {
		if komodoE.Session != nil {
			komodoSessions = append(komodoSessions, komodoE.Session)
		}
	}
	komodoR.mu.RUnlock()
	for _, komodoS := range komodoSessions {
		komodoS.Close()
	}
}

// KomodoList returns a snapshot of all active tunnel metadata.
func (komodoR *Registry) KomodoList() []TunnelInfo {
	komodoR.mu.RLock()
	defer komodoR.mu.RUnlock()
	komodoOut := make([]TunnelInfo, 0, len(komodoR.entries))
	for komodoId, komodoE := range komodoR.entries {
		komodoOut = append(komodoOut, TunnelInfo{
			ID:            komodoId,
			Type:          string(komodoE.Type),
			PublicURL:     komodoE.PublicURL,
			PublicTCPPort: komodoE.PublicTCPPort,
			CreatedAt:     komodoE.CreatedAt,
		})
	}
	return komodoOut
}
