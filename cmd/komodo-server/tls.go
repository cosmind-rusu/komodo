package main

import (
	"crypto/tls"
	"fmt"

	"github.com/cosmind-rusu/komodo/internal/tunnel"
	"golang.org/x/crypto/acme/autocert"
)

func komodoNewACMEManager(komodoCfg serverConfig, komodoRegistryHostPolicy autocert.HostPolicy) *autocert.Manager {
	return &autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		Cache:      autocert.DirCache(komodoCfg.acmeCacheDir),
		Email:      komodoCfg.acmeEmail,
		HostPolicy: komodoRegistryHostPolicy,
	}
}

func komodoNewACMEManagerIfNeeded(komodoCfg serverConfig, komodoRegistry *tunnel.Registry) *autocert.Manager {
	if !komodoCfg.httpsEnabled || komodoCfg.httpsTLSCert != "" {
		return nil
	}
	return komodoNewACMEManager(komodoCfg, komodoTunnelHostPolicy(komodoCfg.domain, komodoRegistry))
}

func komodoControlTLSConfigForMode(komodoCfg serverConfig, komodoManager *autocert.Manager) (*tls.Config, error) {
	if komodoCfg.controlTLSMode == "plaintext" {
		return nil, nil
	}
	return komodoControlTLSConfig(komodoCfg, komodoManager)
}

func komodoControlTLSConfig(komodoCfg serverConfig, komodoManager *autocert.Manager) (*tls.Config, error) {
	komodoConfig := &tls.Config{
		MinVersion: tls.VersionTLS12,
		NextProtos: []string{tunnel.KomodoControlALPN},
	}
	if komodoCfg.controlTLSCert != "" {
		komodoCertificate, komodoErr := tls.LoadX509KeyPair(komodoCfg.controlTLSCert, komodoCfg.controlTLSKey)
		if komodoErr != nil {
			return nil, fmt.Errorf("load control TLS certificate: %w", komodoErr)
		}
		komodoConfig.Certificates = []tls.Certificate{komodoCertificate}
		return komodoConfig, nil
	}
	if komodoManager == nil {
		return nil, fmt.Errorf("control TLS has neither a certificate nor an ACME manager")
	}
	komodoConfig.GetCertificate = komodoManager.GetCertificate
	komodoConfig.NextProtos = append(komodoConfig.NextProtos, komodoAcmeALPNProto)
	return komodoConfig, nil
}

const komodoAcmeALPNProto = "acme-tls/1"
