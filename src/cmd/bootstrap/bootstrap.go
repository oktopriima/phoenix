package bootstrap

import "go.uber.org/dig"

// Bootstrap registers every constructor. Nothing is built until something asks for it
// (dig builds lazily), so a constructor error surfaces when main invokes the router.
func Bootstrap() *dig.Container {
	return build(NewDatabase)
}

// build registers every constructor, with database providing *gorm.DB and *redis.Client.
// Tests pass a database that needs no server.
func build(database func(*dig.Container) *dig.Container) *dig.Container {
	c := dig.New()

	c = NewConfig(c)
	c = database(c)
	c = NewHealth(c)
	c = NewJWT(c)
	c = NewEncryption(c)
	c = NewRepository(c)
	c = NewUsecase(c)
	c = NewDomain(c)

	return c
}
