package idp

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"github.com/giantswarm/apiextensions-application/api/v1alpha1"

	"github.com/giantswarm/dex-operator/pkg/dex"
	"github.com/giantswarm/dex-operator/pkg/dextarget"
	"github.com/giantswarm/dex-operator/pkg/idp/provider"
	"github.com/giantswarm/dex-operator/pkg/key"

	"github.com/giantswarm/k8smetadata/pkg/label"
	"github.com/giantswarm/microerror"
	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

type Config struct {
	Client                         client.Client
	Log                            logr.Logger
	Target                         dextarget.DexTarget
	Providers                      []provider.Provider
	ManagementClusterBaseDomain    string
	ManagementClusterName          string
	ManagementClusterIssuerAddress string

	// Owner is the object that owns the created secrets (HelmRelease or App).
	// This is used to set OwnerReferences on the secrets so that changes to
	// owned secrets trigger reconciliation of the owner.
	Owner client.Object
	// Scheme is required for setting OwnerReferences.
	Scheme *runtime.Scheme

	// Deprecated: Use Target instead. App is kept for backward compatibility.
	// If Target is nil and App is set, App will be wrapped in an AppTarget.
	App *v1alpha1.App
}

type Service struct {
	client.Client
	log                            logr.Logger
	target                         dextarget.DexTarget
	providers                      []provider.Provider
	managementClusterBaseDomain    string
	managementClusterName          string
	managementClusterIssuerAddress string
	owner                          client.Object
	scheme                         *runtime.Scheme
}

func New(c Config) (*Service, error) {
	// Backward compatibility: if Target is nil but App is set, wrap App in an AppTarget
	target := c.Target
	if target == nil && c.App != nil {
		target = dextarget.NewAppTarget(c.App)
	}

	if target == nil {
		return nil, microerror.Maskf(invalidConfigError, "target can not be nil")
	}
	if c.Client == nil {
		return nil, microerror.Maskf(invalidConfigError, "client cannot be nil")
	}
	if (logr.Logger{}) == c.Log {
		return nil, microerror.Maskf(invalidConfigError, "log cannot be nil")
	}
	if c.Providers == nil {
		return nil, microerror.Maskf(invalidConfigError, "providers can not be nil")
	}
	if err := checkUniqueConnectorIDs(c.Providers); err != nil {
		return nil, microerror.Mask(err)
	}
	if c.ManagementClusterBaseDomain == "" {
		return nil, microerror.Maskf(invalidConfigError, "no management cluster base domain given")
	}
	if c.ManagementClusterName == "" {
		return nil, microerror.Maskf(invalidConfigError, "no management cluster name given")
	}
	if c.Owner == nil {
		return nil, microerror.Maskf(invalidConfigError, "owner cannot be nil")
	}
	if c.Scheme == nil {
		return nil, microerror.Maskf(invalidConfigError, "scheme cannot be nil")
	}
	s := &Service{
		Client:                         c.Client,
		target:                         target,
		log:                            c.Log,
		providers:                      c.Providers,
		managementClusterBaseDomain:    c.ManagementClusterBaseDomain,
		managementClusterName:          c.ManagementClusterName,
		managementClusterIssuerAddress: c.ManagementClusterIssuerAddress,
		owner:                          c.Owner,
		scheme:                         c.Scheme,
	}

	return s, nil
}

// checkUniqueConnectorIDs refuses providers that share a connector ID, set or
// derived: connectors are looked up by ID, so Dex would serve only one of them.
func checkUniqueConnectorIDs(providers []provider.Provider) error {
	owners := map[string]string{}
	for _, p := range providers {
		id := p.GetName()
		if owner, ok := owners[id]; ok {
			return microerror.Maskf(invalidConfigError, "connector ID %q is used by two providers (owners %q and %q)", id, owner, p.GetOwner())
		}
		owners[id] = p.GetOwner()
	}
	return nil
}

// clashingOwners returns the owners whose connectors a user values source
// would replace or partly override: a source that is not a map, any source
// while the operator writes a list, or a map entry with an id of a provider
// the operator manages under that owner.
func clashingOwners(user []dextarget.UserConnectors, providers []provider.Provider, writesMaps bool) []string {
	var clashing []string
	for _, uc := range user {
		if slices.Contains(clashing, uc.Owner) {
			continue
		}
		var managed []string
		for _, p := range providers {
			if p.GetOwner() == uc.Owner {
				managed = append(managed, p.GetName())
			}
		}
		if len(managed) == 0 {
			continue
		}
		if !writesMaps || !uc.Map || slices.ContainsFunc(uc.IDs, func(id string) bool { return slices.Contains(managed, id) }) {
			clashing = append(clashing, uc.Owner)
		}
	}
	return clashing
}

