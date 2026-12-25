package providers

// DefaultOptions configures optional paths or overrides when assembling the
// default set of quota providers.
type DefaultOptions struct {
	CursorCredentialsFile string
}

// BuildDefaultProviders constructs the default quota providers in canonical
// order. Providers that support stored credentials share creds.
func BuildDefaultProviders(creds *CredentialStore, opts DefaultOptions) ([]Provider, error) {
	builders := []func() (Provider, error){
		func() (Provider, error) { return NewClaude(creds), nil },
		func() (Provider, error) { return NewCodex() },
		func() (Provider, error) { return NewGrok(creds) },
		func() (Provider, error) { return NewAntiGravity(), nil },
		func() (Provider, error) { return NewCursorWithStore(creds, opts.CursorCredentialsFile) },
		func() (Provider, error) { return NewKimiCode() },
		func() (Provider, error) { return NewCopilot(creds) },
		func() (Provider, error) { return NewWindsurf(creds), nil },
		func() (Provider, error) { return NewZed(creds) },
		func() (Provider, error) { return NewOpenRouter(creds) },
		func() (Provider, error) { return NewZAI(creds) },
		func() (Provider, error) { return NewTrae(creds) },
		func() (Provider, error) { return NewWorkBuddy(creds) },
	}
	return buildProviders(builders)
}

func buildProviders(builders []func() (Provider, error)) ([]Provider, error) {
	list := make([]Provider, 0, len(builders))
	for _, build := range builders {
		provider, err := build()
		if err != nil {
			return nil, err
		}
		list = append(list, provider)
	}
	return list, nil
}
