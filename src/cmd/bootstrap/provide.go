package bootstrap

import "go.uber.org/dig"

// ProvideAll registers every constructor in the container and panics on the first failure.
// dig's error already names the constructor that failed.
func ProvideAll(container *dig.Container, constructors ...any) *dig.Container {
	for _, constructor := range constructors {
		if err := container.Provide(constructor); err != nil {
			panic(err)
		}
	}

	return container
}
