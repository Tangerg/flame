//go:build !darwin

package sandbox

func IsolatedPluginArguments(executable, release, data string, arguments []string) ([]string, error) {
	return nil, checkBackend()
}

func EnterPluginIsolation(arguments []string) error { return checkBackend() }