func (s *Service) Reconcile(ctx context.Context) error {
	// Helm merges maps entry by entry and replaces anything else, so user
	// connectors under an owner we also write would override ours or be
	// overridden, unless they are map entries of other ids. Back off then.
	writesMaps := s.target.AcceptsConnectorMaps()
	userConnectors, err := s.target.UserConnectors(ctx, s.Client)
	if err != nil {
		return microerror.Mask(err)
	}
	if clashing := clashingOwners(userConnectors, s.providers, writesMaps); len(clashing) > 0 {
		if s.target.ManagesSecretConfig() {
			s.log.Info(fmt.Sprintf("Dex %s has user config with connectors for owner(s) %v that dex-operator also manages. Cancelling reconciliation. We recommend to move configuration to a managed secret.", s.target.GetTargetType(), clashing))
			return s.ReconcileDelete(ctx)
		}
		// A HelmRelease manifest references the secret, so deleting it would
		// fail the release. Keep it up to date; the later valuesFrom entry wins.
		s.log.Info(fmt.Sprintf("WARNING: dex %s has user config with connectors for owner(s) %v that dex-operator also manages. The later valuesFrom entry takes precedence.", s.target.GetTargetType(), clashing))
	}

	nn := s.target.GetNamespacedName()
	secretName := key.GetDexConfigName(nn.Name)

	// providersErr holds the providers that failed, returned once the rest of
	// the configuration is stored.
	var providersErr error

	// For App CR targets, inject the secret reference into the target if not present.
	// For HelmRelease targets the entry is declared in the Git-managed manifest upfront,
	// so dex-operator must not touch spec.valuesFrom.
	if s.target.ManagesSecretConfig() && !s.target.HasSecretConfig(secretName) {
		if err := s.target.AddSecretConfig(secretName, nn.Namespace); err != nil {
			return microerror.Mask(err)
		}
		if _, err := s.target.AttachSecretConfig(ctx, s.Client); err != nil {
			return microerror.Mask(err)
		}
		s.log.Info(fmt.Sprintf("Added secret config to dex %s instance.", s.target.GetTargetType()))
	}

	// Warn if a HelmRelease does not reference the dex config secret. dex-operator
	// will still create and update the secret, but dex-app will not load it until
	// the reference is added to the HelmRelease manifest.
	if !s.target.ManagesSecretConfig() && !s.target.HasSecretConfig(secretName) {
		s.log.Info(fmt.Sprintf("WARNING: dex %s does not reference secret %s in its config. dex-operator will manage the secret contents but dex-app will not load connectors until the reference is added to the HelmRelease manifest.", s.target.GetTargetType(), secretName))
	}

	// Fetch secret
	secret := &corev1.Secret{}
	if err := s.Get(ctx, types.NamespacedName{Name: secretName, Namespace: nn.Namespace}, secret); err != nil {
		if !apierrors.IsNotFound(err) {
			return microerror.Mask(err)
		} else {
			secret = GetDefaultDexConfigSecret(secretName, nn.Namespace)
			// Set OwnerReference so that the controller watches this secret
			// and reconciles when it changes
			if err := controllerutil.SetControllerReference(s.owner, secret, s.scheme); err != nil {
				return microerror.Mask(err)
			}
			if err := s.Create(ctx, secret); err != nil {
				return microerror.Mask(err)
			}
			s.log.Info(fmt.Sprintf("Created default dex config secret for dex %s instance.", s.target.GetTargetType()))
		}
	}
	{
		// Get existing connectors from the dex config secret
		oldConfig, err := getDexConfigFromSecret(secret)
		if err != nil {
			return microerror.Mask(err)
		}
		oldConnectors := getConnectorsFromConfig(oldConfig)
		// Create apps for each provider and get dex config
		appConfig, err := s.GetAppConfig(ctx)
		if err != nil {
			return microerror.Mask(err)
		}
		// A provider may have failed while others changed their app, for
		// example rotated a client secret. Store what succeeded first and
		// return the error afterwards, so the reconcile is retried.
		newConfig, err := s.CreateOrUpdateProviderApps(appConfig, ctx, oldConnectors)
		if err != nil && !IsProviderFailed(err) {
			return microerror.Mask(err)
		}
		providersErr = err
		if providersErr != nil {
			if kept := keepUnclaimedConnectors(oldConfig, &newConfig, s.providers); len(kept) > 0 {
				s.log.Info(fmt.Sprintf("Keeping connector(s) %v that don't belong to any provider due to one or more providers failing.", kept))
			}
		}
		for _, owner := range []*dex.DexOidcOwner{newConfig.Oidc.Giantswarm, newConfig.Oidc.Customer} {
			if owner != nil {
				owner.Map = writesMaps
			}
		}

		if updateSecret := s.secretDataNeedsUpdate(oldConfig, newConfig); updateSecret {
			data, err := json.Marshal(newConfig)
			if err != nil {
				return microerror.Mask(err)
			}
			// Fetching the newest version of the secret. If we are here we assume that it exists.
			if err := s.Get(ctx, types.NamespacedName{Name: secretName, Namespace: nn.Namespace}, secret); err != nil {
				return microerror.Mask(err)
			}
			secret.Data = map[string][]byte{"default": data}
			if err := s.Update(ctx, secret); err != nil {
				return microerror.Mask(err)
			}
			s.log.Info(fmt.Sprintf("Updated default dex config secret for dex %s instance.", s.target.GetTargetType()))
		}
	}

	// Add finalizer
	if !controllerutil.ContainsFinalizer(secret, key.DexOperatorFinalizer) {
		controllerutil.AddFinalizer(secret, key.DexOperatorFinalizer)
		if err := s.Update(ctx, secret); err != nil {
			return microerror.Mask(err)
		}
		s.log.Info("Added finalizer to default dex config secret.")
	}
	if providersErr != nil {
		return microerror.Mask(providersErr)
	}
	return nil
}

