package idp

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/giantswarm/apiextensions-application/api/v1alpha1"
	"github.com/prometheus/client_golang/prometheus/testutil"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/giantswarm/dex-operator/pkg/dex"
	"github.com/giantswarm/dex-operator/pkg/dextarget"
	"github.com/giantswarm/dex-operator/pkg/idp/provider"
	"github.com/giantswarm/dex-operator/pkg/key"
)

// stubProvider answers CreateOrUpdateApp with a fixed connector or error. The
// rest of the provider comes from the embedded mock.
type stubProvider struct {
	provider.Provider
	connectorConfig string
	err             error
	// calls counts CreateOrUpdateApp calls, which stand for changes made at
	// the identity provider.
	calls *int
}

func (p stubProvider) CreateOrUpdateApp(provider.AppConfig, context.Context, dex.Connector) (provider.ProviderApp, error) {
	if p.calls != nil {
		*p.calls++
	}
	if p.err != nil {
		return provider.ProviderApp{}, p.err
	}
	return provider.ProviderApp{Connector: p.connector(p.connectorConfig)}, nil
}

func (p stubProvider) connector(config string) dex.Connector {
	return dex.Connector{Type: p.GetType(), ID: p.GetName(), Name: "stub", Config: config}
}

// A provider that rotates its secret has already replaced it on the identity
// provider's side. If a later provider fails, the rotated secret must still
// reach the dex config, or dex keeps a secret that no longer exists.
func TestReconcile_KeepsRotatedConnectorWhenAnotherProviderFails(t *testing.T) {
	ctx := t.Context()

	rotating := stubProvider{Provider: getExampleProvider(key.OwnerGiantswarm), connectorConfig: "clientSecret: rotated"}
	providerErr := errors.New("identity provider unreachable")
	failing := stubProvider{Provider: getExampleProvider(key.OwnerCustomer), err: providerErr}

	app := getExampleApp()
	secretName := key.GetDexConfigName(app.Name)
	oldConfig, err := json.Marshal(dex.DexConfig{Oidc: dex.DexOidc{
		Giantswarm: &dex.DexOidcOwner{Connectors: []dex.Connector{rotating.connector("clientSecret: old")}},
		Customer:   &dex.DexOidcOwner{Connectors: []dex.Connector{failing.connector("clientSecret: untouched")}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: secretName, Namespace: app.Namespace},
		Data:       map[string][]byte{"default": oldConfig},
	}

	s, fakeClient := newReconcileTestService(t, app, []provider.Provider{rotating, failing}, secret)

	err = s.Reconcile(ctx)
	if !errors.Is(err, providerErr) {
		t.Fatalf("expected the failing provider's error so the reconcile is retried, got %v", err)
	}

	stored := &corev1.Secret{}
	if err := fakeClient.Get(ctx, types.NamespacedName{Name: secretName, Namespace: app.Namespace}, stored); err != nil {
		t.Fatal(err)
	}
	connectors, err := getConnectorsFromSecret(stored)
	if err != nil {
		t.Fatal(err)
	}
	if got := connectors[rotating.GetName()].Config; got != "clientSecret: rotated" {
		t.Errorf("rotated connector was not stored: got config %q", got)
	}
	if got := connectors[failing.GetName()].Config; got != "clientSecret: untouched" {
		t.Errorf("failing provider's existing connector was not kept: got config %q", got)
	}
}

// With nothing stored for it yet, a failing provider has no connector to keep.
// The others are still written.
func TestReconcile_WritesOtherProvidersWhenNewProviderFails(t *testing.T) {
	ctx := t.Context()

	working := stubProvider{Provider: getExampleProvider(key.OwnerGiantswarm), connectorConfig: "clientSecret: new"}
	providerErr := errors.New("identity provider unreachable")
	failing := stubProvider{Provider: getExampleProvider(key.OwnerCustomer), err: providerErr}

	app := getExampleApp()
	secretName := key.GetDexConfigName(app.Name)

	s, fakeClient := newReconcileTestService(t, app, []provider.Provider{failing, working})

	err := s.Reconcile(ctx)
	if !errors.Is(err, providerErr) {
		t.Fatalf("expected the failing provider's error so the reconcile is retried, got %v", err)
	}

	stored := &corev1.Secret{}
	if err := fakeClient.Get(ctx, types.NamespacedName{Name: secretName, Namespace: app.Namespace}, stored); err != nil {
		t.Fatal(err)
	}
	connectors, err := getConnectorsFromSecret(stored)
	if err != nil {
		t.Fatal(err)
	}
	if got := connectors[working.GetName()].Config; got != "clientSecret: new" {
		t.Errorf("working provider's connector was not stored: got config %q", got)
	}
	if _, exists := connectors[failing.GetName()]; exists {
		t.Errorf("failing provider without a stored connector must not get one")
	}
}

// A stored connector that no provider claims is normally removed. While a
// provider is failing it may be that provider's connector under an earlier ID,
// so it has to stay until the provider works again.
func TestReconcile_KeepsUnclaimedConnectorWhileProviderFails(t *testing.T) {
	ctx := t.Context()

	working := stubProvider{Provider: getExampleProvider(key.OwnerGiantswarm), connectorConfig: "clientSecret: new"}
	providerErr := errors.New("identity provider unreachable")
	failing := stubProvider{Provider: getExampleProvider(key.OwnerCustomer), err: providerErr}

	app := getExampleApp()
	secretName := key.GetDexConfigName(app.Name)
	earlierID := dex.Connector{Type: failing.GetType(), ID: "customer-earlier-id", Name: "stub", Config: "clientSecret: untouched"}
	oldConfig, err := json.Marshal(dex.DexConfig{Oidc: dex.DexOidc{
		Customer: &dex.DexOidcOwner{Connectors: []dex.Connector{earlierID}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: secretName, Namespace: app.Namespace},
		Data:       map[string][]byte{"default": oldConfig},
	}

	s, fakeClient := newReconcileTestService(t, app, []provider.Provider{working, failing}, secret)

	err = s.Reconcile(ctx)
	if !errors.Is(err, providerErr) {
		t.Fatalf("expected the failing provider's error so the reconcile is retried, got %v", err)
	}

	stored := &corev1.Secret{}
	if err := fakeClient.Get(ctx, types.NamespacedName{Name: secretName, Namespace: app.Namespace}, stored); err != nil {
		t.Fatal(err)
	}
	connectors, err := getConnectorsFromSecret(stored)
	if err != nil {
		t.Fatal(err)
	}
	if got := connectors[earlierID.ID]; got != earlierID {
		t.Errorf("stored connector under an earlier ID was not kept: got %+v", got)
	}
	if got := connectors[working.GetName()].Config; got != "clientSecret: new" {
		t.Errorf("working provider's connector was not stored: got config %q", got)
	}

	// Once every provider succeeds, the unclaimed connector is removed as usual.
	recovered := stubProvider{Provider: failing.Provider, connectorConfig: "clientSecret: recovered"}
	s.providers = []provider.Provider{working, recovered}
	if err := s.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if err := fakeClient.Get(ctx, types.NamespacedName{Name: secretName, Namespace: app.Namespace}, stored); err != nil {
		t.Fatal(err)
	}
	connectors, err = getConnectorsFromSecret(stored)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := connectors[earlierID.ID]; exists {
		t.Errorf("unclaimed connector was not removed after all providers succeeded")
	}
	if got := connectors[recovered.GetName()].Config; got != "clientSecret: recovered" {
		t.Errorf("recovered provider's connector was not stored: got config %q", got)
	}
}

// An unknown owner is a configuration error that no retry fixes. It has to be
// found before any provider changes something at its identity provider.
func TestReconcile_UnknownOwnerStopsBeforeAnyProviderRuns(t *testing.T) {
	calls := 0
	first := stubProvider{Provider: getExampleProvider(key.OwnerGiantswarm), connectorConfig: "clientSecret: rotated", calls: &calls}
	unknownOwner := stubProvider{Provider: getExampleProvider("somethingelse"), connectorConfig: "clientSecret: new", calls: &calls}

	app := getExampleApp()
	s, _ := newReconcileTestService(t, app, []provider.Provider{first, unknownOwner})

	err := s.Reconcile(t.Context())
	if !IsInvalidConfig(err) {
		t.Fatalf("expected an invalid config error, got %v", err)
	}
	if calls != 0 {
		t.Errorf("%d provider(s) changed their app although the configuration is invalid", calls)
	}
}

func newReconcileTestService(t *testing.T, app *v1alpha1.App, providers []provider.Provider, objects ...*corev1.Secret) (*Service, client.Client) {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := v1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	builder := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app)
	for _, o := range objects {
		builder = builder.WithObjects(o)
	}
	fakeClient := builder.Build()
	return &Service{
		Client:                      fakeClient,
		log:                         ctrl.Log.WithName("test"),
		target:                      dextarget.NewAppTarget(app),
		providers:                   providers,
		managementClusterName:       "testcluster",
		managementClusterBaseDomain: "base.domain.io",
		owner:                       app,
		scheme:                      scheme,
	}, fakeClient
}

// A failing provider no longer stops the reconcile from writing the others'
// connectors, so its failure must show up somewhere an alert can see it.
func TestReconcile_ProviderFailingMetric(t *testing.T) {
	ctx := t.Context()
	ProviderFailing.Reset()
	t.Cleanup(ProviderFailing.Reset)

	working := stubProvider{Provider: getExampleProvider(key.OwnerGiantswarm), connectorConfig: "clientSecret: fine"}
	failing := stubProvider{Provider: getExampleProvider(key.OwnerCustomer), err: errors.New("identity provider unreachable")}
	app := getExampleApp()
	failingValue := func(p provider.Provider) float64 {
		return testutil.ToFloat64(ProviderFailing.WithLabelValues(app.Name, app.Namespace, p.GetOwner(), p.GetType(), p.GetName()))
	}

	s, _ := newReconcileTestService(t, app, []provider.Provider{working, failing})
	if err := s.Reconcile(ctx); err == nil {
		t.Fatal("expected the failing provider's error")
	}
	if got := failingValue(failing); got != 1 {
		t.Errorf("failing provider: expected 1, got %v", got)
	}
	if got := failingValue(working); got != 0 {
		t.Errorf("working provider: expected 0, got %v", got)
	}

	// Once the provider recovers, the metric clears.
	recovered := stubProvider{Provider: failing.Provider, connectorConfig: "clientSecret: back"}
	s.providers = []provider.Provider{working, recovered}
	if err := s.Reconcile(ctx); err != nil {
		t.Fatalf("expected no error once all providers succeed, got %v", err)
	}
	if got := failingValue(recovered); got != 0 {
		t.Errorf("recovered provider: expected 0, got %v", got)
	}

	// Deleting the apps removes the series, so a deleted app does not leave a
	// stale value behind.
	if err := s.DeleteProviderApps(app.Name, ctx); err != nil {
		t.Fatal(err)
	}
	if n := testutil.CollectAndCount(ProviderFailing); n != 0 {
		t.Errorf("expected no series after deleting the apps, got %d", n)
	}
}
