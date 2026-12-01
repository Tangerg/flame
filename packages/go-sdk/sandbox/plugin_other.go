//go:build !darwin

package sandbox

func IsolatedPluginArguments(string, string, string, []string) ([]string, error) {
	return nil, checkBackend()
}

func EnterPluginIsolation([]string) error { return checkBackend() }