func (s *Service) ReconcileDelete(ctx context.Context) error {
	nn := s.target.GetNamespacedName()
	secretName := key.GetDexConfigName(nn.Name)

	// Check if secret config is present.
	if s.target.HasSecretConfig(secretName) || !s.target.ManagesSecretConfig() {
		secret := &corev1.Secret{}
		if err := s.Get(ctx, types.NamespacedName{Name: secretName, Namespace: nn.Namespace}, secret); err != nil {
			if !apierrors.IsNotFound(err) {
				return microerror.Mask(err)
			}
		} else {
			if err := s.DeleteProviderApps(key.GetIdpAppName(s.managementClusterName, nn.Namespace, nn.Name), ctx); err != nil {
				return microerror.Mask(err)
			}
			// remove finalizer
			if controllerutil.ContainsFinalizer(secret, key.DexOperatorFinalizer) {
				controllerutil.RemoveFinalizer(secret, key.DexOperatorFinalizer)
				if err := s.Update(ctx, secret); err != nil {
					if !apierrors.IsNotFound(err) {
						return microerror.Mask(err)
					}
				} else {
					s.log.Info("Removed finalizer from default dex config secret.")
				}
			}
			//delete secret if it exists
			if err := s.Delete(ctx, secret); err != nil {
				if !apierrors.IsNotFound(err) {
					return microerror.Mask(err)
				}
			} else {
				s.log.Info(fmt.Sprintf("Deleted default dex config secret for dex %s instance.", s.target.GetTargetType()))
			}
		}
		// remove dex secret config from target
		if s.target.ManagesSecretConfig() {
			if err := s.target.RemoveSecretConfig(secretName, nn.Namespace); err != nil {
				return microerror.Mask(err)
			}
			if _, err := s.target.AttachSecretConfig(ctx, s.Client); err != nil {
				if !apierrors.IsNotFound(err) {
					return microerror.Mask(err)
				}
			} else {
				s.log.Info(fmt.Sprintf("Removed dex config secret reference from dex %s instance.", s.target.GetTargetType()))
			}
		}
	}
	return nil
}

