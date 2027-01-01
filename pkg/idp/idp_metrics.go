package idp

import (
	"github.com/prometheus/client_golang/prometheus"
)

const (
	metricNamespace = "dex_operator"
	metricSubsystem = "idp"
)

// Gauge for secret expiry time
var (
	infoLabels = []string{
		"app_name",
		"app_namespace",
		"app_owner",
		"provider_type",
		"provider_name",
		"app_registration_name",
	}

	AppInfo = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: metricNamespace,
			Subsystem: metricSubsystem,
			Name:      "secret_expiry_time",
			Help:      "Gives secret expiry time for all dex app registrations.",
		},
		infoLabels,
	)

	providerLabels = []string{
		"app_name",
		"app_namespace",
		"app_owner",
		"provider_type",
		"provider_name",
	}

	// ProviderFailing is 1 while a provider's last reconcile failed. The other
	// providers' connectors are still written then, so this is how a provider
	// that keeps failing becomes visible. It only changes when a reconcile
	// reaches the providers; an earlier error leaves the last value.
	ProviderFailing = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: metricNamespace,
			Subsystem: metricSubsystem,
			Name:      "provider_failing",
			Help:      "1 while the last reconcile of the provider failed, 0 once it succeeds.",
		},
		providerLabels,
	)
)
