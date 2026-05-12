package cli

import (
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestRegisteredProvidersConformToProviderContracts(t *testing.T) {
	providers := registeredProviders()
	if len(providers) == 0 {
		t.Fatal("expected at least one registered provider")
	}

	seenNames := map[string]struct{}{}
	var previous string
	for _, provider := range providers {
		provider := provider
		name := provider.Name()
		normalizedName := normalizeProviderName(name)
		if normalizedName == "" {
			t.Fatal("provider name is empty")
		}
		if name != normalizedName {
			t.Fatalf("provider name=%q, want normalized %q", name, normalizedName)
		}
		if previous != "" && name <= previous {
			t.Fatalf("registeredProviders returned %q after %q, want sorted unique names", name, previous)
		}
		if _, ok := seenNames[normalizedName]; ok {
			t.Fatalf("duplicate provider name %q", normalizedName)
		}
		seenNames[normalizedName] = struct{}{}
		previous = name

		t.Run(name, func(t *testing.T) {
			assertProviderRegistryNameResolves(t, name, name)
			aliasNames := map[string]struct{}{normalizedName: {}}
			for _, alias := range provider.Aliases() {
				normalizedAlias := normalizeProviderName(alias)
				if normalizedAlias == "" {
					t.Fatalf("provider %q registered an empty alias", name)
				}
				if alias != normalizedAlias {
					t.Fatalf("provider %q alias=%q, want normalized %q", name, alias, normalizedAlias)
				}
				if _, ok := aliasNames[normalizedAlias]; ok {
					t.Fatalf("provider %q registered duplicate alias/name %q", name, alias)
				}
				aliasNames[normalizedAlias] = struct{}{}
				assertProviderRegistryNameResolves(t, alias, name)
			}

			spec := provider.Spec()
			if spec.Name != name {
				t.Fatalf("spec name=%q, want provider name %q", spec.Name, name)
			}
			assertProviderKindConforms(t, spec)
			assertProviderCoordinatorConforms(t, spec)
			assertProviderTargetsConform(t, spec)
			assertProviderFeaturesConform(t, spec)
		})
	}
}

func TestRegisteredProviderFlagHooksConformToRegistry(t *testing.T) {
	defaults := baseConfig()
	fs := newFlagSet("provider-conformance", io.Discard)
	values := registerProviderFlags(fs, defaults)
	providers := registeredProviders()
	if len(values) != len(providers) {
		t.Fatalf("registered provider flag values=%d, want %d", len(values), len(providers))
	}

	for _, provider := range providers {
		provider := provider
		t.Run(provider.Name(), func(t *testing.T) {
			if _, ok := values[provider.Name()]; !ok {
				t.Fatalf("missing registered flag values for provider %q", provider.Name())
			}
			for _, providerName := range append([]string{provider.Name()}, provider.Aliases()...) {
				cfg := defaults
				cfg.Provider = providerName
				if err := applyProviderFlags(&cfg, fs, values); err != nil {
					t.Fatalf("applyProviderFlags(%q): %v", providerName, err)
				}
			}
		})
	}
}

func TestRegisteredProviderBackendsConformToSpecs(t *testing.T) {
	for _, provider := range registeredProviders() {
		provider := provider
		t.Run(provider.Name(), func(t *testing.T) {
			cfg := baseConfig()
			cfg.Provider = provider.Name()
			backend, err := loadBackend(cfg, testRuntimeWithRunner(&recordingCommandRunner{}))
			if err != nil {
				t.Fatalf("loadBackend(%q): %v", provider.Name(), err)
			}
			if !reflect.DeepEqual(backend.Spec(), provider.Spec()) {
				t.Fatalf("backend spec=%#v, want provider spec %#v", backend.Spec(), provider.Spec())
			}

			switch provider.Spec().Kind {
			case ProviderKindSSHLease:
				if _, ok := backend.(SSHLeaseBackend); !ok {
					t.Fatalf("backend=%T, want SSHLeaseBackend for kind %q", backend, provider.Spec().Kind)
				}
			case ProviderKindDelegatedRun:
				if _, ok := backend.(DelegatedRunBackend); !ok {
					t.Fatalf("backend=%T, want DelegatedRunBackend for kind %q", backend, provider.Spec().Kind)
				}
			default:
				t.Fatalf("unhandled provider kind %q", provider.Spec().Kind)
			}

			if _, ok := backend.(CleanupBackend); ok && !featureSetHas(provider.Spec().Features, FeatureCleanup) {
				t.Fatalf("backend=%T implements CleanupBackend without %q feature", backend, FeatureCleanup)
			}
		})
	}
}

func TestRegisteredProviderCoordinatorWrappingConformsToSpecs(t *testing.T) {
	for _, provider := range registeredProviders() {
		provider := provider
		t.Run(provider.Name(), func(t *testing.T) {
			cfg := baseConfig()
			cfg.Provider = provider.Name()
			cfg.Coordinator = "https://coordinator.example"
			backend, err := loadBackend(cfg, testRuntimeWithRunner(&recordingCommandRunner{}))
			if err != nil {
				t.Fatalf("loadBackend(%q) with coordinator: %v", provider.Name(), err)
			}

			gotCoordinator := backendCoordinator(backend) != nil
			wantCoordinator := provider.Spec().Coordinator == CoordinatorSupported && provider.Spec().Kind == ProviderKindSSHLease
			if gotCoordinator != wantCoordinator {
				t.Fatalf("coordinator wrapper=%t, want %t for spec %#v", gotCoordinator, wantCoordinator, provider.Spec())
			}
			if !reflect.DeepEqual(backend.Spec(), provider.Spec()) {
				t.Fatalf("coordinator backend spec=%#v, want provider spec %#v", backend.Spec(), provider.Spec())
			}
		})
	}
}

func assertProviderRegistryNameResolves(t *testing.T, requestedName, canonicalName string) {
	t.Helper()
	for _, name := range []string{requestedName, strings.ToUpper(requestedName), " " + requestedName + " "} {
		provider, err := ProviderFor(name)
		if err != nil {
			t.Fatalf("ProviderFor(%q): %v", name, err)
		}
		if provider.Name() != canonicalName {
			t.Fatalf("ProviderFor(%q) resolved provider %q, want %q", name, provider.Name(), canonicalName)
		}
	}
}

func assertProviderKindConforms(t *testing.T, spec ProviderSpec) {
	t.Helper()
	switch spec.Kind {
	case ProviderKindSSHLease, ProviderKindDelegatedRun:
	default:
		t.Fatalf("provider %q has unknown kind %q", spec.Name, spec.Kind)
	}
}

func assertProviderCoordinatorConforms(t *testing.T, spec ProviderSpec) {
	t.Helper()
	switch spec.Coordinator {
	case CoordinatorNever, CoordinatorSupported:
	default:
		t.Fatalf("provider %q has unknown coordinator mode %q", spec.Name, spec.Coordinator)
	}
	if spec.Coordinator == CoordinatorSupported && spec.Kind != ProviderKindSSHLease {
		t.Fatalf("provider %q supports coordinator with non-SSH kind %q", spec.Name, spec.Kind)
	}
}

func assertProviderTargetsConform(t *testing.T, spec ProviderSpec) {
	t.Helper()
	if len(spec.Targets) == 0 {
		t.Fatalf("provider %q has no target specs", spec.Name)
	}
	seen := map[TargetSpec]struct{}{}
	for _, target := range spec.Targets {
		if _, ok := seen[target]; ok {
			t.Fatalf("provider %q has duplicate target spec %#v", spec.Name, target)
		}
		seen[target] = struct{}{}
		switch target.OS {
		case targetLinux, targetMacOS:
			if target.WindowsMode != "" {
				t.Fatalf("provider %q target %#v has windows mode for non-Windows OS", spec.Name, target)
			}
		case targetWindows:
			switch target.WindowsMode {
			case windowsModeNormal, windowsModeWSL2:
			default:
				t.Fatalf("provider %q target %#v has invalid Windows mode", spec.Name, target)
			}
		default:
			t.Fatalf("provider %q target %#v has unknown OS", spec.Name, target)
		}
		if !providerSpecSupportsTarget(spec, target.OS, target.WindowsMode) {
			t.Fatalf("provider %q target %#v is not accepted by providerSpecSupportsTarget", spec.Name, target)
		}
	}
}

func assertProviderFeaturesConform(t *testing.T, spec ProviderSpec) {
	t.Helper()
	seen := map[Feature]struct{}{}
	for _, feature := range spec.Features {
		if _, ok := seen[feature]; ok {
			t.Fatalf("provider %q has duplicate feature %q", spec.Name, feature)
		}
		seen[feature] = struct{}{}
		switch feature {
		case FeatureSSH, FeatureCrabboxSync, FeatureCleanup, FeatureDesktop, FeatureBrowser, FeatureCode, FeatureTailscale:
		default:
			t.Fatalf("provider %q has unknown feature %q", spec.Name, feature)
		}
	}
	if spec.Kind == ProviderKindSSHLease && !featureSetHas(spec.Features, FeatureSSH) {
		t.Fatalf("provider %q has SSH lease kind without %q feature", spec.Name, FeatureSSH)
	}
	for _, feature := range []Feature{FeatureDesktop, FeatureBrowser, FeatureCode, FeatureTailscale} {
		if featureSetHas(spec.Features, feature) && !featureSetHas(spec.Features, FeatureSSH) {
			t.Fatalf("provider %q has %q feature without %q feature", spec.Name, feature, FeatureSSH)
		}
	}
}