// CreateOrUpdateProviderApps creates or updates the app of every provider and
// returns the resulting dex config.
//
// A provider that fails does not stop the others. Its connector is taken over
// from oldConnectors if one is stored there under its ID, and left out
// otherwise. The returned config is then still valid, and the error matches
// IsProviderFailed and wraps every provider's error. Any other error means the
// config must not be used.
//
// Stored connectors that no provider claims are not part of the result.
// Reconcile adds them back while a provider is failing.
func (s *Service) CreateOrUpdateProviderApps(appConfig provider.AppConfig, ctx context.Context, oldConnectors map[string]dex.Connector) (dex.DexConfig, error) {
	dexConfig := dex.DexConfig{}
	customerOidcOwner := dex.DexOidcOwner{}
	giantswarmOidcOwner := dex.DexOidcOwner{}
	nn := s.target.GetNamespacedName()
	// An unknown owner is a configuration error. Find it before any provider
	// changes its app, as nothing would be stored afterwards.
	for _, provider := range s.providers {
		if owner := provider.GetOwner(); owner != key.OwnerGiantswarm && owner != key.OwnerCustomer {
			return dexConfig, microerror.Maskf(invalidConfigError, "Owner %s is not known.", owner)
		}
	}
	var failed []error
	for _, provider := range s.providers {
		connectors := &giantswarmOidcOwner.Connectors
		if provider.GetOwner() == key.OwnerCustomer {
			connectors = &customerOidcOwner.Connectors
		}
		// Create the app on the identity provider
		oldConnector, stored := oldConnectors[provider.GetName()]
		providerApp, err := provider.CreateOrUpdateApp(appConfig, ctx, oldConnector)
		providerFailing := ProviderFailing.WithLabelValues(nn.Name, nn.Namespace, provider.GetOwner(), provider.GetType(), provider.GetName())
		if err != nil {
			providerFailing.Set(1)
			failed = append(failed, fmt.Errorf("provider %s: %w", provider.GetName(), err))
			if stored {
				*connectors = append(*connectors, oldConnector)
			}
			continue
		}
		providerFailing.Set(0)
		// Add connector configuration to config
		*connectors = append(*connectors, providerApp.Connector)
		AppInfo.WithLabelValues(nn.Name, nn.Namespace, provider.GetOwner(), provider.GetType(), provider.GetName(), appConfig.Name).Set(float64(providerApp.SecretEndDateTime.Unix()))
	}
	if len(customerOidcOwner.Connectors) > 0 {
		dexConfig.Oidc.Customer = &customerOidcOwner
	}
	if len(giantswarmOidcOwner.Connectors) > 0 {
		dexConfig.Oidc.Giantswarm = &giantswarmOidcOwner
	}
	if len(failed) > 0 {
		return dexConfig, &providerFailedError{errs: failed}
	}
	return dexConfig, nil
}

// keepUnclaimedConnectors copies the stored connectors that no provider claims
// into newConfig, under the owner they are stored for. Such a connector is
// normally removed, but while a provider is failing it can be that provider's
// connector under an earlier ID, and removing it would end its logins. It
// returns the IDs of the connectors it kept.
func keepUnclaimedConnectors(oldConfig dex.DexConfig, newConfig *dex.DexConfig, providers []provider.Provider) []string {
	var kept []string
	claimed := map[string]bool{}
	for _, p := range providers {
		claimed[p.GetName()] = true
	}
	keep := func(oldOwner *dex.DexOidcOwner, newOwner **dex.DexOidcOwner) {
		if oldOwner == nil {
			return
		}
		for _, connector := range oldOwner.Connectors {
			if claimed[connector.ID] {
				continue
			}
			if *newOwner == nil {
				*newOwner = &dex.DexOidcOwner{}
			}
			(*newOwner).Connectors = append((*newOwner).Connectors, connector)
			kept = append(kept, connector.ID)
		}
	}
	keep(oldConfig.Oidc.Giantswarm, &newConfig.Oidc.Giantswarm)
	keep(oldConfig.Oidc.Customer, &newConfig.Oidc.Customer)
	return kept
}

func (s *Service) DeleteProviderApps(appName string, ctx context.Context) error {
	nn := s.target.GetNamespacedName()
	for _, provider := range s.providers {

		if err := provider.DeleteApp(appName, ctx); err != nil {
			return microerror.Mask(err)
		}
		s.log.Info(fmt.Sprintf("Deleted app %s of type %s for %s.", provider.GetName(), provider.GetType(), provider.GetOwner()))
		AppInfo.DeleteLabelValues(nn.Name, nn.Namespace, provider.GetOwner(), provider.GetType(), provider.GetName(), appName)
		ProviderFailing.DeleteLabelValues(nn.Name, nn.Namespace, provider.GetOwner(), provider.GetType(), provider.GetName())
	}
	return nil
}

func (s *Service) secretDataNeedsUpdate(oldData dex.DexConfig, newData dex.DexConfig) bool {
	if !dex.SameShape(oldData.Oidc.Giantswarm, newData.Oidc.Giantswarm) || !dex.SameShape(oldData.Oidc.Customer, newData.Oidc.Customer) {
		return true
	}
	if !s.oidcOwnerNeedsUpdate(oldData.Oidc.Giantswarm, newData.Oidc.Giantswarm) && !s.oidcOwnerNeedsUpdate(oldData.Oidc.Customer, newData.Oidc.Customer) {
		oldConnectors := getConnectorsFromConfig(oldData)
		newConnectors := getConnectorsFromConfig(newData)
		return s.connectorsNeedUpdate(oldConnectors, newConnectors)
	}
	return true
}

func (s *Service) oidcOwnerNeedsUpdate(oldOwner *dex.DexOidcOwner, newOwner *dex.DexOidcOwner) bool {
	return (oldOwner != nil && newOwner == nil) ||
		(oldOwner == nil && newOwner != nil) ||
		(oldOwner != nil && newOwner != nil && len(oldOwner.Connectors) != len(newOwner.Connectors))
}

func (s *Service) connectorsNeedUpdate(oldConnectors map[string]dex.Connector, newConnectors map[string]dex.Connector) bool {
	needsUpdate := false
	for provider, connector := range newConnectors {
		oldConnector, exists := oldConnectors[provider]
		// connector is newly added
		if !exists {
			needsUpdate = true
			s.log.Info(fmt.Sprintf("Created app %s of type %s.", connector.Name, connector.Type))
		} else {
			// connector has changed
			if !reflect.DeepEqual(oldConnector, connector) {
				needsUpdate = true
				s.log.Info(fmt.Sprintf("Updated app %s of type %s.", connector.Name, connector.Type))
			}
		}
	}
	for provider, connector := range oldConnectors {
		_, exists := newConnectors[provider]
		// connector was removed
		if !exists {
			needsUpdate = true
			s.log.Info(fmt.Sprintf("App %s of type %s was removed. Please check provider for possible leftovers", connector.Name, connector.Type))
		}
	}
	return needsUpdate
}

func (s *Service) GetAppConfig(ctx context.Context) (provider.AppConfig, error) {
	var baseDomain string
	nn := s.target.GetNamespacedName()

	// Get the cluster values configmap if present (workload cluster format)
	if s.target.HasClusterValuesConfig() {
		clusterValuesConfigmap := &corev1.ConfigMap{}
		cmName, cmNamespace := s.target.GetClusterValuesConfigMapRef()
		if err := s.Get(ctx, types.NamespacedName{
			Name:      cmName,
			Namespace: cmNamespace},
			clusterValuesConfigmap); err != nil {
			return provider.AppConfig{}, err
		}
		// Get the base domain
		baseDomain = getBaseDomainFromClusterValues(clusterValuesConfigmap)
	}
	issuerAddress := GetIssuerAddress(baseDomain, s.managementClusterIssuerAddress, s.managementClusterBaseDomain)

	return provider.AppConfig{
		Name:                 key.GetIdpAppName(s.managementClusterName, nn.Namespace, nn.Name),
		RedirectURI:          key.GetRedirectURI(issuerAddress),
		IdentifierURI:        key.GetIdentifierURI(key.GetIdpAppName(s.managementClusterName, nn.Namespace, nn.Name)),
		SecretValidityMonths: key.SecretValidityMonths,
	}, nil
}

func GetDefaultDexConfigSecret(name string, namespace string) *corev1.Secret {
	return &corev1.Secret{
		TypeMeta: metav1.TypeMeta{
			Kind:       "Secret",
			APIVersion: "v1",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
			Labels: map[string]string{
				label.ManagedBy: key.DexOperatorLabelValue,
			},
		},
		Type: "Opaque",
		Data: map[string][]byte{},
	}
}

func GetIssuerAddress(baseDomain string, managementClusterIssuerAddress string, managementClusterBaseDomain string) string {
	var issuerAddress string
	{
		// Derive issuer address from cluster basedomain if it exists
		if baseDomain != "" {
			issuerAddress = key.GetIssuerAddress(baseDomain)
		}

		// Otherwise fall back to management cluster issuer address if present
		if issuerAddress == "" {
			issuerAddress = managementClusterIssuerAddress
		}

		// If all else fails, fall back to the base domain (only works in vintage)
		if issuerAddress == "" {
			clusterDomain := key.GetVintageClusterDomain(managementClusterBaseDomain)
			issuerAddress = key.GetIssuerAddress(clusterDomain)
		}
	}
	return issuerAddress
}
